package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"golang.org/x/crypto/ssh"
)

var sshToolInfo = &schema.ToolInfo{
	Name: "ssh",
	Desc: `Remote host SSH operation
* Support listing files in remote host directory
* Support executing shell command
* Support uploading/downloading files

Parameters:
- action: Operation type, supported: "list" or "exec"
- host_name: Remote host name (configured by user)
- path: Directory path, default is "/"
- command: Shell command to execute (only used when action is "exec")`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"action": {
			Type:     "string",
			Desc:     "Operation type, supported: \"list\" or \"exec\"",
			Required: true,
		},
		"host_name": {
			Type:     "string",
			Desc:     "Remote host name (configured by user)",
			Required: true,
		},
		"path": {
			Type:     "string",
			Desc:     "Directory path, default is \"/\"",
			Required: false,
		},
		"command": {
			Type:     "string",
			Desc:     "Shell command to execute (only used when action is \"exec\")",
			Required: false,
		},
	}),
}

func NewSSHTool() tool.InvokableTool {
	return &sshTool{}
}

type sshTool struct{}

func (s *sshTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return sshToolInfo, nil
}

type sshInput struct {
	Action   string `json:"action"`
	HostName string `json:"host_name"`
	Path     string `json:"path"`
	Command  string `json:"command"`
}

func (s *sshTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("sshTool InvokableRun...")
	input := &sshInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.Action == "" {
		return "action cannot be empty", nil
	}
	if input.HostName == "" {
		return "host_name cannot be empty", nil
	}

	acc := common.CtxGetAccount(ctx).(*account.Account)
	if acc == nil {
		return "Failed to get account information", nil
	}
	sshTool := acc.GetToolByName(input.HostName)
	if sshTool == nil {
		return fmt.Sprintf("Host configuration not found: %s", input.HostName), nil
	}

	client, err := connectSSH(sshTool.Parameters)
	if err != nil {
		return fmt.Sprintf("SSH connection failed: %v", err), nil
	}
	defer client.Close()

	switch input.Action {
	case "list":
		if input.Path == "" {
			input.Path = "/"
		}
		return listRemoteFiles(client, input.Path)

	case "exec":
		if input.Command == "" {
			return "command cannot be empty", nil
		}

		interrupt, err := DoApproval(ctx, s, "bash", input.Command, argumentsInJSON)
		if err != nil {
			return "Call interrupt failed", err
		}
		if interrupt != Approval {
			logger.Info("Command approval rejected", "interrupt", interrupt)
			return interrupt, nil
		}

		return executeCommand(client, input.Command)
	default:
		return fmt.Sprintf("Unsupported operation type: %s", input.Action), nil
	}
}

func connectSSH(params map[string]interface{}) (*ssh.Client, error) {
	config := &ssh.ClientConfig{
		User: params["user"].(string),
		Auth: []ssh.AuthMethod{
			ssh.Password(params["pass"].(string)),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}

	return ssh.Dial("tcp", params["url"].(string), config)
}

func listRemoteFiles(client *ssh.Client, path string) (string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()

	cmd := fmt.Sprintf("ls -lan %s 2>/dev/null", escapeShellArg(path))

	type result struct {
		output string
		err    error
	}
	resultCh := make(chan result, 1)

	go func() {
		output, err := session.CombinedOutput(cmd)
		resultCh <- result{output: string(output), err: err}
	}()

	select {
	case res := <-resultCh:
		if res.err != nil {
			return fmt.Sprintf("Command execution failed: %v", res.err), nil
		}
		return parseLsOutput(res.output, path), nil
	case <-time.After(30 * time.Second):
		return "", fmt.Errorf("command execution timed out after 30 seconds")
	}
}

func executeCommand(client *ssh.Client, command string) (string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()

	type result struct {
		output string
		err    error
	}
	resultCh := make(chan result, 1)

	go func() {
		output, err := session.CombinedOutput(command)
		resultCh <- result{output: string(output), err: err}
	}()

	select {
	case res := <-resultCh:
		if res.err != nil {
			return fmt.Sprintf("Command execution failed: %v\nOutput: %s", res.err, res.output), nil
		}
		return res.output, nil
	case <-time.After(30 * time.Second):
		return "", fmt.Errorf("command execution timed out after 30 seconds")
	}
}

func escapeShellArg(arg string) string {
	return "'" + replaceAll(arg, "'", "'\\''") + "'"
}

func replaceAll(s, old, new string) string {
	result := ""
	start := 0
	for {
		idx := indexOf(s, old, start)
		if idx == -1 {
			result += s[start:]
			break
		}
		result += s[start:idx] + new
		start = idx + len(old)
	}
	return result
}

func indexOf(s, substr string, start int) int {
	if start < 0 {
		start = 0
	}
	for i := start; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

func parseLsOutput(output, basePath string) string {
	lines := splitLines(output)
	result := fmt.Sprintf("Directory: %s\n", basePath)
	result += "Permissions\tLinks\tOwner\tGroup\tSize\tModification Time\tName\n"
	result += "----------------------------------------------------\n"

	for i, line := range lines {
		if i == 0 && startsWith(line, "total") {
			continue
		}
		line = trimSpace(line)
		if line == "" {
			continue
		}

		parts := splitFields(line)
		if len(parts) < 8 {
			continue
		}

		isDir := parts[0][0] == 'd'
		size, _ := strconv.ParseInt(parts[4], 10, 64)
		name := joinStrings(parts[7:], " ")

		sizeStr := fmt.Sprintf("%d", size)
		if size > 1024*1024 {
			sizeStr = fmt.Sprintf("%.2fM", float64(size)/1024/1024)
		} else if size > 1024 {
			sizeStr = fmt.Sprintf("%.2fK", float64(size)/1024)
		}

		fileType := "File"
		if isDir {
			fileType = "Directory"
		}

		result += fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s %s\t%s (%s)\n",
			parts[0], parts[1], parts[2], parts[3],
			sizeStr, parts[5], parts[6], name, fileType)
	}

	return result
}

func splitLines(s string) []string {
	result := []string{}
	current := ""
	for _, c := range s {
		if c == '\n' {
			result = append(result, current)
			current = ""
		} else {
			current += string(c)
		}
	}
	if current != "" {
		result = append(result, current)
	}
	return result
}

func startsWith(s, prefix string) bool {
	if len(s) < len(prefix) {
		return false
	}
	return s[:len(prefix)] == prefix
}

func trimSpace(s string) string {
	start := 0
	for start < len(s) && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	end := len(s)
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}

func splitFields(s string) []string {
	result := []string{}
	current := ""
	inSpace := false

	for _, c := range s {
		if c == ' ' || c == '\t' {
			if !inSpace && current != "" {
				result = append(result, current)
				current = ""
			}
			inSpace = true
		} else {
			inSpace = false
			current += string(c)
		}
	}
	if current != "" {
		result = append(result, current)
	}
	return result
}

func joinStrings(strs []string, sep string) string {
	result := ""
	for i, s := range strs {
		if i > 0 {
			result += sep
		}
		result += s
	}
	return result
}

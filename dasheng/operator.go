package dasheng

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/cloudwego/eino-ext/components/tool/commandline"
	"github.com/newsunlab86/yunshe/common/logger"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

const (
	CommandTimeout     = 30 * time.Second
	MaxOutputSize      = 10 * 1024 // 10KB
	OutputTruncatedMsg = "\n... [output truncated, exceeded size limit]"
)

type LocalOperator struct{}

func (l *LocalOperator) ReadFile(ctx context.Context, path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return err.Error(), nil
	}
	return string(b), nil
}

func (l *LocalOperator) WriteFile(ctx context.Context, path, content string) error {
	return os.WriteFile(path, []byte(content), 0o666)
}

func (l *LocalOperator) IsDirectory(ctx context.Context, path string) (bool, error) {
	return true, nil
}

func (l *LocalOperator) Exists(ctx context.Context, path string) (bool, error) {
	return true, nil
}

func (l *LocalOperator) RunCommand(ctx context.Context, command []string) (*commandline.CommandOutput, error) {
	for i, _ := range command {
		command[i] = strings.ReplaceAll(command[i], "\\\\", "\\")
		logger.Info("RunCommand", "command", command[i])
	}
	var shellCmd []string
	switch runtime.GOOS {
	case "windows":
		shellCmd = append([]string{"cmd.exe", "/C"}, command...)
	default:
		shellCmd = []string{"/bin/sh", "-c", strings.Join(command, " ")}
	}

	logger.Info("run command", "command", shellCmd)

	cmdCtx, cmdCancel := context.WithTimeout(ctx, CommandTimeout)
	defer cmdCancel()

	cmd := exec.CommandContext(cmdCtx, shellCmd[0], shellCmd[1:]...)

	outBuf := new(bytes.Buffer)
	errBuf := new(bytes.Buffer)
	cmd.Stdout = &limitedWriter{buf: outBuf, limit: MaxOutputSize}
	cmd.Stderr = &limitedWriter{buf: errBuf, limit: MaxOutputSize}

	err := cmd.Run()

	if cmdCtx.Err() == context.DeadlineExceeded {
		return &commandline.CommandOutput{
			Stdout: outBuf.String(),
			Stderr: fmt.Sprintf("Command execution timed out after %v", CommandTimeout),
		}, nil
	}

	stdout := outBuf.String()
	stderr := errBuf.String()
	if runtime.GOOS == "windows" {
		stdout = gbkToUtf8(outBuf.Bytes())
		stderr = gbkToUtf8(errBuf.Bytes())
	}
	if err != nil {
		err = fmt.Errorf("internal error:\ncommand: %v\n\nerr: %v\n\nexec error: %v", cmd.String(), err, stderr)
		return nil, err
	}
	return &commandline.CommandOutput{
		Stdout: stdout,
		Stderr: stderr,
	}, nil
}

type limitedWriter struct {
	buf       *bytes.Buffer
	limit     int
	truncated bool
}

func (lw *limitedWriter) Write(p []byte) (n int, err error) {
	if lw.buf.Len() >= lw.limit {
		if !lw.truncated {
			lw.buf.WriteString(OutputTruncatedMsg)
			lw.truncated = true
		}
		return len(p), nil
	}

	remaining := lw.limit - lw.buf.Len()
	if len(p) > remaining {
		p = p[:remaining]
	}
	return lw.buf.Write(p)
}

func gbkToUtf8(data []byte) string {
	reader := transform.NewReader(bytes.NewReader(data), simplifiedchinese.GBK.NewDecoder())
	result, err := io.ReadAll(reader)
	if err != nil {
		return string(data)
	}
	return string(result)
}

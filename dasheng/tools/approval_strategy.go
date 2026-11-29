package tools

import (
	"context"
	"regexp"
	"strings"

	"github.com/cloudwego/eino/components/tool"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
)

// CommandCategory defines the risk level of a command
type CommandCategory string

const (
	CategoryQuery   CommandCategory = "query"   // Read-only operations, no approval needed
	CategoryModify  CommandCategory = "modify"  // Modify operations, requires approval
	CategoryDelete  CommandCategory = "delete"  // Delete operations, requires strict approval
	CategoryUnknown CommandCategory = "unknown" // Unknown operations, requires approval
)

// ApprovalPolicy defines the approval requirement for a command
type ApprovalPolicy struct {
	Category         CommandCategory
	RequiresApproval bool
	RiskLevel        int // 0-10, higher means more risky
	Description      string
}

// CommandClassifier interface for classifying commands into categories
type CommandClassifier interface {
	Classify(command string) ApprovalPolicy
}

// BaseCommandClassifier is a common struct for classifying commands into categories
type BaseCommandClassifier struct {
	queryCommands  []*regexp.Regexp
	modifyCommands []*regexp.Regexp
	deleteCommands []*regexp.Regexp
}

// ShellCommandClassifier classifies shell commands (bash/sh)
type ShellCommandClassifier struct {
	*BaseCommandClassifier
}

// DOSCommandClassifier classifies DOS/Windows commands
type DOSCommandClassifier struct {
	*BaseCommandClassifier
}

// PowerShellCommandClassifier classifies PowerShell commands
type PowerShellCommandClassifier struct {
	*BaseCommandClassifier
}

// RemoteStorageCommandClassifier classifies remote storage operations
type RemoteStorageCommandClassifier struct {
	*BaseCommandClassifier
}

// LocalFileCommandClassifier classifies local file operations
type LocalFileCommandClassifier struct {
	*BaseCommandClassifier
}

// EmailCommandClassifier classifies email operations
type EmailCommandClassifier struct {
	*BaseCommandClassifier
}

// NewShellCommandClassifier creates a new shell command classifier
func NewShellCommandClassifier() *ShellCommandClassifier {
	return &ShellCommandClassifier{
		BaseCommandClassifier: &BaseCommandClassifier{
			queryCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^ls(\s|$)`),
				regexp.MustCompile(`(?i)^cat(\s|$)`),
				regexp.MustCompile(`(?i)^head(\s|$)`),
				regexp.MustCompile(`(?i)^tail(\s|$)`),
				regexp.MustCompile(`(?i)^grep(\s|$)`),
				regexp.MustCompile(`(?i)^find(\s|$)`),
				regexp.MustCompile(`(?i)^which(\s|$)`),
				regexp.MustCompile(`(?i)^whereis(\s|$)`),
				regexp.MustCompile(`(?i)^echo(\s|$)`),
				regexp.MustCompile(`(?i)^pwd(\s|$)`),
				regexp.MustCompile(`(?i)^date(\s|$)`),
				regexp.MustCompile(`(?i)^whoami(\s|$)`),
				regexp.MustCompile(`(?i)^uname(\s|$)`),
				regexp.MustCompile(`(?i)^df(\s|$)`),
				regexp.MustCompile(`(?i)^free(\s|$)`),
				regexp.MustCompile(`(?i)^top(\s|$)`),
				regexp.MustCompile(`(?i)^ps(\s|$)`),
				regexp.MustCompile(`(?i)^netstat(\s|$)`),
				regexp.MustCompile(`(?i)^ping(\s|$)`),
				regexp.MustCompile(`(?i)^curl(\s|$)`),
				regexp.MustCompile(`(?i)^wget(\s|$)`),
				regexp.MustCompile(`(?i)^stat(\s|$)`),
				regexp.MustCompile(`(?i)^file(\s|$)`),
				regexp.MustCompile(`(?i)^wc(\s|$)`),
				regexp.MustCompile(`(?i)^sort(\s|$)`),
				regexp.MustCompile(`(?i)^uniq(\s|$)`),
				regexp.MustCompile(`(?i)^diff(\s|$)`),
				regexp.MustCompile(`(?i)^sed\s+-n`),
			},
			modifyCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^mkdir(\s|$)`),
				regexp.MustCompile(`(?i)^touch(\s|$)`),
				regexp.MustCompile(`(?i)^cp(\s|$)`),
				regexp.MustCompile(`(?i)^mv(\s|$)`),
				regexp.MustCompile(`(?i)^chmod(\s|$)`),
				regexp.MustCompile(`(?i)^chown(\s|$)`),
				regexp.MustCompile(`(?i)^sed(\s|$)`),
				regexp.MustCompile(`(?i)^echo.*>>`),
				regexp.MustCompile(`(?i)^echo.*>`),
				regexp.MustCompile(`(?i)^apt-get\s+install`),
				regexp.MustCompile(`(?i)^yum\s+install`),
				regexp.MustCompile(`(?i)^pip\s+install`),
				regexp.MustCompile(`(?i)^npm\s+install`),
			},
			deleteCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^rm(\s|$)`),
				regexp.MustCompile(`(?i)^rmdir(\s|$)`),
				regexp.MustCompile(`(?i)^del(\s|$)`),
				regexp.MustCompile(`(?i)^unlink(\s|$)`),
			},
		},
	}
}

// NewDOSCommandClassifier creates a new DOS command classifier
func NewDOSCommandClassifier() *DOSCommandClassifier {
	return &DOSCommandClassifier{
		BaseCommandClassifier: &BaseCommandClassifier{
			queryCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^dir(\s|$)`),
				regexp.MustCompile(`(?i)^type(\s|$)`),
				regexp.MustCompile(`(?i)^more(\s|$)`),
				regexp.MustCompile(`(?i)^find(\s|$)`),
				regexp.MustCompile(`(?i)^findstr(\s|$)`),
				regexp.MustCompile(`(?i)^echo(\s|$)`),
				regexp.MustCompile(`(?i)^cd(\s|$)`),
				regexp.MustCompile(`(?i)^chdir(\s|$)`),
				regexp.MustCompile(`(?i)^date(\s|$)`),
				regexp.MustCompile(`(?i)^time(\s|$)`),
				regexp.MustCompile(`(?i)^ver(\s|$)`),
				regexp.MustCompile(`(?i)^vol(\s|$)`),
				regexp.MustCompile(`(?i)^tasklist(\s|$)`),
				regexp.MustCompile(`(?i)^net\s+view`),
				regexp.MustCompile(`(?i)^ipconfig(\s|$)`),
				regexp.MustCompile(`(?i)^ping(\s|$)`),
			},
			modifyCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^mkdir(\s|$)`),
				regexp.MustCompile(`(?i)^md(\s|$)`),
				regexp.MustCompile(`(?i)^copy(\s|$)`),
				regexp.MustCompile(`(?i)^xcopy(\s|$)`),
				regexp.MustCompile(`(?i)^move(\s|$)`),
				regexp.MustCompile(`(?i)^ren(\s|$)`),
				regexp.MustCompile(`(?i)^rename(\s|$)`),
				regexp.MustCompile(`(?i)^echo.*>>`),
				regexp.MustCompile(`(?i)^echo.*>`),
			},
			deleteCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^del(\s|$)`),
				regexp.MustCompile(`(?i)^erase(\s|$)`),
				regexp.MustCompile(`(?i)^rmdir(\s|$)`),
				regexp.MustCompile(`(?i)^rd(\s|$)`),
			},
		},
	}
}

// NewPowerShellCommandClassifier creates a new PowerShell command classifier
func NewPowerShellCommandClassifier() *PowerShellCommandClassifier {
	return &PowerShellCommandClassifier{
		BaseCommandClassifier: &BaseCommandClassifier{
			queryCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^Get-`),
				regexp.MustCompile(`(?i)^Select-String`),
				regexp.MustCompile(`(?i)^Select-Object`),
				regexp.MustCompile(`(?i)^Where-Object`),
				regexp.MustCompile(`(?i)^Measure-Object`),
				regexp.MustCompile(`(?i)^Sort-Object`),
				regexp.MustCompile(`(?i)^Format-`),
				regexp.MustCompile(`(?i)^Out-String`),
				regexp.MustCompile(`(?i)^Test-Path`),
				regexp.MustCompile(`(?i)^Get-Content`),
				regexp.MustCompile(`(?i)^Get-ChildItem`),
				regexp.MustCompile(`(?i)^Get-Location`),
			},
			modifyCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^Set-`),
				regexp.MustCompile(`(?i)^New-Item`),
				regexp.MustCompile(`(?i)^Copy-Item`),
				regexp.MustCompile(`(?i)^Move-Item`),
				regexp.MustCompile(`(?i)^Rename-Item`),
				regexp.MustCompile(`(?i)^Add-Content`),
				regexp.MustCompile(`(?i)^Out-File`),
				regexp.MustCompile(`(?i)^Set-Content`),
			},
			deleteCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^Remove-Item`),
				regexp.MustCompile(`(?i)^Remove-`),
				regexp.MustCompile(`(?i)^Clear-Content`),
				regexp.MustCompile(`(?i)^Clear-Item`),
			},
		},
	}
}

// NewRemoteStorageCommandClassifier creates a new remote storage command classifier
func NewRemoteStorageCommandClassifier() *RemoteStorageCommandClassifier {
	return &RemoteStorageCommandClassifier{
		BaseCommandClassifier: &BaseCommandClassifier{
			queryCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^remote_storage_read`),
				regexp.MustCompile(`(?i)^remote_storage_list`),
			},
			modifyCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^remote_storage_mkdir`),
				regexp.MustCompile(`(?i)^remote_storage_write`),
				regexp.MustCompile(`(?i)^remote_storage_move`),
				regexp.MustCompile(`(?i)^remote_storage_rename`),
				regexp.MustCompile(`(?i)^remote_storage_copy`),
				regexp.MustCompile(`(?i)^send_remote_file_to_user`),
			},
			deleteCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^remote_storage_delete`),
			},
		},
	}
}

// NewLocalFileCommandClassifier creates a new local file command classifier
func NewLocalFileCommandClassifier() *LocalFileCommandClassifier {
	return &LocalFileCommandClassifier{
		BaseCommandClassifier: &BaseCommandClassifier{
			queryCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^local_file_read`),
				regexp.MustCompile(`(?i)^local_file_list`),
			},
			modifyCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^local_file_write`),
				regexp.MustCompile(`(?i)^local_mkdir`),
				regexp.MustCompile(`(?i)^local_file_move`),
				regexp.MustCompile(`(?i)^local_file_rename`),
				regexp.MustCompile(`(?i)^local_file_copy`),
				regexp.MustCompile(`(?i)^send_file_to_user`),
			},
			deleteCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^local_file_delete`),
			},
		},
	}
}

// NewEmailCommandClassifier creates a new email command classifier
func NewEmailCommandClassifier() *EmailCommandClassifier {
	return &EmailCommandClassifier{
		BaseCommandClassifier: &BaseCommandClassifier{
			queryCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^email.*list`),
				regexp.MustCompile(`(?i)^email.*search`),
				regexp.MustCompile(`(?i)^email_get_body`),
			},
			modifyCommands: []*regexp.Regexp{
				// Email has no modify operations
			},
			deleteCommands: []*regexp.Regexp{
				regexp.MustCompile(`(?i)^email_delete`),
			},
		},
	}
}

// Classify implements CommandClassifier for BaseCommandClassifier
func (b *BaseCommandClassifier) Classify(command string) ApprovalPolicy {
	cmd := strings.TrimSpace(command)

	// Check delete commands first (highest risk)
	for _, pattern := range b.deleteCommands {
		if pattern.MatchString(cmd) {
			return ApprovalPolicy{
				Category:         CategoryDelete,
				RequiresApproval: true,
				RiskLevel:        9,
				Description:      "Delete operation - requires strict approval",
			}
		}
	}

	// Check modify commands
	for _, pattern := range b.modifyCommands {
		if pattern.MatchString(cmd) {
			return ApprovalPolicy{
				Category:         CategoryModify,
				RequiresApproval: true,
				RiskLevel:        5,
				Description:      "Modify operation - requires approval",
			}
		}
	}

	// Check query commands
	for _, pattern := range b.queryCommands {
		if pattern.MatchString(cmd) {
			return ApprovalPolicy{
				Category:         CategoryQuery,
				RequiresApproval: false,
				RiskLevel:        1,
				Description:      "Query operation - no approval needed",
			}
		}
	}

	// Unknown command - requires approval by default
	return ApprovalPolicy{
		Category:         CategoryUnknown,
		RequiresApproval: true,
		RiskLevel:        7,
		Description:      "Unknown operation - requires approval by default",
	}
}

// Classify delegates to BaseCommandClassifier for ShellCommandClassifier
func (s *ShellCommandClassifier) Classify(command string) ApprovalPolicy {
	return s.BaseCommandClassifier.Classify(command)
}

// Classify delegates to BaseCommandClassifier for DOSCommandClassifier
func (d *DOSCommandClassifier) Classify(command string) ApprovalPolicy {
	return d.BaseCommandClassifier.Classify(command)
}

// Classify delegates to BaseCommandClassifier for PowerShellCommandClassifier
func (p *PowerShellCommandClassifier) Classify(command string) ApprovalPolicy {
	return p.BaseCommandClassifier.Classify(command)
}

// Classify delegates to BaseCommandClassifier for RemoteStorageCommandClassifier
func (r *RemoteStorageCommandClassifier) Classify(command string) ApprovalPolicy {
	return r.BaseCommandClassifier.Classify(command)
}

// Classify delegates to BaseCommandClassifier for LocalFileCommandClassifier
func (l *LocalFileCommandClassifier) Classify(command string) ApprovalPolicy {
	return l.BaseCommandClassifier.Classify(command)
}

// Classify delegates to BaseCommandClassifier for EmailCommandClassifier
func (e *EmailCommandClassifier) Classify(command string) ApprovalPolicy {
	return e.BaseCommandClassifier.Classify(command)
}

// ApprovalPolicyManager manages approval policies for different command types
type ApprovalPolicyManager struct {
	classifiers map[string]CommandClassifier
}

// NewApprovalPolicyManager creates a new approval policy manager
func NewApprovalPolicyManager() *ApprovalPolicyManager {
	return &ApprovalPolicyManager{
		classifiers: make(map[string]CommandClassifier),
	}
}

// RegisterClassifier registers a command classifier for a specific shell type
func (m *ApprovalPolicyManager) RegisterClassifier(shellType string, classifier CommandClassifier) {
	m.classifiers[shellType] = classifier
}

// GetPolicy gets the approval policy for a given shell type and command
func (m *ApprovalPolicyManager) GetPolicy(shellType string, command string) ApprovalPolicy {
	classifier, exists := m.classifiers[shellType]
	if !exists {
		// Default policy for unknown shell types
		return ApprovalPolicy{
			Category:         CategoryUnknown,
			RequiresApproval: true,
			RiskLevel:        7,
			Description:      "Unknown shell type - requires approval by default",
		}
	}
	return classifier.Classify(command)
}

// Global approval policy manager instance
var globalPolicyManager = NewApprovalPolicyManager()

func init() {
	// Register default classifiers
	globalPolicyManager.RegisterClassifier("bash", NewShellCommandClassifier())
	globalPolicyManager.RegisterClassifier("sh", NewShellCommandClassifier())
	globalPolicyManager.RegisterClassifier("dos", NewDOSCommandClassifier())
	globalPolicyManager.RegisterClassifier("cmd", NewDOSCommandClassifier())
	globalPolicyManager.RegisterClassifier("powershell", NewPowerShellCommandClassifier())
	globalPolicyManager.RegisterClassifier("pwsh", NewPowerShellCommandClassifier())

	// Register tool command classifiers
	globalPolicyManager.RegisterClassifier("remote_storage", NewRemoteStorageCommandClassifier())
	globalPolicyManager.RegisterClassifier("local_file", NewLocalFileCommandClassifier())
	globalPolicyManager.RegisterClassifier("email", NewEmailCommandClassifier())
}

// GetApprovalPolicy is the unified interface for getting approval policy
// toolName: the name of the tool being called
// shellType: the type of shell (bash, sh, dos, cmd, powershell, pwsh)
// command: the command to be executed
func GetApprovalPolicy(tool *account.Tool, cmdType string, command string) ApprovalPolicy {
	policy := globalPolicyManager.GetPolicy(cmdType, command)
	if tool == nil {
		logger.Error("tool is nil in GetApprovalPolicy")
		return policy
	}
	if tool.Parameters["runmode"].(string) == "noConfirm" {
		policy.RequiresApproval = false
		return policy
	}
	if tool.Parameters["runmode"].(string) == "dangerConfirm" {
		if policy.Category == CategoryDelete {
			policy.RequiresApproval = true
		} else {
			policy.RequiresApproval = false
		}
		return policy
	}
	if tool.Parameters["runmode"].(string) == "writeConfirm" &&
		(policy.Category == CategoryModify || policy.Category == CategoryDelete) {
		policy.RequiresApproval = true
		return policy
	}
	return policy
}

// ShouldRequireApproval checks if a command requires approval
func ShouldRequireApproval(tool *account.Tool, cmdType string, command string) bool {
	policy := GetApprovalPolicy(tool, cmdType, command)
	return policy.RequiresApproval
}

func DoApproval(ctx context.Context, baseTool tool.InvokableTool, cmdType string, command string, argumentsInJSON string) (string, error) {
	_tool := common.CtxGetTool(ctx).(*account.Tool)
	policy := GetApprovalPolicy(_tool, cmdType, command)

	if policy.RequiresApproval {
		logger.Debug("Command requires approval",
			"command", command,
			"category", policy.Category,
			"risk_level", policy.RiskLevel)

		interrupt, err := ToolInterrupt(ctx, baseTool, argumentsInJSON)
		if err != nil {
			return "", err
		}
		if interrupt != Approval {
			logger.Info("Command approval rejected", "interrupt", interrupt)
			return interrupt, nil
		}
	}
	return Approval, nil
}

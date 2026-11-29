package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/proxy/email"
)

var emailDeleteToolInfo = &schema.ToolInfo{
	Name: "email_delete",
	Desc: `Delete email by email account name, folder and email UID

Parameters:
- account_name: Email account name (configured by user)
- folder: Email folder, default is "INBOX"
- uid: Email UID (obtained from email list)`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"account_name": {
			Type:     "string",
			Desc:     "Email account name",
			Required: true,
		},
		"folder": {
			Type:     "string",
			Desc:     "Email folder, default is INBOX",
			Required: false,
		},
		"uid": {
			Type:     "integer",
			Desc:     "Email UID",
			Required: true,
		},
	}),
}

func NewEmailDeleteTool() tool.InvokableTool {
	return &emailDeleteTool{}
}

type emailDeleteTool struct{}

func (e *emailDeleteTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return emailDeleteToolInfo, nil
}

type emailDeleteInput struct {
	AccountName string `json:"account_name"`
	Folder      string `json:"folder"`
	UID         uint32 `json:"uid"`
}

func (e *emailDeleteTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun email_delete.", "argumentsInJSON", argumentsInJSON)
	input := &emailDeleteInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.AccountName == "" {
		return "account_name cannot be empty", nil
	}
	if input.UID == 0 {
		return "uid cannot be empty", nil
	}

	if input.Folder == "" {
		input.Folder = "INBOX"
	}

	interrupt, err := DoApproval(ctx, e, "bash", "email_delete", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Command approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	emailClient, err := email.NewEmailClientAgent(ctx, input.AccountName)
	if err != nil {
		return fmt.Sprintf("Failed to create email client agent: %v", err), nil
	}

	err = emailClient.DeleteEmails(input.Folder, []uint32{input.UID})
	if err != nil {
		return fmt.Sprintf("Failed to delete email from folder %s: %v", input.Folder, err), nil
	}

	return fmt.Sprintf("Deleted email with UID %d successfully", input.UID), nil
}

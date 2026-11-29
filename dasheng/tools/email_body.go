package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/proxy/email"
)

var emailGetBodyToolInfo = &schema.ToolInfo{
	Name: "email_get_body",
	Desc: `Get email body content by email account name, folder and email UID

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

func NewEmailGetBodyTool() tool.InvokableTool {
	return &emailGetBodyTool{}
}

type emailGetBodyTool struct{}

func (e *emailGetBodyTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return emailGetBodyToolInfo, nil
}

type emailGetBodyInput struct {
	AccountName string `json:"account_name"`
	Folder      string `json:"folder"`
	UID         uint32 `json:"uid"`
}

func (e *emailGetBodyTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun email_get_body...", "argumentsInJSON", argumentsInJSON)
	input := &emailGetBodyInput{}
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

	emailClient, err := email.NewEmailClientAgent(ctx, input.AccountName)
	if err != nil {
		return fmt.Sprintf("Failed to create email client: %v", err), nil
	}

	req := email.FetchEmailsRequest{
		ListRequest: common.ListRequest{
			Remote: input.Folder,
			Limit:  1,
			Offset: 0,
		},
		UID:     input.UID,
		UIDBody: true,
	}
	messages, _, err := emailClient.FetchEmails(req)
	if err != nil {
		return fmt.Sprintf("Failed to fetch email: %v", err), nil
	}

	if len(messages) == 0 {
		return "Email not found", nil
	}

	msg := messages[0]
	result := fmt.Sprintf("Email Details:\nSubject: %s\nFrom: %s\nTo: %s\nCc: %s\nTime: %s\n\nBody:\n%s",
		msg.Ext.Subject,
		msg.Ext.From,
		fmt.Sprintf("%v", msg.Ext.To),
		fmt.Sprintf("%v", msg.Ext.Cc),
		msg.ModTime,
		msg.Ext.HTMLBody)

	return result, nil
}

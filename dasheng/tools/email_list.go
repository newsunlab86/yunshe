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

var emailToolInfo = &schema.ToolInfo{
	Name: "email",
	Desc: `Handle email operations
* Supports fetching emails from specified email accounts
* Supports listing email accounts
* Supports searching emails

Parameters:
- action: Operation type, supports: list or search
- account_name: Email account name (user configured name)
- folder: Email folder, default "INBOX"
- limit: Default 10
- query: Search keyword, only used when search action is specified`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"action": {
			Type:     "string",
			Desc:     "Operation type, supports: list or search",
			Required: true,
		},
		"account_name": {
			Type:     "string",
			Desc:     "Email account name (user configured name)",
			Required: true,
		},
		"folder": {
			Type:     "string",
			Desc:     "Email folder, default \"INBOX\"",
			Required: false,
		},
		"limit": {
			Type:     "integer",
			Desc:     "Default 10",
			Required: false,
		},
		"query": {
			Type:     "string",
			Desc:     "Search keyword, only used when search action is specified",
			Required: false,
		},
	}),
}

func NewEmailTool() tool.InvokableTool {
	return &emailTool{}
}

type emailTool struct{}

func (e *emailTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return emailToolInfo, nil
}

type emailInput struct {
	Action      string `json:"action"`
	AccountName string `json:"account_name"`
	Folder      string `json:"folder"`
	Limit       int    `json:"limit"`
	Query       string `json:"query"`
}

func (e *emailTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun email...", "argumentsInJSON", argumentsInJSON)
	input := &emailInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.Action == "" {
		return "action cannot be empty", nil
	}
	if input.AccountName == "" {
		return "account_name cannot be empty", nil
	}

	if input.Folder == "" {
		input.Folder = "INBOX"
	}
	if input.Limit <= 0 {
		input.Limit = 10
	}

	emailClient, err := email.NewEmailClientAgent(ctx, input.AccountName)
	if err != nil {
		return fmt.Sprintf("Create email client failed: %v", err), nil
	}

	switch input.Action {
	case "list":
		req := email.FetchEmailsRequest{
			ListRequest: common.ListRequest{
				Remote: input.Folder,
				Limit:  input.Limit,
				Offset: 0,
			},
		}
		messages, _, err := emailClient.FetchEmails(req)
		if err != nil {
			return fmt.Sprintf("Fetch emails failed: %v", err), nil
		}
		return formatEmailList(messages), nil

	case "search":
		req := email.SearchEmailsRequest{
			SearchRequest: common.SearchRequest{
				Remote: input.Folder,
				Query:  input.Query,
			},
			Limit: input.Limit,
		}
		messages, err := emailClient.SearchEmails(req)
		if err != nil {
			return fmt.Sprintf("Search emails failed: %v", err), nil
		}
		return formatEmailList(messages), nil

	default:
		return fmt.Sprintf("Unsupported action type: %s", input.Action), nil
	}
}

func formatEmailList(messages []email.EmailMessage) string {
	if len(messages) == 0 {
		return "No emails found."
	}

	result := "Email list:\n"
	for _, msg := range messages {
		result += fmt.Sprintf("UID %d Subject: %s\n   From: %s\n   Time: %s\n\n",
			msg.Ext.UID,
			msg.Ext.Subject,
			msg.Ext.From,
			msg.ModTime)
	}
	return result
}

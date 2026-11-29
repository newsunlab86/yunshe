package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
)

var serviceListToolInfo = &schema.ToolInfo{
	Name: "service_list",
	Desc: `List all services configured by the user.
It returns each service's display name and type, and the display name can be used as service_name in the service_config tool.`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{}),
}

func NewServiceListTool() tool.InvokableTool {
	return &serviceListTool{}
}

type serviceListTool struct{}

func (r *serviceListTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return serviceListToolInfo, nil
}

func (r *serviceListTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun service_list.", "argumentsInJSON", argumentsInJSON)

	acc, ok := common.CtxGetAccount(ctx).(*account.Account)
	if !ok || acc == nil {
		return "Failed to get account information", nil
	}

	services := acc.Fields.Properties.Tools
	if len(services) == 0 {
		return "No service configured by user", nil
	}

	result := "User configured services:"
	for _, service := range services {
		displayName, ok := service.Parameters["displayName"].(string)
		if !ok || displayName == "" {
			displayName = service.Name
		}
		result += fmt.Sprintf("\n- display_name: %s, type: %s", displayName, service.Type)
	}
	return result, nil
}

var serviceConfigToolInfo = &schema.ToolInfo{
	Name: "service_config",
	Desc: `Get service configuration
- service_name: Service name configured by user`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"service_name": {
			Type:     "string",
			Desc:     "Service name configured by user",
			Required: true,
		},
	}),
}

func NewServiceConfigTool() tool.InvokableTool {
	return &serviceConfigTool{}
}

type serviceConfigTool struct{}

func (r *serviceConfigTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return serviceConfigToolInfo, nil
}

type serviceConfigInput struct {
	ServiceName string `json:"service_name"`
}

func (r *serviceConfigTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun service_config.", "argumentsInJSON", argumentsInJSON)
	input := &serviceConfigInput{}
	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}

	if input.ServiceName == "" {
		return "service_name cannot be empty", nil
	}

	acc := common.CtxGetAccount(ctx).(*account.Account)
	if acc == nil {
		return "Failed to get account information", nil
	}
	serviceTool := acc.GetToolByName(input.ServiceName)
	if serviceTool == nil {
		return fmt.Sprintf("Service configuration not found for service: %s", input.ServiceName), nil
	}
	return fmt.Sprintf(`Service "%s" configuration: "%s"`, input.ServiceName, serviceTool.Type), nil
}

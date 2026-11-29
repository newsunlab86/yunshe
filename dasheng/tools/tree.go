package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cloudwego/eino-ext/components/tool/commandline"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/dasheng/utils"
)

var treeToolInfo = &schema.ToolInfo{
	Name: "tree",
	Desc: "This tool is used to view the directory tree structure within the task workspace.\n" +
		"The parameter is the path to be viewed (relative to task directory or absolute path).\n" +
		"It returns the complete directory tree structure under that path.\n" +
		"WARNING: This tool recursively scans the entire directory tree and may take a long time for large directories.\n" +
		"Command execution has a 30-second timeout and output is limited to 10KB.",
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"path": {
			Type:     schema.String,
			Desc:     "Directory path to view (relative to task directory or absolute path)",
			Required: true,
		},
	}),
}

func NewTreeTool(op commandline.Operator) tool.InvokableTool {
	return &tree{op: op}
}

type tree struct {
	op commandline.Operator
}

func (t *tree) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return treeToolInfo, nil
}

type treeInput struct {
	Path string `json:"path"`
}

func (t *tree) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	input := &treeInput{}

	err := json.Unmarshal([]byte(argumentsInJSON), input)
	if err != nil {
		return "", err
	}
	if len(input.Path) == 0 {
		return "path can not be empty", nil
	}
	o := tool.GetImplSpecificOptions(&utils.Options{Op: t.op}, opts...)
	taskPath, ok := utils.TaskAbsPath(ctx, input.Path)
	if !ok {
		return "", fmt.Errorf("Just can find task directory. Path = %s", taskPath)
	}
	output, err := o.Op.RunCommand(ctx, []string{"find", taskPath})
	if err != nil {
		if strings.HasPrefix(err.Error(), "internal error") {
			return err.Error(), nil
		}
		return "", err
	}
	return utils.FormatCommandOutput(output), nil
}

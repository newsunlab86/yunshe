package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng/utils"
	"github.com/newsunlab86/yunshe/storage"
)

var sendFileToolInfo = &schema.ToolInfo{
	Name: "send_file_to_user",
	Desc: `Send a local file to the current chat user as an attachment, image, voice message or video
- path: File path to send (relative to task directory, or absolute path for external resources)
- file_name: Optional display name of the file, default is the base name of path

Supported media types are inferred from the file extension:
- image: jpg, jpeg, png, gif (max 20MB)
- voice: amr, mp3, wav (max 2MB)
- video: mp4 (max 10MB)
- file: pdf, doc, docx, xls, xlsx, ppt, pptx, zip, rar (max 20MB)

Note: Relative paths are resolved to Workspace/tasks/{task-id}/path
Absolute paths are treated as external resources

Use this tool when the user asks to send/receive/deliver a file or media, for example
"send d:\sam\file.doc to", "send me the report.xlsx", "send the generated image to me", "send the video to me as a file"`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"path": {
			Type:     "string",
			Desc:     "File path to send (relative or absolute)",
			Required: true,
		},
		"file_name": {
			Type:     "string",
			Desc:     "Display name of the file, default is the base name of path; keep the original extension so the media type can be inferred",
			Required: false,
		},
	}),
}

func NewSendFileTool() tool.InvokableTool {
	return &sendFileTool{}
}

type sendFileTool struct{}

func (t *sendFileTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return sendFileToolInfo, nil
}

type sendFileInput struct {
	Path     string `json:"path"`
	FileName string `json:"file_name"`
}

func (t *sendFileTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun send_file_to_user.", "argumentsInJSON", argumentsInJSON)
	input := &sendFileInput{}
	if err := json.Unmarshal([]byte(argumentsInJSON), input); err != nil {
		return "", err
	}

	if input.Path == "" {
		return "path cannot be empty", nil
	}

	absPath, ok := utils.TaskAbsPath(ctx, input.Path)
	if !ok {
		interrupt, err := DoApproval(ctx, t, "local_file", "send_file_to_user", argumentsInJSON)
		if err != nil {
			return "Call interrupt failed", err
		}
		if interrupt != Approval {
			logger.Info("Send file approval rejected", "interrupt", interrupt)
			return interrupt, nil
		}
	}

	localStore, err := storage.NewLocalStorage(filepath.Dir(absPath))
	if err != nil {
		return fmt.Sprintf("Failed to create local storage client: %v", err), nil
	}
	fileName := filepath.Base(absPath)

	sender, ok := common.CtxGetFileSender(ctx)
	if !ok {
		return "Current channel does not support sending files", nil
	}

	if err := sender.SendFile(ctx, localStore, fileName); err != nil {
		logger.ErrorCtx(ctx, "send file failed", "err", err, "path", absPath)
		return fmt.Sprintf("Failed to send file: %v", err), nil
	}

	return fmt.Sprintf("File sent successfully: %s", fileName), nil
}

var sendRemoteFileToolInfo = &schema.ToolInfo{
	Name: "send_remote_file_to_user",
	Desc: `Send a file stored in a remote storage service to the current chat user as an attachment, image, voice message or video
- storage_name: Storage service name (configured in user settings)
- path: File path in the remote storage to send

Supported media types are inferred from the file extension:
- image: jpg, jpeg, png, gif (max 20MB)
- voice: amr, mp3, wav (max 2MB)
- video: mp4 (max 10MB)
- file: pdf, doc, docx, xls, xlsx, ppt, pptx, zip, rar (max 20MB)

Use this tool when the user asks to send/receive/deliver a file that lives in a remote storage,
for example "send me the report.xlsx from Aliyun S3", "send the generated image to me as a file"
The file is read directly from the storage service, no local copy is created.`,
	ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
		"storage_name": {
			Type:     "string",
			Desc:     "Storage service name",
			Required: true,
		},
		"path": {
			Type:     "string",
			Desc:     "File path in the remote storage to send",
			Required: true,
		},
	}),
}

func NewSendRemoteFileTool() tool.InvokableTool {
	return &sendRemoteFileTool{}
}

type sendRemoteFileTool struct{}

func (t *sendRemoteFileTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return sendRemoteFileToolInfo, nil
}

type sendRemoteFileInput struct {
	StorageName string `json:"storage_name"`
	Path        string `json:"path"`
}

func (t *sendRemoteFileTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.Info("InvokableRun send_remote_file_to_user.", "argumentsInJSON", argumentsInJSON)
	input := &sendRemoteFileInput{}
	if err := json.Unmarshal([]byte(argumentsInJSON), input); err != nil {
		return "", err
	}

	if input.StorageName == "" {
		return "storage_name cannot be empty", nil
	}
	if input.Path == "" {
		return "path cannot be empty", nil
	}

	acc, ok := common.CtxGetAccount(ctx).(*account.Account)
	if !ok || acc == nil {
		return "Failed to get account information", nil
	}
	storageTool := acc.GetToolByName(input.StorageName)
	if storageTool == nil {
		return fmt.Sprintf("Storage configuration not found: %s", input.StorageName), nil
	}

	interrupt, err := DoApproval(ctx, t, "remote_storage", "send_remote_file_to_user", argumentsInJSON)
	if err != nil {
		return "Call interrupt failed", err
	}
	if interrupt != Approval {
		logger.Info("Send remote file approval rejected", "interrupt", interrupt)
		return interrupt, nil
	}

	store, err := storage.GetStorage(storageTool.Type, storageTool.Parameters, storageTool.Name)
	if err != nil {
		return fmt.Sprintf("Failed to create storage client: %v", err), nil
	}

	sender, ok := common.CtxGetFileSender(ctx)
	if !ok {
		return "Current channel does not support sending files", nil
	}

	if err := sender.SendFile(ctx, store, input.Path); err != nil {
		logger.ErrorCtx(ctx, "send remote file failed", "err", err, "storage", input.StorageName, "path", input.Path)
		return fmt.Sprintf("Failed to send file: %v", err), nil
	}

	return fmt.Sprintf("File sent successfully: %s", input.Path), nil
}

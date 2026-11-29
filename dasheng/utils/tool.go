package utils

import (
	"context"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/eino-ext/components/tool/commandline"
	"github.com/cloudwego/eino/schema"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/dasheng/session"
)

type Options struct {
	Op commandline.Operator
}

func IsBinaryFile(content []byte) bool {
	if len(content) == 0 {
		return false
	}

	if len(content) >= 2 {
		// UTF-16 LE: FF FE
		// UTF-16 BE: FE FF
		if (content[0] == 0xFF && content[1] == 0xFE) ||
			(content[0] == 0xFE && content[1] == 0xFF) {
			return false
		}
	}

	if len(content) >= 3 && content[0] == 0xEF && content[1] == 0xBB && content[2] == 0xBF {
		return false
	}

	checkLen := 512
	if len(content) < checkLen {
		checkLen = len(content)
	}

	for i := 0; i < checkLen; i++ {
		b := content[i]
		if b < 32 && b != 9 && b != 10 && b != 13 {
			return true
		}
	}

	if !utf8.Valid(content[:checkLen]) {
		return true
	}

	return false
}

func TaskRootPath(ctx context.Context) (string, bool) {
	acc := common.CtxGetAccount(ctx).(*account.Account)
	if acc == nil {
		return "", false
	}

	taskSession := common.CtxGetTaskSession(ctx)
	if taskSession == nil {
		return "", false
	}

	config := acc.Fields.Properties.Config.ChatList
	taskPath := filepath.FromSlash(config["remote"].(string))
	sess := taskSession.(*session.UserTask[*schema.Message])
	// workspace/config["remote"]("tasks")/taskName/taskID/{chat-list/scripts...}
	root := filepath.Join(
		acc.GetWorkspace(),
		taskPath,
		sess.GetTool().Name,
		sess.GetTaskID())
	return root, true
}

func ScriptPath(ctx context.Context, path string) (string, bool) {
	base, ok := TaskRootPath(ctx)
	if !ok {
		return path, false
	}
	return filepath.Join(base, "scripts", path), true
}

func TaskAbsPath(ctx context.Context, path string) (string, bool) {
	root, ok := TaskRootPath(ctx)
	if !ok {
		return path, false
	}
	if !filepath.IsAbs(path) {
		return filepath.Join(root, path), true
	}
	if strings.HasPrefix(path, root) {
		return path, true
	}
	return path, false
}

package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/storage"
	"github.com/newsunlab86/yunshe/tool/cron"
	yunshecron "github.com/newsunlab86/yunshe/tool/cron"
)

type StorageProxy struct {
	config *common.StorageConfig
}

// storageOperation defines the function signature for cross-storage operations
type storageOperation func(src, dst storage.Storage, srcRemote, dstRemote string) error

// singleStorageOperation defines the function signature for single-storage operations
type singleStorageOperation func(stor storage.Storage, srcRemote, dstRemote string) error

func NewStorageProxy(config *common.StorageConfig) *StorageProxy {
	return &StorageProxy{config: config}
}

func getStorageByTask(task *yunshecron.Task, fs string) (storage.Storage, error) {
	fields, err := account.GetUserByUID(task.UserID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user account: %w", err)
	}
	acc := account.Instance().CreateAccount(fields)
	fs = strings.TrimSuffix(fs, ":")
	storageConfig := acc.GetTool(fs)
	if storageConfig == nil {
		logger.Error("Invalid storage config")
		return nil, errors.New("Invalid storage config")
	}

	newParams := make(map[string]interface{})
	for k, v := range storageConfig.Parameters {
		newParams[k] = v
	}
	newParams["accessCode"] = task.AccessCode

	return storage.GetStorage(storageConfig.Type, storageConfig.Parameters, storageConfig.Name)
}

func getStorageClient(c context.Context, fs string) (storage.Storage, error) {
	accessCode := ""
	if auth := common.CtxGetAuth(c); auth != nil {
		accessCode = auth.(string)
	}
	if accessCode == "" {
		logger.Error("Invalid access code")
		return nil, errors.New("Invalid access code")
	}
	acc := account.Instance().GetAccount(accessCode)
	fs = strings.TrimSuffix(fs, ":")
	storageConfig := acc.GetTool(fs)
	if storageConfig == nil {
		logger.Error("Invalid storage config")
		return nil, errors.New("Invalid storage config")
	}

	newParams := make(map[string]interface{})
	for k, v := range storageConfig.Parameters {
		newParams[k] = v
	}
	newParams["accessCode"] = accessCode

	return storage.GetStorage(storageConfig.Type, newParams, storageConfig.Name)
}

func (proxy *StorageProxy) Handle(r chi.Router) {
	// Create
	r.Post("/operations/uploadfile", proxy.Upload)
	r.Post("/operations/mkdir", proxy.MakeDir)

	// Retrieve
	r.Post("/operations/list", proxy.List)
	r.Post("/operations/stat", proxy.Stat)
	r.Get("/*", proxy.Download)

	// Update
	r.Post("/operations/attributes", proxy.Attributes)

	// Delete
	r.Post("/operations/deletefile", proxy.Delete)
	r.Post("/operations/purge", proxy.Purge)

	// Move
	r.Post("/operations/movefile", proxy.MoveFile)
	r.Post("/sync/move", proxy.Move)

	// Copy
	r.Post("/operations/copyfile", proxy.CopyFile)
	r.Post("/sync/copy", proxy.Copy)
}

func (proxy *StorageProxy) MakeDir(w http.ResponseWriter, r *http.Request) {
	var req common.ObjectRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Remote == "" {
		common.Success(w, map[string]string{
			"name": req.Remote,
		}, "Directory created successfully")
		return
	}

	stor, err := getStorageClient(r.Context(), req.Fs)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	item, err := stor.Stat(req.Remote)
	if err == nil && item != nil {
		common.Success(w, map[string]string{
			"name": req.Remote,
		}, "Directory created successfully")
		return
	}

	err = stor.MkdirAll(req.Remote)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, map[string]string{
		"name": req.Remote,
	}, "Directory created successfully")
}

func (proxy *StorageProxy) Purge(w http.ResponseWriter, r *http.Request) {
	var req common.ObjectRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Remote == "" {
		common.BadRequest(w, fmt.Errorf("folder name is required"))
		return
	}

	stor, err := getStorageClient(r.Context(), req.Fs)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	err = stor.Purge(req.Remote)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	common.Success(w, map[string]string{
		"name": req.Remote,
	}, "Files removed successfully")
}

func (proxy *StorageProxy) List(w http.ResponseWriter, r *http.Request) {
	var req common.ListRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	stor, err := getStorageClient(r.Context(), req.Fs)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	objects, err := stor.List(req.Remote, req.Offset, req.Limit)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	common.Success(w, map[string]interface{}{
		"total": objects.Total,
		"list":  objects.List,
	}, "Fetch files successfully")
}

func (proxy *StorageProxy) Upload(w http.ResponseWriter, r *http.Request) {
	fs := r.URL.Query().Get("fs")
	remote := r.URL.Query().Get("remote")

	if fs == "" {
		common.BadRequest(w, fmt.Errorf("invalid parameter"))
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		common.BadRequest(w, err)
		return
	}
	defer file.Close()

	stor, err := getStorageClient(r.Context(), fs)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	err = stor.WriteFile(remote+"/"+header.Filename, file)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	common.Success(w, map[string]string{}, "File uploaded successfully")
}

func (proxy *StorageProxy) Attributes(w http.ResponseWriter, r *http.Request) {
	var req common.MarkRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Fs == "" || req.Remote == "" {
		common.BadRequest(w, fmt.Errorf("invalid parameter"))
		return
	}

	common.Success(w, nil, "Emails marked successfully")
}

func ParseFS(fs string) (string, string, error) {
	idx := strings.Index(fs, ":")
	if idx == -1 {
		return "", "", fmt.Errorf("invalid fs format, expected 'uuid:path', got: %s", fs)
	}
	return fs[:idx], fs[idx+1:], nil
}

// handleDualStorageOperation handles the common pattern for move/copy operations
func (proxy *StorageProxy) handleDualStorageOperation(
	w http.ResponseWriter,
	r *http.Request,
	singleOp singleStorageOperation,
	crossOp storageOperation,
	successMsg string,
) {
	var req common.MoveFileRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.DstFS == "" || req.DstRemote == "" || req.SrcFS == "" || req.SrcRemote == "" {
		common.BadRequest(w, fmt.Errorf("invalid parameter"))
		return
	}

	storSrc, err := getStorageClient(r.Context(), req.SrcFS)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	storDst, err := getStorageClient(r.Context(), req.DstFS)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.SrcFS == req.DstFS {
		if req.SrcRemote == req.DstRemote {
			common.BadRequest(w, fmt.Errorf("source and destination must be different"))
			return
		}
		if err := singleOp(storSrc, req.SrcRemote, req.DstRemote); err != nil {
			common.BadRequest(w, err)
			return
		}
		common.Success(w, nil, successMsg)
		return
	}

	if err := crossOp(storSrc, storDst, req.SrcRemote, req.DstRemote); err != nil {
		common.InternalError(w, err)
		return
	}
	common.Success(w, nil, successMsg)
}

func (proxy *StorageProxy) MoveFile(w http.ResponseWriter, r *http.Request) {
	proxy.handleDualStorageOperation(
		w, r,
		func(stor storage.Storage, src, dst string) error {
			return stor.MoveFile(src, dst)
		},
		storage.MoveFile,
		"File moved successfully",
	)
}

func (proxy *StorageProxy) Move(w http.ResponseWriter, r *http.Request) {
	// dstFs: "7262a7cb-00ba-4100-a004-8f9506fa5bda:D:/Data/Yunshe"
	// srcFs: "7262a7cb-00ba-4100-a004-8f9506fa5bda:D:/Data/Yunshe"
	defer r.Body.Close()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		common.BadRequest(w, err)
		return
	}
	task, err := cron.GetService().CreateImmediateTask(r.Context(), "Move Files", cron.CommandStorageMove, string(body), proxy)
	if err != nil {
		common.InternalError(w, err)
		return
	}
	common.Success(w, map[string]string{
		"taskID": task.ID,
	}, "Task created successfully")
}

func (proxy *StorageProxy) CopyFile(w http.ResponseWriter, r *http.Request) {
	proxy.handleDualStorageOperation(
		w, r,
		func(stor storage.Storage, src, dst string) error {
			return stor.CopyFile(src, dst)
		},
		storage.CopyFile,
		"File copied successfully",
	)
}

func (proxy *StorageProxy) Copy(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		common.BadRequest(w, err)
		return
	}
	task, err := cron.GetService().CreateImmediateTask(r.Context(), "Copy Files", cron.CommandStorageCopy, string(body), proxy)
	if err != nil {
		common.InternalError(w, err)
		return
	}
	common.Success(w, map[string]string{
		"taskID": task.ID,
	}, "Task created successfully")
}

func (proxy *StorageProxy) Delete(w http.ResponseWriter, r *http.Request) {
	var req common.ObjectRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Remote == "" || req.Fs == "" {
		common.BadRequest(w, fmt.Errorf("invalid parameter"))
		return
	}

	stor, err := getStorageClient(r.Context(), req.Fs)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	err = stor.Delete(req.Remote)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	common.Success(w, nil, "Files deleted successfully")
}

func (proxy *StorageProxy) Stat(w http.ResponseWriter, r *http.Request) {
	var req common.ObjectRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	if req.Remote == "" || req.Fs == "" {
		common.BadRequest(w, fmt.Errorf("invalid parameter"))
		return
	}

	stor, err := getStorageClient(r.Context(), req.Fs)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	obj, err := stor.Stat(req.Remote)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	common.Success(w, map[string]interface{}{
		"item": obj,
	}, "Stat info successfully")
}

func (proxy *StorageProxy) Download(w http.ResponseWriter, r *http.Request) {
	fullPath := strings.TrimPrefix(r.URL.Path, proxy.config.Path+"/")
	fs, remote := proxy.parseDownloadUrl(fullPath)
	if fs == "" || remote == "" {
		common.BadRequest(w, fmt.Errorf("invalid parameter"))
		return
	}

	stor, err := getStorageClient(r.Context(), fs)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	object, err := stor.ReadFile(remote)
	if err != nil {
		common.BadRequest(w, err)
		return
	}
	defer object.Close()

	if _, err := io.Copy(w, object); err != nil {
		common.InternalError(w, err)
		return
	}
}

func (proxy *StorageProxy) parseDownloadUrl(fullPath string) (string, string) {
	if strings.HasPrefix(fullPath, "[") && strings.Contains(fullPath, ":]") {
		endBracketIndex := strings.Index(fullPath, ":]")
		if endBracketIndex != -1 && endBracketIndex > 1 {
			fs := fullPath[1:endBracketIndex]
			remote := fullPath[endBracketIndex+2:]
			return fs, remote
		}
	}
	return "", ""
}

func (s *StorageProxy) ExecuteTask(task *yunshecron.Task) error {
	if task.Command == "" {
		return errors.New("empty command")
	}
	logger.Info("Executing StorageProxy command", "command", task.Command, "payload", task.Payload)

	switch task.Command {
	case yunshecron.CommandStorageMove:
		return s.executeStorageMove(task)
	case yunshecron.CommandStorageCopy:
		return s.executeStorageCopy(task)
	default:
		return errors.New("unknown command")
	}
}

func parseMoveFS(fs string) (string, string, error) {
	idx := strings.Index(fs, ":")
	if idx == -1 {
		return "", "", fmt.Errorf("invalid fs format, expected 'uuid:path', got: %s", fs)
	}
	return fs[:idx], fs[idx+1:], nil
}

// handleDualStorageOperation handles the common pattern for move/copy operations
func (proxy *StorageProxy) dualStorageOperation(
	task *yunshecron.Task,
	singleOp singleStorageOperation,
	crossOp storageOperation,
) error {
	movePara := common.MoveRequest{}
	err := json.Unmarshal([]byte(task.Payload), &movePara)
	if err != nil {
		return fmt.Errorf("failed to unmarshal payload: %w", err)
	}
	dstFs, dstRemote, err := parseMoveFS(movePara.DstFS)
	if err != nil {
		return fmt.Errorf("failed to parse dstFS: %w", err)
	}
	srcFs, srcRemote, err := parseMoveFS(movePara.SrcFS)
	if err != nil {
		return fmt.Errorf("failed to parse srcFS: %w", err)
	}
	if dstFs == "" || dstRemote == "" || srcFs == "" || srcRemote == "" {
		return fmt.Errorf("invalid parameter")
	}

	storSrc, err := getStorageByTask(task, srcFs)
	if err != nil {
		return fmt.Errorf("failed to get storage: %w", err)
	}

	storDst, err := getStorageByTask(task, dstFs)
	if err != nil {
		return fmt.Errorf("failed to get storage: %w", err)
	}

	if srcFs == dstFs {
		if srcRemote == dstRemote {
			return fmt.Errorf("source and destination must be different")
		}
		if err := singleOp(storSrc, srcRemote, dstRemote); err != nil {
			return err
		}
		return nil
	}

	if err := crossOp(storSrc, storDst, srcRemote, dstRemote); err != nil {
		return err
	}

	return nil
}

func (s *StorageProxy) executeStorageMove(task *yunshecron.Task) error {
	return s.dualStorageOperation(
		task,
		func(stor storage.Storage, src, dst string) error {
			return stor.Move(src, dst)
		},
		storage.Move,
	)
}

func (s *StorageProxy) executeStorageCopy(task *yunshecron.Task) error {
	return s.dualStorageOperation(
		task,
		func(stor storage.Storage, src, dst string) error {
			return stor.Copy(src, dst)
		},
		storage.Copy,
	)
}

func (s *StorageProxy) Name() string {
	return "StorageTask"
}

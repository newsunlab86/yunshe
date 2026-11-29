package email

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/newsunlab86/yunshe/common"
)

type EmailProxy struct {
	config *common.ProxyEmailConfig
}

func NewEmailProxy(config *common.ProxyEmailConfig) *EmailProxy {
	return &EmailProxy{config: config}
}

func (proxy *EmailProxy) HandleEmail(r chi.Router) {
	r.Post("/operations/list", proxy.FetchEmailsHandler)
	r.Post("/operations/movefile", proxy.MoveEmailHandler)
	r.Post("/operations/copyfile", proxy.CopyEmailHandler)
	r.Post("/operations/deletefile", proxy.DeleteEmailsHandler)
	r.Post("/operations/mkdir", proxy.CreateFolderHandler)
	r.Post("/operations/purge", proxy.RemoveFolderHandler)
	r.Post("/operations/stat", proxy.StatMailHandler)
	r.Post("/operations/attributes", proxy.MarkEmailsHandler)
	r.Post("/operations/uploadfile", proxy.SendEmailHandler)
	r.Get("/*", proxy.DownloadMailHandler)

	r.Post("/search", proxy.SearchEmailsHandler)
}

func (proxy *EmailProxy) CreateFolderHandler(w http.ResponseWriter, r *http.Request) {
	var req common.ObjectRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Remote == "" {
		common.BadRequest(w, fmt.Errorf("folder name is required"))
		return
	}

	emailClient, err := NewEmailClient(r.Context(), req.Fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	err = emailClient.CreateFolder(req.Remote)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, map[string]string{
		"name": req.Remote,
	}, "Folder created successfully")
}

func (proxy *EmailProxy) RemoveFolderHandler(w http.ResponseWriter, r *http.Request) {
	var req common.ObjectRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Remote == "" {
		common.BadRequest(w, fmt.Errorf("folder name is required"))
		return
	}

	emailClient, err := NewEmailClient(r.Context(), req.Fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	err = emailClient.RemoveFolder(req.Remote)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, map[string]string{
		"name": req.Remote,
	}, "Folder removed successfully")
}

func (proxy *EmailProxy) FetchEmailsHandler(w http.ResponseWriter, r *http.Request) {
	var req FetchEmailsRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	if req.Remote == "" {
		ListFoldersHandler(r.Context(), &req, w)
		return
	}

	// ./folder/uid/ = list folder / list mail / list attachments
	remotes := strings.Split(strings.TrimSuffix(strings.TrimPrefix(req.Remote, "/"), "/"), "/")
	if len(remotes) > 1 {
		uid, _ := strconv.Atoi(remotes[1])
		req.UID = uint32(uid)
		req.Remote = remotes[0]
		proxy.ListAttachmentHandler(r.Context(), &req, w)
		return
	}

	if req.Limit <= 0 {
		req.Limit = 20
	}
	if req.Offset <= 0 {
		req.Offset = 0
	}

	emailClient, err := NewEmailClient(r.Context(), req.Fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	messages, total, err := emailClient.FetchEmails(req)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, map[string]interface{}{
		"total": total,
		"list":  messages,
	}, "Fetch emails successfully")
}

func (proxy *EmailProxy) SearchEmailsHandler(w http.ResponseWriter, r *http.Request) {
	var req SearchEmailsRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Remote == "" {
		req.Remote = "INBOX"
	}
	if req.Limit <= 0 {
		req.Limit = 10
	}

	emailClient, err := NewEmailClient(r.Context(), req.Fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	messages, err := emailClient.SearchEmails(req)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, map[string]interface{}{
		"total": len(messages),
		"list":  messages,
	}, "Search emails successfully")
}

func (proxy *EmailProxy) SendEmailHandler(w http.ResponseWriter, r *http.Request) {
	var req SendEmailRequest
	fs := r.URL.Query().Get("fs")
	remote := r.URL.Query().Get("remote")

	if fs == "" {
		common.BadRequest(w, fmt.Errorf("Invalidate parameter."))
		return
	}

	err := r.ParseMultipartForm(30 << 20) // 30MB cache
	if err != nil {
		common.BadRequest(w, err)
		return
	}
	meta := r.PostForm.Get("meta")
	err = json.Unmarshal([]byte(meta), &req)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	if len(req.To) == 0 {
		common.BadRequest(w, fmt.Errorf("recipient list is empty"))
		return
	}
	if req.Subject == "" {
		common.BadRequest(w, fmt.Errorf("email subject is required"))
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		common.BadRequest(w, err)
		return
	}
	defer file.Close()

	fileBytes, err := io.ReadAll(file)
	if err != nil {
		common.BadRequest(w, err)
		return
	}

	emailClient, err := NewEmailClient(r.Context(), fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	if remote == "" {
		err := emailClient.SendEmail(remote, fileBytes, req)
		if err != nil {
			common.InternalError(w, err)
			return
		}
		common.Success(w, map[string]string{}, "Email sent successfully")
	} else {
		err := emailClient.SaveToDrafts(remote, fileBytes, req)
		if err != nil {
			common.InternalError(w, err)
			return
		}
		common.Success(w, map[string]string{}, "Email saved to drafts successfully")
	}
}

func (proxy *EmailProxy) ListAttachmentHandler(ctx context.Context, req *FetchEmailsRequest, w http.ResponseWriter) {
	emailClient, err := NewEmailClient(ctx, req.Fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	attachments, err := emailClient.ListAttachment(*req)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, map[string]interface{}{
		"total": len(attachments),
		"list":  attachments,
	}, "List attachments successfully")
}

func (proxy *EmailProxy) GetAttachmentHandler(ctx context.Context, parts []string, w http.ResponseWriter) {
	// 0 - fs; 1 - folder; 2 - uid; 3 - attachment
	fs := proxy.parseDownloadFS(parts[0])
	folder := parts[1]
	uidStr := parts[2]
	fileName := parts[3]

	uid, err := strconv.ParseUint(uidStr, 10, 32)
	if err != nil {
		common.BadRequest(w, fmt.Errorf("invalid UID: %v", err))
		return
	}

	emailClient, err := NewEmailClient(ctx, fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	attachment, content, err := emailClient.GetAttachment(uint32(uid), folder, fileName, true)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	w.Header().Set("Content-Type", attachment.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", attachment.FileName))
	w.Header().Set("Content-Length", strconv.FormatInt(attachment.Size, 10))

	w.Write(content)
}

func (proxy *EmailProxy) MarkEmailsHandler(w http.ResponseWriter, r *http.Request) {
	var req common.MarkRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Fs == "" || req.Remote == "" {
		common.BadRequest(w, fmt.Errorf("Invalidate parameter."))
		return
	}

	emailClient, err := NewEmailClient(r.Context(), req.Fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	err = emailClient.MarkEmails(req)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, nil, "Emails marked successfully")
}

func (proxy *EmailProxy) MoveEmailHandler(w http.ResponseWriter, r *http.Request) {
	var req common.MoveFileRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.DstFS == "" || req.DstRemote == "" || req.SrcFS == "" || req.SrcRemote == "" {
		common.BadRequest(w, fmt.Errorf("Invalidate parameter."))
		return
	}

	emailClient, err := NewEmailClient(r.Context(), req.SrcFS)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	err = emailClient.MoveEmail(req)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, nil, "Email moved successfully")
}

func (proxy *EmailProxy) CopyEmailHandler(w http.ResponseWriter, r *http.Request) {
	var req common.MoveFileRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.DstFS == "" || req.DstRemote == "" || req.SrcFS == "" || req.SrcRemote == "" {
		common.BadRequest(w, fmt.Errorf("Invalidate parameter."))
		return
	}

	emailClient, err := NewEmailClient(r.Context(), req.SrcFS)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	err = emailClient.CopyEmail(req)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, nil, "Email moved successfully")
}

func (proxy *EmailProxy) DeleteEmailsHandler(w http.ResponseWriter, r *http.Request) {
	var req common.ObjectRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}

	if req.Remote == "" || req.Fs == "" {
		common.BadRequest(w, fmt.Errorf("Invalidate parameter."))
		return
	}

	remotes := strings.Split(strings.TrimSuffix(strings.TrimPrefix(req.Remote, "/"), "/"), "/")
	if len(remotes) <= 0 {
		common.BadRequest(w, fmt.Errorf("UID list is empty"))
		return
	}
	uid, _ := strconv.ParseUint(remotes[1], 10, 32)

	emailClient, err := NewEmailClient(r.Context(), req.Fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	err = emailClient.DeleteEmails(remotes[0], []uint32{uint32(uid)})
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, nil, "Emails deleted successfully")
}

func ListFoldersHandler(c context.Context, req *FetchEmailsRequest, w http.ResponseWriter) {
	emailClient, err := NewEmailClient(c, req.Fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	folders, err := emailClient.ListFolders()
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, map[string]interface{}{
		"total": len(folders),
		"list":  folders,
	}, "Fetch folders successfully")
}

func (proxy *EmailProxy) parseDownloadFS(fullPath string) string {
	if strings.HasPrefix(fullPath, "[") && strings.Contains(fullPath, ":]") {
		// format: [8d936d4c-a7e7-4ab8-83a5-fc71c3898cd1:]/INBOX/1336632373
		endBracketIndex := strings.Index(fullPath, ":]")
		if endBracketIndex != -1 && endBracketIndex > 1 {
			fs := fullPath[1:endBracketIndex]
			return fs
		}
	}
	return ""
}

func (proxy *EmailProxy) StatMailHandler(w http.ResponseWriter, r *http.Request) {
	// INBOX/1018/README.md
	// INBOX/1018
	var req FetchEmailsRequest
	if err := common.BindJSON(r, &req); err != nil {
		common.BadRequest(w, err)
		return
	}
	if req.Remote == "" || req.Fs == "" {
		common.BadRequest(w, fmt.Errorf("Invalidate parameter."))
		return
	}
	emailClient, err := NewEmailClient(r.Context(), req.Fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	parts := strings.Split(req.Remote, "/")
	if len(parts) < 2 {
		common.BadRequest(w, fmt.Errorf("invalid remote format, expected folder/uid"))
		return
	}

	if len(parts) >= 3 {
		proxy.StatAttachmentHandler(r.Context(), parts, w)
		return
	}

	uidStr := parts[len(parts)-1]
	folder := strings.Join(parts[:len(parts)-1], "/")

	uid, err := strconv.ParseUint(uidStr, 10, 32)
	if err != nil {
		common.BadRequest(w, fmt.Errorf("invalid UID: %v", err))
		return
	}

	req.Remote = folder
	req.UID = uint32(uid)
	req.UIDBody = false
	emailExt, _, err := emailClient.FetchEmails(req)
	if err != nil {
		common.InternalError(w, err)
		return
	}
	if len(emailExt) == 0 {
		common.BadRequest(w, fmt.Errorf("no email found with UID: %d", uid))
		return
	}

	common.Success(w, map[string]interface{}{
		"item": emailExt[0],
	}, "Fetch folders successfully")
}

func (proxy *EmailProxy) StatAttachmentHandler(ctx context.Context, parts []string, w http.ResponseWriter) {
	// parts: 0 - folder; 1 - uid; 3 - attachment
	fs := ""
	folder := parts[0]
	uidStr := parts[1]
	fileName := parts[2]

	uid, err := strconv.ParseUint(uidStr, 10, 32)
	if err != nil {
		common.BadRequest(w, fmt.Errorf("invalid UID: %v", err))
		return
	}

	emailClient, err := NewEmailClient(ctx, fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	attachment, _, err := emailClient.GetAttachment(uint32(uid), folder, fileName, false)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	common.Success(w, &EmailMessage{
		Object: common.Object{
			IsBucket: false,
			IsDir:    false,
			Name:     fileName,
			Path:     folder + "/" + uidStr + "/" + fileName,
			Size:     attachment.Size,
			MimeType: attachment.ContentType,
			ModTime:  time.Now().Format(time.RFC3339),
		},
	}, "Fetch attachment successfully")
}

func (proxy *EmailProxy) DownloadMailHandler(w http.ResponseWriter, r *http.Request) {
	// /email/[8d936d4c-a7e7-4ab8-83a5-fc71c3898cd1:]/INBOX/1336632373/attachments.ext
	fullPath := strings.TrimPrefix(r.URL.Path, proxy.config.Path+"/") // [8d936d4c-a7e7-4ab8-83a5-fc71c3898cd1:]/INBOX/1336632373

	parts := strings.Split(fullPath, "/")
	// 0 - fs; 1 - folder; 2 - uid; 3 - attachment
	if len(parts) < 3 {
		common.BadRequest(w, fmt.Errorf("invalid remote format, expected folder/uid"))
		return
	}

	if len(parts) > 3 {
		proxy.GetAttachmentHandler(r.Context(), parts, w)
		return
	}

	fs := proxy.parseDownloadFS(parts[0])
	uidStr := parts[2]
	folder := parts[1]
	uid, err := strconv.ParseUint(uidStr, 10, 32)

	if err != nil {
		common.BadRequest(w, fmt.Errorf("invalid UID: %v", err))
		return
	}

	emailClient, err := NewEmailClient(r.Context(), fs)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	fetchReq := FetchEmailsRequest{ListRequest: common.ListRequest{Fs: fs, Remote: folder}, UID: uint32(uid), UIDBody: true}
	emailExt, _, err := emailClient.FetchEmails(fetchReq)
	if err != nil {
		common.InternalError(w, err)
		return
	}

	if len(emailExt) == 0 {
		common.BadRequest(w, fmt.Errorf("no email found with UID: %d", uid))
		return
	}

	htmlBody := emailExt[0].Ext.HTMLBody
	if htmlBody == "" {
		common.BadRequest(w, fmt.Errorf("no HTML body found"))
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(htmlBody))
}

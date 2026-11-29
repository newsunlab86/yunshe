package wps

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"
)

// wps
type File struct {
	info     FileInfo
	versions []FileInfo
}

type FileInfo struct {
	id       string
	creator  string
	modifier string

	name       string
	createTime time.Time
	modifyTime time.Time
	version    int32
	size       int64

	content []byte
	digest  string
}

func sha1hex(src []byte) string {
	h := sha1.New()
	h.Write(src)
	digest := h.Sum(nil)
	return hex.EncodeToString(digest)
}

func (file *FileInfo) ToFileInfo() *GetFileReply {
	return &GetFileReply{
		CreateTime: file.createTime.Unix(),
		CreatorId:  file.creator,
		ID:         file.id,
		ModifierId: file.modifier,
		ModifyTime: file.modifyTime.Unix(),
		Name:       file.name,
		Size:       file.size,
		Version:    file.version,
	}
}

type Provider struct {
	gateway string

	mutex   sync.Mutex
	files   map[string]*File
	session *SessionProvider
}

func NewProvider() *Provider {
	p := &Provider{
		gateway: "",
		files:   map[string]*File{},
	}
	return p
}

func (db *Provider) doJob(ctx WebOfficeContext, path string, in map[string]string) (map[string]interface{}, error) {
	client := &http.Client{}
	url := db.gateway + path

	body := []byte{}
	if in != nil {
		var err error
		body, err = json.Marshal(in)
		if err != nil {
			log.Printf("Provider.doJob json.Marshal Error: %v", err)
			return nil, err
		}
	}
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		log.Printf("Provider.doReq NewRequest Error: %v", err)
		return nil, err
	}

	//req.Header.Set("Authorization", "Bearer "+s.accessCode)
	req.Header.Set("Content-Type", "application/json")

	rep, err := client.Do(req)
	if err != nil {
		log.Printf("Provider.doReq client.Do Error: %v", err)
		return nil, err
	}
	respBody, err := io.ReadAll(rep.Body)
	rep.Body.Close()

	if err != nil {
		log.Printf("Provider.doReq io.ReadAll Error: %v", err)
		return nil, err
	}

	var respObj map[string]interface{}
	err = json.Unmarshal(respBody, &respObj)
	if err != nil {
		log.Printf("Provider.doReq json.Unmarshal Error: %v", err)
		return nil, err
	}
	return respObj, nil
}

func (db *Provider) getFileInfo(cxt WebOfficeContext, fileID string) (string, *ListJSONItem, error) {
	session, _ := db.session.GetSession(fileID)
	if session == nil {
		return "", nil, ErrInternalError
	}

	fs := session.fs
	remote := session.remote

	in := map[string]string{"fs": fs, "remote": remote}
	log.Printf("Call doJob: path=[%s] fs=[%s], remote=[%s]", "operations/stat", fs, remote)

	out, err := db.doJob(cxt, "operations/stat", in)
	if err != nil {
		log.Printf("Call doJob error: fs=[%s], remote=[%s], err=[%s]", fs, remote, err)
		return "", nil, err
	}

	item, ok := out["item"].(*ListJSONItem)
	if !ok {
		log.Printf("get file item error: fs=[%s], remote=[%s], err=[%s]", fs, remote, err)
		return "", nil, ErrFileNotExists
	}
	return fs, item, nil
}

func (db *Provider) GetFile(cxt WebOfficeContext, fileID string) (*GetFileReply, error) {
	_, item, err := db.getFileInfo(cxt, fileID)
	if err != nil || item == nil {
		return nil, err
	}

	fileReply := GetFileReply{}
	fileReply.ID = fileID
	fileReply.Name = item.Name
	fileReply.Size = item.Size
	fileReply.CreateTime = item.ModTime.When.Unix()
	fileReply.ModifyTime = item.ModTime.When.Unix()
	fileReply.ModifierId = "owner"
	fileReply.CreatorId = "owner"
	fileReply.Version = 1
	return &fileReply, nil
}

func (db *Provider) GetFileWatermark(_ WebOfficeContext, _ string) (*GetWatermarkReply, error) {
	return &GetWatermarkReply{
		Type:       1,
		Value:      "weboffice-go-sdk",
		FillStyle:  "rgba(192,192,192,0.6)",
		Font:       "bold 20px Serif",
		Rotate:     0.5,
		Horizontal: 50,
		Vertical:   50,
	}, nil
}
func (db *Provider) RenameFile(_ WebOfficeContext, fileID string, args *RenameFileArgs) error {
	db.mutex.Lock()
	defer db.mutex.Unlock()

	file, ok := db.files[fileID]
	if !ok {
		return ErrFileNotExists
	}
	file.info.name = args.Name
	return nil
}

func (db *Provider) GetFileDownload(cxt WebOfficeContext, fileID string) (*GetFileDownloadReply, error) {
	fs, file, err := db.getFileInfo(cxt, fileID)
	if err != nil {
		return nil, err
	}
	downloadurl := fmt.Sprintf("%s/[%s]/%s?token=%s", db.gateway, fs, file.Path, cxt.Token())
	//log.Printf("GetFileDownload: %s", downloadurl)
	return &GetFileDownloadReply{
		URL: downloadurl,
		Headers: map[string]string{
			"Referer": "https://solution.wps.cn",
		},
	}, nil
}

func (db *Provider) GetFilePermission(cxt WebOfficeContext, fileID string) (*GetFilePermissionReply, error) {
	_, _, err := db.getFileInfo(cxt, fileID)
	if err != nil {
		return nil, err
	}

	return &GetFilePermissionReply{
		Comment:  0,
		Copy:     0,
		Download: 1,
		History:  0,
		Print:    1,
		Read:     1,
		Rename:   0,
		SaveAs:   0,
		Update:   0,
		UserId:   "owner",
	}, nil
}

func (db *Provider) UpdateFile(ctx WebOfficeContext, fileID string, args *UpdateFile1PhaseArgs) (*GetFileReply, error) {
	content, err := io.ReadAll(args.Content)
	if err != nil {
		return nil, ErrInternalError.WithMessage(err.Error())
	}
	db.mutex.Lock()
	defer db.mutex.Unlock()

	file, ok := db.files[fileID]
	if !ok {
		return nil, ErrFileNotExists
	}

	file.versions = append(file.versions, file.info)

	file.info.version++
	file.info.size = args.Size
	file.info.modifier = ctx.Token()
	file.info.modifyTime = time.Now()
	file.info.content = content

	return file.info.ToFileInfo(), nil
}

func (db *Provider) GetUsers(_ WebOfficeContext, userIDs []string) ([]*User, error) {
	log.Printf("GetUsers: %+v", userIDs)
	var users []*User
	for _, id := range userIDs {
		if id == "anonymous" {
			users = append(users, &User{
				ID:        id,
				Name:      "anonymous",
				AvatarURL: "",
				Logined:   false,
			})
		} else {
			users = append(users, &User{
				ID:        id,
				Name:      "user_" + id,
				AvatarURL: "",
				Logined:   true,
			})
		}
	}
	return users, nil
}

func (db *Provider) GetFileVersions(_ WebOfficeContext, fileID string, offset, limit int) ([]*GetFileReply, error) {
	file, ok := db.files[fileID]
	if !ok {
		return nil, ErrFileNotExists
	}

	var reply []*GetFileReply
	if offset < len(file.versions) {
		if remain := len(file.versions) - offset; remain < limit {
			limit = remain
		}
		for _, v := range file.versions[offset : offset+limit] {
			reply = append(reply, v.ToFileInfo())
		}
	}
	return reply, nil
}

func (db *Provider) GetFileVersion(_ WebOfficeContext, fileID string, version int32) (*GetFileReply, error) {
	file, ok := db.files[fileID]
	if !ok {
		return nil, ErrFileNotExists
	}

	for _, v := range file.versions {
		if v.version == version {
			return v.ToFileInfo(), nil
		}
	}
	return nil, ErrFileVersionNotExists
}

func (db *Provider) GetFileVersionDownload(_ WebOfficeContext, fileID string, version int32) (*GetFileDownloadReply, error) {
	file, ok := db.files[fileID]
	if !ok {
		return nil, ErrFileNotExists
	}

	for _, v := range file.versions {
		if v.version == version {
			return &GetFileDownloadReply{
				URL:        fmt.Sprintf("%s/download?file_id=%s&version=%d", db.gateway, fileID, version),
				Digest:     v.digest,
				DigestType: "sha1",
				Headers: map[string]string{
					"Referer": "https://solution.wps.cn",
				},
			}, nil
		}
	}
	return nil, ErrFileVersionNotExists
}

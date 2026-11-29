package wps

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"sync"
	"time"

	"github.com/google/uuid"
)

// rclone
type ListJSONItem struct {
	Path          string
	Name          string
	EncryptedPath string `json:",omitempty"`
	Encrypted     string `json:",omitempty"`
	Size          int64
	MimeType      string  `json:",omitempty"`
	ModTime       ModTime `json:",omitempty"`
	IsDir         bool
	Hashes        map[string]string `json:",omitempty"`
	ID            string            `json:",omitempty"`
	OrigID        string            `json:",omitempty"`
	Tier          string            `json:",omitempty"`
	IsBucket      bool              `json:",omitempty"`
	//Metadata      fs.Metadata       `json:",omitempty"`
	Version int32
}

type RemoteFile struct {
	server     map[string]interface{}
	fs         string
	remote     string
	fileInfo   *ListJSONItem
	file       multipart.File        // file object (io.ReadCloser)
	fileHeader *multipart.FileHeader // file metadata
	versions   []ListJSONItem
}

type ModTime struct {
	When   time.Time
	Format string
}

func (mt *ModTime) UnmarshalJSON(data []byte) error {
	timeStr := string(data)
	if len(timeStr) >= 2 && timeStr[0] == '"' && timeStr[len(timeStr)-1] == '"' {
		timeStr = timeStr[1 : len(timeStr)-1]
	}

	supportedFormats := []string{
		time.RFC1123,
		time.RFC1123Z,
		"Mon, 02 Jan 2006 15:04:05 MST",
	}

	var err error
	for _, format := range supportedFormats {
		mt.When, err = time.Parse(format, timeStr)
		if err == nil {
			mt.Format = format // record the format of the parsed time
			return nil
		}
	}

	return fmt.Errorf("parse time string [%s], supported formats: %v", timeStr, supportedFormats)
}

func (mt ModTime) MarshalJSON() ([]byte, error) {
	if mt.Format == "" {
		mt.Format = time.RFC1123
	}
	timeStr := mt.When.Format(mt.Format)
	return json.Marshal(timeStr)
}

func (mt ModTime) String() string {
	return fmt.Sprintf("When: %v, Format: %s", mt.When, mt.Format)
}

type SessionProvider struct {
	gateway string
	proxy   *Proxy
	lock    sync.RWMutex
}

var sessions map[string]*RemoteFile = make(map[string]*RemoteFile)

func NewSessionProvider(p *Proxy) *SessionProvider {
	return &SessionProvider{
		proxy:   p,
		gateway: p._config.Gateway,
	}
}

func (file *ListJSONItem) ToFileInfo() *GetFileReply {
	return &GetFileReply{
		CreateTime: file.ModTime.When.Unix(),
		CreatorId:  "User",
		ID:         file.ID,
		ModifierId: "User",
		ModifyTime: file.ModTime.When.Unix(),
		Name:       file.Name,
		Size:       file.Size,
		Version:    file.Version,
	}
}

func (db *SessionProvider) CreateSession(serverMap map[string]interface{}, fs string, remote string, fileInfo string, file multipart.File, fileHeader *multipart.FileHeader) (string, error) {
	fileID := uuid.New()
	fileIDStr := fileID.String()

	sessions[fileIDStr] = &RemoteFile{
		server:     serverMap,
		fs:         fs,
		remote:     remote,
		fileInfo:   &ListJSONItem{},
		file:       file,
		fileHeader: fileHeader,
	}
	db.proxy.config.Logger.Info("CreateSession: %s", fileIDStr)
	if err := json.Unmarshal([]byte(fileInfo), &sessions[fileIDStr].fileInfo); err != nil {
		db.proxy.config.Logger.Error("CreateSession(): Unmarshal file info failed. %v", err)
		return "", err
	}
	return fileIDStr, nil
}

func (db *SessionProvider) DeleteSession(fileID string) {
	delete(sessions, fileID)
}

func (db *SessionProvider) GetSession(fileID string) (*RemoteFile, bool) {
	r, ok := sessions[fileID]
	return r, ok
}

func (db *SessionProvider) GetFile(cxt WebOfficeContext, fileID string) (*GetFileReply, error) {
	s, ok := db.GetSession(fileID)
	if !ok || s == nil {
		db.proxy.config.Logger.Error("GetFile(): No file info found. %s", fileID)
		return nil, errors.New("No file info found.")
	}
	item := s.fileInfo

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

func (db *SessionProvider) GetFileWatermark(_ WebOfficeContext, _ string) (*GetWatermarkReply, error) {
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
func (db *SessionProvider) RenameFile(_ WebOfficeContext, fileID string, args *RenameFileArgs) error {
	return nil
}

func (db *SessionProvider) GetFileDownload(cxt WebOfficeContext, fileID string) (*GetFileDownloadReply, error) {
	s, ok := db.GetSession(fileID)
	if !ok || s == nil {
		return nil, errors.New("No file info found.")
	}

	downloadurl := db.gateway + db.proxy._config.Path + "/wps/session/" + fileID + "/download"
	return &GetFileDownloadReply{
		URL: downloadurl,
		Headers: map[string]string{
			"Referer": "https://solution.wps.cn",
		},
	}, nil
}

func (db *SessionProvider) GetFilePermission(cxt WebOfficeContext, fileID string) (*GetFilePermissionReply, error) {
	s, ok := db.GetSession(fileID)
	if !ok || s == nil {
		db.proxy.config.Logger.Error("GetFilePermission(): No file info found. %s", fileID)
		return nil, errors.New("No file info found.")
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

func (db *SessionProvider) UpdateFile(ctx WebOfficeContext, fileID string, args *UpdateFile1PhaseArgs) (*GetFileReply, error) {
	_, err := io.ReadAll(args.Content)
	if err != nil {
		return nil, ErrInternalError.WithMessage(err.Error())
	}

	file, ok := db.GetSession(fileID)
	if !ok {
		return nil, ErrFileNotExists
	}

	file.versions = append(file.versions, *file.fileInfo)
	file.fileInfo.Version++
	file.fileInfo.Size = args.Size
	file.fileInfo.ModTime.When = time.Now()

	return file.fileInfo.ToFileInfo(), nil
}

func (db *SessionProvider) GetUsers(_ WebOfficeContext, userIDs []string) ([]*User, error) {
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

func (db *SessionProvider) GetFileVersions(_ WebOfficeContext, fileID string, offset, limit int) ([]*GetFileReply, error) {
	file, ok := db.GetSession(fileID)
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

func (db *SessionProvider) GetFileVersion(_ WebOfficeContext, fileID string, version int32) (*GetFileReply, error) {
	file, ok := db.GetSession(fileID)
	if !ok {
		return nil, ErrFileNotExists
	}

	for _, v := range file.versions {
		if v.Version == version {
			return v.ToFileInfo(), nil
		}
	}
	return nil, ErrFileVersionNotExists
}

func (db *SessionProvider) GetFileVersionDownload(_ WebOfficeContext, fileID string, version int32) (*GetFileDownloadReply, error) {
	file, ok := db.GetSession(fileID)
	if !ok {
		return nil, ErrFileNotExists
	}

	for _, v := range file.versions {
		if v.Version == version {
			return &GetFileDownloadReply{
				URL:        fmt.Sprintf("%s/download?file_id=%s&version=%d", db.gateway, fileID, version),
				Digest:     "Digest",
				DigestType: "sha1",
				Headers: map[string]string{
					"Referer": "https://solution.wps.cn",
				},
			}, nil
		}
	}
	return nil, ErrFileVersionNotExists
}

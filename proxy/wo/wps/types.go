package wps

import (
	"context"
	"io"
	"net/http"
	"net/url"
)

type WebOfficeContext interface {
	context.Context

	AppID() string
	Token() string
	Query() url.Values
	RequestID() string
}

type userContext struct {
	context.Context

	appID     string
	token     string
	query     url.Values
	requestID string
}

func (uc *userContext) AppID() string {
	return uc.appID
}
func (uc *userContext) Token() string {
	return uc.token
}
func (uc *userContext) Query() url.Values {
	return uc.query
}
func (uc *userContext) RequestID() string {
	return uc.requestID
}

func ParseContext(req *http.Request) WebOfficeContext {
	uc := &userContext{
		Context:   req.Context(),
		appID:     req.Header.Get("X-App-ID"),
		token:     req.Header.Get("X-WebOffice-Token"),
		requestID: req.Header.Get("X-Request-ID"),
	}
	if v, err := url.ParseQuery(req.Header.Get("X-User-Query")); err == nil {
		uc.query = v
	} else {
		uc.query = url.Values{}
	}
	return uc
}

type Reply struct {
	Code    Code   `json:"code"`
	Message string `json:"message,omitempty"`
	Data    any    `json:"data"`
}

type Empty struct {
}

type GetFileReply struct {
	CreateTime int64  `json:"create_time"`
	CreatorId  string `json:"creator_id"`
	ID         string `json:"id"`
	ModifierId string `json:"modifier_id"`
	ModifyTime int64  `json:"modify_time"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	Version    int32  `json:"version"`
}

type GetFileDownloadReply struct {
	URL        string            `json:"url"`
	Digest     string            `json:"digest"`
	DigestType string            `json:"digest_type"`
	Headers    map[string]string `json:"headers"`
}

type GetFilePermissionReply struct {
	Comment  int    `json:"comment"`
	Copy     int    `json:"copy"`
	Download int    `json:"download"`
	History  int    `json:"history"`
	Print    int    `json:"print"`
	Read     int    `json:"read"`
	Rename   int    `json:"rename"`
	SaveAs   int    `json:"saveas"`
	Update   int    `json:"update"`
	UserId   string `json:"user_id"`
}

type BaseProvider interface {
	GetFile(ctx WebOfficeContext, fileID string) (*GetFileReply, error)
	GetFileDownload(ctx WebOfficeContext, fileID string) (*GetFileDownloadReply, error)
	GetFilePermission(ctx WebOfficeContext, fileID string) (*GetFilePermissionReply, error)
}

type User struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	AvatarURL string `json:"avatar_url"`
	Logined   bool   `json:"logined"`
}

type UserProvider interface {
	GetUsers(ctx WebOfficeContext, userIDs []string) ([]*User, error)
}

type GetWatermarkReply struct {
	Type       int     `json:"type"`
	Value      string  `json:"value"`
	FillStyle  string  `json:"fill_style"`
	Font       string  `json:"font"`
	Rotate     float64 `json:"rotate"`
	Horizontal int     `json:"horizontal"`
	Vertical   int     `json:"vertical"`
}

type WatermarkProvider interface {
	GetFileWatermark(ctx WebOfficeContext, fileID string) (*GetWatermarkReply, error)
}

type UpdateFile1PhaseArgs struct {
	Name     string
	Size     int64
	SHA1     string
	IsManual bool
	Content  io.Reader
}

type EditProvider interface {
	UpdateFile(ctx WebOfficeContext, fileID string, args *UpdateFile1PhaseArgs) (*GetFileReply, error)
	RenameFile(ctx WebOfficeContext, fileID string, args *RenameFileArgs) error
}

type RenameFileArgs struct {
	Name string `json:"name"`
}

type VersionProvider interface {
	GetFileVersions(ctx WebOfficeContext, fileID string, offset, limit int) ([]*GetFileReply, error)
	GetFileVersion(ctx WebOfficeContext, fileID string, version int32) (*GetFileReply, error)
	GetFileVersionDownload(ctx WebOfficeContext, fileID string, version int32) (*GetFileDownloadReply, error)
}

type Config struct {
	BaseProvider
	UserProvider
	WatermarkProvider
	EditProvider
	VersionProvider

	Prefix string
	Logger Logger
}

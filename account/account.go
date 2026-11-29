package account

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/db"
	"github.com/newsunlab86/yunshe/storage"
)

var (
	yunsheFileToolID   = "7b1932c3-49f4-445c-883b-c802e24b525b"
	accountStorageKey  = uuid.New().String()
	AccountIndexFields = []string{"ID", "UserId", "Email", "Phone", "Password"} //Must be name of struct

	DefaultFieldProperties = FieldProperties{
		Config: UserConfig{
			MainStorage: map[string]interface{}{
				"title":            "Config File",
				"fs":               yunsheFileToolID,
				"remote":           "",
				"recentFileName":   "recent.md",
				"favoriteFileName": "favorite.md",
			},
			FastTrans: map[string]interface{}{
				"title":  "Fast Transfer",
				"fs":     yunsheFileToolID,
				"remote": "fast-trans",
			},
			ShortHand: map[string]interface{}{
				"title":  "Note",
				"fs":     yunsheFileToolID,
				"remote": "short-hand",
			},
			ChatList: map[string]interface{}{
				"title":          "Tasks",
				"fs":             yunsheFileToolID,
				"remote":         "tasks",
				"fileName":       "list.md",
				"maxHistory":     "4",
				"promptTemplate": "",
			},
		},

		Providers: []Provider{},
	}
)

type AccountFields struct {
	ID          string `yaml:"id" json:"id"`
	Avatar      string `yaml:"avatar" json:"avatar"`
	Owner       string `yaml:"owner" json:"owner"`
	UserId      string `yaml:"user_id" json:"user_id"`
	DisplayName string `yaml:"display_name" json:"display_name"`
	Password    string `yaml:"password" json:"password"`

	Email string `yaml:"email" json:"email"`
	Phone string `yaml:"phone" json:"phone"`

	UpdateTime string `yaml:"upadate_time" json:"update_time"`
	CreateTime string `yaml:"create_time" json:"create_time"`

	Properties FieldProperties `yaml:"properties" json:"properties"`
	FS         string          `yaml:"fs" json:"fs"`
	Remote     string          `yaml:"remote" json:"remote"`
}

type Account struct {
	Fields     *AccountFields
	ChannelMap map[string]bool
	Body       string
}

func (t *Tool) GetParameters() map[string]interface{} {
	if t == nil {
		return nil
	}
	return t.Parameters
}

type FieldProperties struct {
	Config    UserConfig `yaml:"config" json:"config"`
	Providers []Provider `yaml:"providers" json:"providers"`
	Tools     []Tool     `yaml:"tools" json:"tools"`
	Webdav    WebdavConf `yaml:"webdav" json:"webdav"`
}

type WebdavConf struct {
	Username  string            `yaml:"username" json:"username"`
	Password  string            `yaml:"password" json:"password"`
	Directory []WebdavDirectory `yaml:"directory" json:"directory"`
}

type WebdavDirectory struct {
	Name        string `yaml:"name" json:"name"`
	Path        string `yaml:"path" json:"path"`               // fs:remote
	Permissions string `yaml:"permissions" json:"permissions"` // CRUD
}

type UserConfig struct {
	MainStorage map[string]interface{} `yaml:"main_config" json:"mainStorage"`
	FastTrans   map[string]interface{} `yaml:"fast_trans" json:"fastTrans"`
	ShortHand   map[string]interface{} `yaml:"shot_hand" json:"shortHand"`
	ChatList    map[string]interface{} `yaml:"chat_list" json:"chatList"`
}

type ChatListConfig struct {
	Title          string `yaml:"title" json:"title"`
	Remote         string `yaml:"remote" json:"remote"`
	FileName       string `yaml:"file_name" json:"file_name"`
	MaxHistory     string `yaml:"max_history" json:"max_history"`
	PromptTemplate string `yaml:"prompt_template" json:"prompt_template"`
}

type Provider struct {
	Name       string                 `yaml:"name" json:"name"`
	Key        string                 `yaml:"key" json:"key"`
	Url        string                 `yaml:"url" json:"url"`
	User       string                 `yaml:"user" json:"user"`
	Password   string                 `yaml:"password" json:"password"`
	ID         string                 `yaml:"id" json:"id"`
	Parameters map[string]interface{} `yaml:"parameters" json:"parameters"`
}

type Tool struct {
	Name       string                 `yaml:"name" json:"name"`
	Type       string                 `yaml:"type" json:"type"`
	Parameters map[string]interface{} `yaml:"parameters" json:"parameters"`
}

var _accoutInstance *_AccountInstance = nil

func Instance() *_AccountInstance {
	return _accoutInstance
}

func GetYunsheFileToolID() string {
	return yunsheFileToolID
}

func NewAccountInstance() *_AccountInstance {
	os.MkdirAll(filepath.Join(common.GetConfig().Datapath, "idx"), 0755)

	userIdx, err := db.NewBBoltIndexer(filepath.Join(common.GetConfig().Datapath, "idx", "account.db"), 0600)
	if err != nil {
		panic(err)
	}

	store, err := storage.GetStorageData(accountStorageKey)
	if err != nil {
		panic(err)
	}

	if _accoutInstance == nil {
		_accoutInstance = &_AccountInstance{
			storage:  store,
			provider: "newsun",
		}
	}

	_accoutInstance.indexer = userIdx
	SetSessionIndexer(userIdx)
	SetVCodeIndexer(userIdx)
	SetUserIndexer(userIdx)
	return _accoutInstance
}

type _AccountInstance struct {
	storage  storage.Storage
	indexer  *db.BBoltIndexer
	provider string
}

func (instance *_AccountInstance) Reindex() error {
	if instance.indexer == nil {
		return errors.New("indexer is nil")
	}

	instance.indexer.Close()
	os.Rename(filepath.Join(common.GetConfig().Datapath, "idx", "account.db"), filepath.Join(common.GetConfig().Datapath, "idx", "account.db.bak"))

	userIdx, err := db.NewBBoltIndexer(filepath.Join(common.GetConfig().Datapath, "idx", "account.db"), 0600)
	if err != nil {
		panic(err)
	}

	_accoutInstance.indexer = userIdx
	SetSessionIndexer(userIdx)
	SetVCodeIndexer(userIdx)
	SetUserIndexer(userIdx)

	remote := common.GetConfig().Account.Storage.Remote
	info, err := instance.storage.Stat(remote)
	if err != nil || info == nil {
		logger.Error("Get remote info failed", "err", err)
		err := instance.storage.MkdirAll(remote)
		if err != nil {
			panic("Create user remote dir failed.")
		}
	}

	markdownList, err := instance.storage.List(remote, 0, 10000)
	if err != nil {
		return err
	}
	for _, entry := range markdownList.List {
		if entry.IsDir || !strings.HasSuffix(entry.Name, ".md") {
			continue
		}
		fields := &AccountFields{}
		valid, _, err := db.ParseMarkdownData(instance.storage, entry.Path, fields)
		if err != nil || !valid {
			logger.Error("Markdown file is invalidate", "path", entry.Path, "err", err)
			continue
		}

		if err := CreateUser(fields); err != nil {
			logger.Error("Create user by uid failed ", "path", entry.Path, "err", err)
			continue
		}
	}

	return nil
}

func (instance *_AccountInstance) Release() {
	if instance.indexer == nil {
		return
	}
	instance.indexer.Close()
	instance.indexer = nil
}

func (instance *_AccountInstance) DebugIndex(table string) {
	var debugFun func(key string, val string)
	debugFun = func(key string, val string) {
		log.Printf("[%s]%s: %s", table, key, val)
	}
	instance.indexer.GetBucketMap(table, debugFun)
}

func (instance *_AccountInstance) NewAccount() *Account {
	a := &Account{
		ChannelMap: make(map[string]bool),
		Fields:     &AccountFields{},
	}
	return a
}

func (instance *_AccountInstance) GetAccount(token string) *Account {
	sess, valid, err := ValidateToken(token)
	if !valid || err != nil {
		logger.Error("GetAccount: validate token failed")
		return nil
	}

	user := instance.GetAccountByUserId(sess.UserID)
	if user == nil {
		logger.Error("Can't find user infor")
		return nil
	}
	return user
}

func (instance *_AccountInstance) GetAccountByUserId(userId string) *Account {
	field, err := GetUserByIndex(userId)
	if err != nil {
		logger.Error("GetAccountByUserId: search user infor failed", "userId", userId, "err", err)
		return nil
	}
	if field == nil {
		logger.Error("no user found", "userId", userId)
		return nil
	}

	acc := instance.CreateAccount(field)
	if acc == nil {
		logger.Error("create account failed")
		return nil
	}
	return acc
}

func (instance *_AccountInstance) GetAccountByWebDAV(username, password string) *Account {
	field, err := GetUserByWebdavUser(username)
	if err != nil {
		logger.Error("GetAccountByWebDAV: search user infor failed", "userId", username, "err", err)
		return nil
	}
	if field == nil {
		logger.Error("no user found", "userId", username)
		return nil
	}
	acc := instance.CreateAccount(field)
	if acc == nil {
		logger.Error("create account failed")
		return nil
	}
	dPassword, err := common.Decrypt(field.ID, field.Properties.Webdav.Password)
	//logger.Info("WebDAV decrypt password.", "password", dPassword)
	if err != nil {
		logger.Error("GetAccountByWebDAV: decrypt password failed: %s", err)
		return nil
	}
	if dPassword != password {
		logger.Error("Webdav username or password is incorrect", "userId", username)
		return nil
	}

	return acc
}

func (instance *_AccountInstance) CreateAccount(fields *AccountFields) *Account {
	a := instance.NewAccount()
	a.Fields = fields
	a.Fields.Password, _ = common.Decrypt(a.Fields.ID, a.Fields.Password)
	a.DecryptProperties(a.Fields.ID, &a.Fields.Properties)
	return a
}

func (instance *_AccountInstance) GetAccountByContact(email, phone string) *Account {
	if email == "" && phone == "" {
		return nil
	}
	var field *AccountFields
	var err error
	if email != "" {
		field, err = GetUserByIndex(email)
	} else {
		field, err = GetUserByIndex(phone)
	}
	if err != nil {
		logger.Error("GetAccountByContact: search user infor failed: %s", err)
		return nil
	}
	if field == nil {
		logger.Error("no user found", "email", email, "phone", phone)
		return nil
	}
	return instance.CreateAccount(field)
}

func (instance *_AccountInstance) CheckPassword(userId, password string) (bool, error) {
	field, err := GetUserByIndex(userId)
	if err != nil {
		logger.Error("CheckPassword: search user infor failed", "userId", userId, "err", err)
		return false, err
	}
	if field == nil {
		return false, fmt.Errorf("no user found")
	}
	dPassword, err := common.Decrypt(field.ID, field.Password)
	if err != nil {
		logger.Error("CheckPassword: decrypt password failed: %s", err)
		return false, err
	}

	if dPassword == password {
		return true, nil
	}
	return false, fmt.Errorf("Unknown error")
}

func (s *Account) GetTool(toolId string) *Tool {
	for i := range s.Fields.Properties.Tools {
		if s.Fields.Properties.Tools[i].Name == toolId {
			return &s.Fields.Properties.Tools[i]
		}
	}
	return nil
}

func (s *Account) GetToolByName(displayName string) *Tool {
	logger.Info("GetToolByName", "displayName", displayName)
	for _, tool := range s.Fields.Properties.Tools {
		dName, ok := tool.Parameters["displayName"].(string)
		if ok && dName == displayName {
			return &tool
		}
	}
	logger.Info("GetToolByName: displayName not found", "displayName", displayName)
	return nil
}

func (s *Account) GetProvide(providerId string) *Provider {
	for i := range s.Fields.Properties.Providers {
		if s.Fields.Properties.Providers[i].ID == providerId {
			return &s.Fields.Properties.Providers[i]
		}
	}
	return nil
}

func (s *Account) filePath(id string) string {
	path := fmt.Sprintf("%s.md", id)
	if common.GetConfig().Account.Storage.Remote != "" {
		path = common.GetConfig().Account.Storage.Remote + "/" + path
	}
	return path
}

func (s *Account) getYunsheFileTool() Tool {
	return Tool{
		Name: yunsheFileToolID,
		Type: "local",
		Parameters: map[string]interface{}{
			"displayName":    "Yunshe",
			"localDirectory": s.GetWorkspace(),
			"apiPrefix":      common.GetConfig().Storage.Path,
		},
	}
}

func (s *Account) GetWorkspace() string {
	return filepath.Join(common.GetConfig().Workspace, s.Fields.ID)
}

func (s *Account) Save() error {
	now := time.Now().UnixMicro()
	s.Fields.UpdateTime = time.UnixMicro(now).Format(time.RFC3339)

	if s.Fields.ID == "" {
		s.Fields.ID = uuid.New().String()
		now := time.Now().UnixMicro()
		s.Fields.CreateTime = time.UnixMicro(now).Format(time.RFC3339)
		path := s.filePath(s.Fields.ID)
		s.Fields.Remote = path
		// s.Fields.FS = Instance().storage.FS
		s.Fields.Properties = DefaultFieldProperties
		s.Fields.Properties.Tools = []Tool{s.getYunsheFileTool()}

		s.Fields.Password, _ = common.Encrypt(s.Fields.ID, s.Fields.Password)
		s.EncryptProperties(s.Fields.ID, &s.Fields.Properties)

		if err := CreateUser(s.Fields); err != nil {
			return fmt.Errorf("Create user index error: %w", err)
		}

		if err := db.CreateMarkdownFile(_accoutInstance.storage, path, s.Fields, s.Body); err != nil {
			return fmt.Errorf("Create profile markdown file error: %w", err)
		}
	} else {
		path := s.filePath(s.Fields.ID)
		s.Fields.Password, _ = common.Encrypt(s.Fields.ID, s.Fields.Password)
		s.EncryptProperties(s.Fields.ID, &s.Fields.Properties)

		if err := db.UpdateMarkdownMeta(_accoutInstance.storage, path, s.Fields, s.Body); err != nil {
			return fmt.Errorf("Update profile markdown file error: %w", err)
		}
		if err := UpdateUserByUID(s.Fields); err != nil {
			return fmt.Errorf("Create user index error: %w", err)
		}
	}
	return nil
}

func (s *Account) EncryptProperties(id string, properties *FieldProperties) {
	for _, server := range properties.Providers {
		server.Password, _ = common.Encrypt(id, server.Password)
	}

	hasYunsheFile := false
	for _, tool := range properties.Tools {
		if tool.Name == yunsheFileToolID {
			hasYunsheFile = true
		}
		pass, ok := tool.Parameters["pass"]
		if ok && pass.(string) != "" {
			tool.Parameters["pass"], _ = common.Encrypt(id, pass.(string))
		}
	}
	if !hasYunsheFile {
		properties.Tools = append(properties.Tools, s.getYunsheFileTool())
	}
	properties.Webdav.Password, _ = common.Encrypt(id, properties.Webdav.Password)
}

func (s *Account) DecryptProperties(id string, properties *FieldProperties) {
	for _, server := range properties.Providers {
		server.Password, _ = common.Decrypt(id, server.Password)
	}

	for _, tool := range properties.Tools {
		pass, ok := tool.Parameters["pass"]
		if ok && pass.(string) != "" {
			tool.Parameters["pass"], _ = common.Decrypt(id, pass.(string))
		}
	}
	properties.Webdav.Password, _ = common.Decrypt(id, properties.Webdav.Password)
}

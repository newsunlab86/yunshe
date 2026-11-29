package common

import (
	"log"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v2"

	uuid "github.com/nu7hatch/gouuid"
)

type Destination struct {
	Prefix        string
	Method        string
	Dest          string
	Path          string
	Authorization string
}

// Config configures an Server
type Config struct {
	Host         string
	Port         int
	Seckey       string
	Datapath     string
	Workspace    string
	Cors         []string
	Streamserver *StreamServerConfig
	Streamclient *ClientConfig
	Webapp       *WebApp
	Ssh          *ProxySSHConfig
	Email        *ProxyEmailConfig
	Weboffice    *ProxyWebOfficeConfig
	Webdav       *WebdavConfig
	WebChat      *WebChatConfig
	Storage      *StorageConfig
	Account      *AccountConfig
	Cron         *CronConfig
}

type StreamServerConfig struct {
	Enabled     bool
	Timeout     int
	IdleTimeout int
	Whitelist   []*Rule
	Blacklist   []*Rule
	SecretKey   string
	Destination []*Destination
}

type ProxySSHConfig struct {
	Enabled bool
	Path    string
}

type ProxyEmailConfig struct {
	Enabled bool
	Path    string
}

type ProxyWebOfficeConfig struct {
	Enabled bool
	Path    string
	Gateway string
}

type WebApp struct {
	Enabled bool
	Path    string
}

type WebChatConfig struct {
	Enabled  bool
	Path     string
	Dingtalk bool
}

type StorageConfig struct {
	Enabled bool
	Path    string
}

type AccountConfig struct {
	Enabled    bool
	Path       string
	Timeout    int64
	Emailvcode string
	Storage    *AccountStorage
}

type AccountStorage struct {
	Name       string
	Type       string
	Parameters map[string]interface{}
	Remote     string
}

type WebdavConfig struct {
	Enabled bool
	Path    string
}

type CronConfig struct {
	Enabled bool
	Path    string
}

var _config *Config

func GetConfig() *Config {
	if _config == nil {
		_config = NewConfig()
	}
	return _config
}

// NewConfig creates a new ProxyConfig
func NewConfig() (config *Config) {
	config = new(Config)
	config.Host = "0.0.0.0"
	config.Port = 8600
	config.Cors = []string{}
	config.Datapath = filepath.Join(GetExecDir(), "data")
	config.Workspace = filepath.Join(GetExecDir(), "workspace")

	config.Streamclient = NewClientConfig()
	config.Streamserver = NewStreamServerConfig()

	config.Webapp = &WebApp{Enabled: true, Path: "/"}

	config.Ssh = &ProxySSHConfig{Enabled: true, Path: "/ssh"}
	config.Email = &ProxyEmailConfig{Enabled: true, Path: "/email"}
	config.Weboffice = &ProxyWebOfficeConfig{Enabled: false, Path: "/wo", Gateway: ""}
	config.WebChat = &WebChatConfig{Enabled: true, Path: "/chat", Dingtalk: true}
	config.Storage = &StorageConfig{Enabled: true, Path: "/storage"}
	config.Webdav = &WebdavConfig{
		Enabled: true,
		Path:    "/dav",
	}
	config.Account = &AccountConfig{
		Enabled: true,
		Path:    "/user",
		Timeout: 24 * 3 * 60,
		Storage: &AccountStorage{
			Name: "AccountLocalStorage",
			Type: "local",
			Parameters: map[string]interface{}{
				"localDirectory": filepath.Join(config.Datapath, "users"),
			},
			Remote: "",
		},
	}
	config.Cron = &CronConfig{
		Enabled: true,
		Path:    "/cron",
	}
	return
}

func NewStreamServerConfig() *StreamServerConfig {
	config := new(StreamServerConfig)
	config.Enabled = false
	config.Timeout = 1000
	config.IdleTimeout = 60000
	config.Whitelist = make([]*Rule, 0)
	config.Blacklist = make([]*Rule, 0)
	config.Destination = make([]*Destination, 0)
	config.SecretKey = ""
	return config
}

// LoadConfiguration loads configuration from a YAML file
func LoadConfiguration(path string) (err error) {
	_config = NewConfig()

	bytes, err := os.ReadFile(path)
	if err == nil {
		log.Printf("Loaded configuration from %s", path)
		err = yaml.Unmarshal(bytes, _config)
		if err != nil {
			return
		}
	}

	// Compile the rules

	for _, rule := range _config.Streamserver.Whitelist {
		if err = rule.Compile(); err != nil {
			return
		}
	}

	for _, rule := range _config.Streamserver.Blacklist {
		if err = rule.Compile(); err != nil {
			return
		}
	}

	// Compile client rules

	for _, rule := range _config.Streamclient.Whitelist {
		if err = rule.Compile(); err != nil {
			return
		}
	}

	for _, rule := range _config.Streamclient.Blacklist {
		if err = rule.Compile(); err != nil {
			return
		}
	}

	err = nil
	return
}

// Client Config configures an Proxy
type ClientConfig struct {
	ID           string
	Enabled      bool
	Targets      []string
	PoolIdleSize int
	PoolMaxSize  int
	Whitelist    []*Rule
	Blacklist    []*Rule
	SecretKey    string
}

// NewConfig creates a new ProxyConfig
func NewClientConfig() (config *ClientConfig) {
	config = new(ClientConfig)

	id, err := uuid.NewV4()
	if err != nil {
		panic(err)
	}
	config.ID = id.String()
	config.Enabled = false

	config.Targets = []string{""}
	config.PoolIdleSize = 2
	config.PoolMaxSize = 10
	config.SecretKey = ""

	config.Whitelist = make([]*Rule, 0)
	config.Blacklist = make([]*Rule, 0)

	return
}

// LoadConfiguration loads configuration from a YAML file
func LoadClientConfiguration(path string) (config *ClientConfig, err error) {
	config = NewClientConfig()

	bytes, err := os.ReadFile(path)
	if err != nil {
		return
	}

	err = yaml.Unmarshal(bytes, config)
	if err != nil {
		return
	}

	// Compile the rules

	for _, rule := range config.Whitelist {
		if err = rule.Compile(); err != nil {
			return
		}
	}

	for _, rule := range config.Blacklist {
		if err = rule.Compile(); err != nil {
			return
		}
	}

	return
}

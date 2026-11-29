package email

import "time"

type SMTPConfig struct {
	Host    string
	Port    int
	UseSSL  bool
	Timeout time.Duration
}

type EmailServerConfig struct {
	Protocol string
	Host     string
	Port     int
	Username string
	Password string
	UseSSL   bool
	Timeout  time.Duration
	SMTP     *SMTPConfig
}

package proxy

import (
	"log"

	"github.com/go-chi/chi/v5"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/proxy/email"
	"github.com/newsunlab86/yunshe/proxy/robot"
	"github.com/newsunlab86/yunshe/proxy/ssh"
	"github.com/newsunlab86/yunshe/proxy/storage"
	"github.com/newsunlab86/yunshe/proxy/wo/wps"
	"github.com/newsunlab86/yunshe/webapp"
)

func ProxyRouter(config *common.Config, r *chi.Mux) *chi.Mux {
	if config.Webapp.Enabled {
		webapp := webapp.NewWebApp(config.Webapp)
		r.Route(config.Webapp.Path, webapp.HandleWebApp)

		log.Printf("WebApp enabled. [%s]", config.Webapp.Path)
	}

	if config.Ssh.Enabled {
		sshProxy := ssh.NewProxy(config.Ssh)
		r.HandleFunc(config.Ssh.Path+"/ws", sshProxy.HandleWebSocket)

		// reuse storage proxy
		storageProxy := storage.NewStorageProxy(&common.StorageConfig{
			Enabled: config.Ssh.Enabled,
			Path:    config.Ssh.Path,
		})
		r.Route(config.Ssh.Path, storageProxy.Handle)

		log.Printf("SSH proxy enabled.")
	}

	if config.Email.Enabled {
		emailProxy := email.NewEmailProxy(config.Email)
		r.Route(config.Email.Path, emailProxy.HandleEmail)
		log.Printf("Email proxy enabled.")
	}

	if config.Weboffice.Enabled {
		wpsProxy := wps.NewProxy(config.Weboffice)
		r.Route(config.Weboffice.Path+"/wps", wpsProxy.HandleWPS)
		log.Printf("WebOffice proxy enabled. [%s]", config.Weboffice.Path+"/wps")
	}

	if config.WebChat.Enabled {
		chatProxy := robot.NewWebChatProxy(config.WebChat)
		r.HandleFunc(config.WebChat.Path, chatProxy.Handler)
		r.Route(config.WebChat.Path+"/operations", chatProxy.SessionHandler)
		log.Printf("WebChat proxy enabled. [%s]", config.WebChat.Path)
	}

	if config.Storage.Enabled {
		storageProxy := storage.NewStorageProxy(config.Storage)
		r.Route(config.Storage.Path, storageProxy.Handle)

		log.Printf("Storage proxy enabled. [%s]", config.Storage.Path)
	}

	return r
}

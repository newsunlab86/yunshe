package tool

import (
	"log"

	"github.com/go-chi/chi/v5"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/tool/cron"
	"github.com/newsunlab86/yunshe/tool/user"
	"github.com/newsunlab86/yunshe/tool/webdav"
)

func ToolRouter(config *common.Config, r *chi.Mux) *chi.Mux {
	if config.Webdav.Enabled {
		if wh, err := webdav.NewWebDAVServer(config.Webdav); err == nil {
			r.Handle(config.Webdav.Path+"/*", wh)
			log.Printf("Webdav server enabled.")
		}
	}

	if config.Account.Enabled {
		accountHandler := user.NewHandler(config.Account)
		r.Route(config.Account.Path, accountHandler.HandleUser)
		log.Printf("Account tool enabled. [%s]", config.Account.Path)
	}

	if config.Cron.Enabled {
		cronHandler := cron.NewHandler()
		r.Route(config.Cron.Path, cronHandler.HandleCron)
		log.Printf("Cron tool enabled. [%s]", config.Cron.Path)
	}

	return r
}

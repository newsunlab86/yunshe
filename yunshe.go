package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/client"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/dasheng/channel"
	"github.com/newsunlab86/yunshe/dasheng/session"
	"github.com/newsunlab86/yunshe/proxy"
	"github.com/newsunlab86/yunshe/server"
	"github.com/newsunlab86/yunshe/tool"
	yunshecron "github.com/newsunlab86/yunshe/tool/cron"
)

const version = "0.0.12"

func main() {
	globalFs := flag.NewFlagSet("yunshe", flag.ContinueOnError)
	configFile := globalFs.String("config", "./yunshe.cfg", "<config file path>")
	globalFs.Parse(os.Args[1:])

	args := globalFs.Args()
	// Load configuration
	err := common.LoadConfiguration(*configFile)
	if err != nil {
		log.Fatalf("Unable to load configuration : %s", err)
	}
	config := common.GetConfig()

	if len(args) > 0 && args[0] == "version" {
		println(version)
		os.Exit(0)
	}

	account.NewAccountInstance()
	defer account.Instance().Release()

	session.Init()
	defer session.Release()

	if len(args) == 0 {
		startServer(config)
		return
	}

	switch args[0] {
	case "create-user":
		createUserAccount(args[1:])
	case "reindex":
		reindex(args[1:])
	case "debug":
		debug(args[1:])
	default:
		printUsage()
		os.Exit(1)
	}

}

func startServer(config *common.Config) {
	yunshecron.NewService()
	defer yunshecron.GetService().Close()

	server := server.NewServer(config)
	server.AddRouter(tool.ToolRouter)
	server.AddRouter(proxy.ProxyRouter)

	var stream *client.Client = nil
	if config.Streamclient.Enabled {
		stream = client.NewClient(config.Streamclient, config)
	}

	// Handle SIGINT
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt)
	go func() {
		for {
			<-c
			log.Println("SIGINT Detected")
			server.Shutdown()
			if stream != nil {
				stream.Shutdown()
			}
			os.Exit(0)
		}
	}()

	server.Start()
	if stream != nil {
		stream.Start()
		log.Printf("Stream client started.")
	}

	startTools()

	select {}
}

func startTools() error {
	users, err := account.GetAllUsers()
	if err != nil {
		return err
	}
	for _, userField := range users {
		for _, tool := range userField.Properties.Tools {
			ctx, _ := context.WithCancel(context.Background())
			ctx = common.CtxWithBotName(ctx, userField.DisplayName)

			if tool.Type != "robot" {
				continue
			}
			app, ok := tool.Parameters["robot_app"].(string)
			if !ok {
				continue
			}
			if common.GetConfig().WebChat.Dingtalk && app == "dingding" {
				clientId, ok := tool.Parameters["robot_client_id"].(string)
				if !ok {
					continue
				}
				secretId, ok := tool.Parameters["robot_secret_id"].(string)
				if clientId != "" && secretId != "" {
					go func() {
						ctx := common.CtxWithAccount(ctx, account.Instance().CreateAccount(userField))
						ctx = common.CtxWithTool(ctx, &tool)
						channel.StartDingRobot(ctx, clientId, secretId)
					}()
				}
			}
		}
	}
	return nil
}

func createUserAccount(args []string) {
	fs := flag.NewFlagSet("create-user", flag.ExitOnError)
	email := fs.String("email", "", "<email>")
	password := fs.String("password", "", "<password>")
	fs.Parse(args)

	IDType := account.CheckIDType(*email)
	if IDType != account.PreIndexEmail {
		log.Printf("User create error, invalid email format: %s", *email)
		return
	}

	newAccount := account.Instance().NewAccount()
	newAccount.Fields.DisplayName = ""
	newAccount.Fields.Avatar = ""
	newAccount.Fields.Owner = "newsun"
	newAccount.Fields.UserId = account.GenerateUsername(*email)
	newAccount.Fields.Password = *password
	newAccount.Fields.Email = *email

	if err := newAccount.Save(); err != nil {
		log.Printf("User create error: %v", err)
		return
	}

	log.Printf("User created: %s", *email)
}

func reindex(args []string) {
	fs := flag.NewFlagSet("reindex", flag.ExitOnError)
	data := fs.String("data", "", "<user|session>")
	fs.Parse(args)

	log.Printf("Reindexing %s data...", *data)

	switch *data {
	case "user":
		account.Instance().Reindex()
	case "message":
		reindexMessages()
	default:
		log.Fatal("Usage: yunshe reindex -config <config file path> -data <user|message>")
	}

}

func debug(args []string) {
	fs := flag.NewFlagSet("debug", flag.ExitOnError)
	data := fs.String("data", "", "<db/table>")
	fs.Parse(args)
	log.Printf("Debugging %s data...", *data)

	dbAndTable := strings.Split(*data, "/")

	switch dbAndTable[0] {
	case "user":
		account.Instance().DebugIndex(dbAndTable[1])
	case "message":
		session.DebugIndex(dbAndTable[1])
	default:
		log.Fatal("Usage: yunshe debug -config <config file path> -data <db/table>")
	}
}

func reindexMessages() error {
	srv := server.NewServer(common.GetConfig())
	srv.AddRouter(tool.ToolRouter)
	srv.AddRouter(proxy.ProxyRouter)
	srv.Start()

	log.Printf("Waiting 5 seconds for server to start...")
	time.Sleep(5 * time.Second)

	log.Printf("Begin reindexing messages...")
	users, err := account.GetAllUsers()
	if err != nil {
		return err
	}
	for _, userField := range users {
		if userField == nil {
			continue
		}
		_account := account.Instance().CreateAccount(userField)
		for _, toolx := range userField.Properties.Tools {
			if toolx.Type != "robot" {
				continue
			}

			if _account == nil {
				continue
			}

			if err := session.Reindex(_account, &toolx); err != nil {
				log.Printf("Reindex message error: %v", err)
			}
		}
	}
	srv.Shutdown()
	return nil
}

func printUsage() {
	log.Println("Usage:")
	log.Println("  yunshe -config <config file path>")
	log.Println("  yunshe create-user -config <config file path> -username <username> -password <password>")
	log.Println("  yunshe reindex -config <config file path> -data <user|message>")
	log.Println("  yunshe debug -config <config file path> -data <db/table>")
}

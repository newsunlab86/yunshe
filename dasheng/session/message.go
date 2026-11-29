package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/db"
	"github.com/newsunlab86/yunshe/storage"

	bolt "go.etcd.io/bbolt"
)

type MessageType string

type MessageFields struct {
	UserID  string `yaml:"user_id" json:"user_id"`
	RobotID string `yaml:"robot_id" json:"robot_id"`

	ID         string `yaml:"id" json:"id"`
	Role       string `yaml:"role" json:"role"`
	CreateTime int64  `yaml:"create_time" json:"create_time"`
	UpdateTime int64  `yaml:"update_time" json:"update_time"`
	Name       string `yaml:"name" json:"name"`

	TaskID   string `yaml:"task_id" json:"task_id"`
	TaskName string `yaml:"task" json:"task"`

	Type MessageType `yaml:"type" json:"type"` // chat/approval_request/approval_response
	Ext  string      `yaml:"ext" json:"ext"`
}

const (
	BucketMessageInfo   = "message_info"
	BucketMessageByTask = "message_by_task"
	BucketMessageByTime = "message_by_time"
	BucketTaskInfo      = "task_info"
)

type TaskFields struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	CreateTime int64  `json:"create_time"`
	UpdateTime int64  `json:"update_time"`
}

var messageIdx *db.BBoltIndexer

func Init() {
	msgIdx, err := db.NewBBoltIndexer(filepath.Join(common.GetConfig().Datapath, "idx", "message.db"), 0600)
	if err != nil {
		panic(err)
	}
	messageIdx = msgIdx
}

func Release() {
	if messageIdx == nil {
		return
	}
	messageIdx.Close()
	messageIdx = nil
}

type ChatMessage struct {
	Fields     *MessageFields
	Body       string
	Storage    storage.Storage
	RemotePath string
}

func removeMessageIndex(userID, robotID, messageID, taskID string, createTime int64) {
	if messageIdx == nil {
		return
	}

	rawDB := messageIdx.GetRawDB()
	var entries []db.Entry

	msgKey := []byte(userID + ":" + robotID + ":" + messageID)
	err := rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketMessageInfo))
		if bkt != nil && bkt.Get(msgKey) != nil {
			entries = append(entries, db.Entry{
				Bkt: []byte(BucketMessageInfo),
				Key: msgKey,
				Val: nil,
			})
		}
		return nil
	})
	if err != nil {
		return
	}

	taskKey := fmt.Sprintf("%s:%s:%s:%019d:%s", userID, robotID, taskID, createTime, messageID)
	err = rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketMessageByTask))
		if bkt != nil && bkt.Get([]byte(taskKey)) != nil {
			entries = append(entries, db.Entry{
				Bkt: []byte(BucketMessageByTask),
				Key: []byte(taskKey),
				Val: nil,
			})
		}
		return nil
	})
	if err != nil {
		return
	}

	timeKey := fmt.Sprintf("%s:%s:%019d:%s", userID, robotID, createTime, messageID)
	err = rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketMessageByTime))
		if bkt != nil && bkt.Get([]byte(timeKey)) != nil {
			entries = append(entries, db.Entry{
				Bkt: []byte(BucketMessageByTime),
				Key: []byte(timeKey),
				Val: nil,
			})
		}
		return nil
	})
	if err != nil {
		return
	}

	taskInfoKey := []byte(userID + ":" + robotID + ":" + taskID)
	err = rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketTaskInfo))
		if bkt != nil && bkt.Get(taskInfoKey) != nil {
			entries = append(entries, db.Entry{
				Bkt: []byte(BucketTaskInfo),
				Key: taskInfoKey,
				Val: nil,
			})
		}
		return nil
	})
	if err != nil {
		return
	}

	if len(entries) > 0 {
		messageIdx.BatchAdd(entries)
	}
}

func DebugIndex(table string) {
	var debugFun func(key string, val string)
	debugFun = func(key string, val string) {
		log.Printf("[%s]%s: %s", table, key, val)
	}
	messageIdx.GetBucketMap(table, debugFun)
}

func Reindex(acc *account.Account, tool *account.Tool) error {
	messageIdx.Close()
	os.Rename(filepath.Join(common.GetConfig().Datapath, "idx", "message.db"), filepath.Join(common.GetConfig().Datapath, "idx", "message.db.bak"))

	msgIdx, err := db.NewBBoltIndexer(filepath.Join(common.GetConfig().Datapath, "idx", "message.db"), 0600)
	if err != nil {
		panic(err)
	}
	messageIdx = msgIdx

	if messageIdx == nil {
		return errors.New("message indexer not initialized")
	}

	storage, remote, err := createNewChatStorage(acc, tool, "")
	if err != nil {
		return fmt.Errorf("create message storage failed: %w", err)
	}

	// all task dirs
	taskList, err := storage.List(remote, 0, 10000)
	if err != nil {
		return fmt.Errorf("list message files failed: %w", err)
	}

	for _, taskEntry := range taskList.List {
		if !taskEntry.IsDir {
			continue
		}
		remoteChatList := remote + "/" + taskEntry.Name + "/" + "chat-list"
		markdownList, err := storage.List(remoteChatList, 0, 10000)
		if err != nil {
			logger.Error("list chat-list failed", "remote", remoteChatList, "err", err)
			continue
		}

		for _, entry := range markdownList.List {
			if entry.IsDir || !strings.HasSuffix(entry.Name, ".md") {
				logger.Warn("Skip message file", "path", entry.Path)
				continue
			}

			fields := &MessageFields{}
			valid, body, err := db.ParseMarkdownData(storage, entry.Path, fields)
			if err != nil || !valid {
				logger.Warn("Parse message file failed", "path", entry.Path, "err", err)
				continue
			}

			if len([]rune(body)) > 60 {
				fields.TaskName = string([]rune(body)[:60]) + "..."
			}

			msg := NewChatMessage(fields, body, storage, remoteChatList)
			if err := msg.buildIndex(); err != nil {
				logger.Warn("Build message index failed", "path", entry.Path, "err", err)
				continue
			}
		}
	}

	return nil
}

func NewChatMessage(fields *MessageFields, body string, s storage.Storage, remotePath string) *ChatMessage {
	return &ChatMessage{
		Fields:     fields,
		Body:       body,
		Storage:    s,
		RemotePath: remotePath,
	}
}

func (t *ChatMessage) GetMessagePath() string {
	// {tool}/message_id.md
	return fmt.Sprintf("%s/%s.md", t.RemotePath, t.Fields.ID)
}

func (t *ChatMessage) Create() error {
	if messageIdx == nil {
		return errors.New("message indexer not initialized")
	}

	mdFilePath := t.GetMessagePath()
	if item, err := t.Storage.Stat(t.RemotePath); err != nil || item == nil {
		if err := t.Storage.MkdirAll(t.RemotePath); err != nil {
			return fmt.Errorf("mkdir chat message dir failed: %w", err)
		}
	}

	err := db.CreateMarkdownFile(t.Storage, mdFilePath, t.Fields, t.Body)
	if err != nil {
		return fmt.Errorf("write markdown file failed: %w", err)
	}

	return t.buildIndex()
}

func (t *ChatMessage) Read() error {
	mdFilePath := t.GetMessagePath()
	ok, body, err := db.ParseMarkdownData(t.Storage, mdFilePath, t.Fields)
	if !ok || err != nil {
		return err
	}
	t.Body = body
	return nil
}

func (t *ChatMessage) buildIndex() error {
	fieldsJSON, err := json.Marshal(t.Fields)
	if err != nil {
		return fmt.Errorf("marshal message fields failed: %w", err)
	}

	// Build index keys
	// 1. MessageID -> MessageFields (BucketMessageInfo)
	// 2. TaskID:MessageID -> MessageID (BucketMessageByTask)
	// 3. UpdateTime:MessageID -> MessageID (BucketMessageByTime)
	// 4. TaskID -> TaskFields (BucketTaskInfo)

	var batchEntries []db.Entry
	// 1. UserID:MessageID -> MessageFields ()
	msgInfoKey := fmt.Sprintf("%s:%s:%s", t.Fields.UserID, t.Fields.RobotID, t.Fields.ID)
	batchEntries = append(batchEntries, db.Entry{
		Bkt: []byte(BucketMessageInfo),
		Key: []byte(msgInfoKey),
		Val: fieldsJSON,
	})

	// 2. UserID:RobotID:TaskID:MessageID -> MessageID
	taskKey := fmt.Sprintf("%s:%s:%s:%019d:%s", t.Fields.UserID, t.Fields.RobotID, t.Fields.TaskID, t.Fields.CreateTime, t.Fields.ID)
	batchEntries = append(batchEntries, db.Entry{
		Bkt: []byte(BucketMessageByTask),
		Key: []byte(taskKey),
		Val: []byte(t.Fields.ID),
	})

	// 3. UserID:RobotID:UpdateTime:MessageID -> MessageID
	timeKey := fmt.Sprintf("%s:%s:%019d:%s", t.Fields.UserID, t.Fields.RobotID, t.Fields.CreateTime, t.Fields.ID)
	batchEntries = append(batchEntries, db.Entry{
		Bkt: []byte(BucketMessageByTime),
		Key: []byte(timeKey),
		Val: []byte(t.Fields.ID),
	})

	// 4. TaskID -> TaskFields
	if err := t.ensureTaskIndex(); err != nil {
		return err
	}

	return messageIdx.BatchAdd(batchEntries)
}

func (t *ChatMessage) ensureTaskIndex() error {
	rawDB := messageIdx.GetRawDB()
	var exists bool

	taskKey := fmt.Sprintf("%s:%s:%s", t.Fields.UserID, t.Fields.RobotID, t.Fields.TaskID)

	err := rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketTaskInfo))
		if bkt == nil {
			return nil
		}
		if bkt.Get([]byte(taskKey)) != nil {
			exists = true
		}
		return nil
	})
	if err != nil {
		return err
	}

	if exists {
		logger.Info("Task already exists", "taskID", t.Fields.TaskID)
		return nil
	}

	task := &TaskFields{
		ID:         t.Fields.TaskID,
		Name:       t.Fields.TaskName,
		CreateTime: t.Fields.CreateTime,
		UpdateTime: t.Fields.UpdateTime,
	}
	taskJSON, err := json.Marshal(task)
	if err != nil {
		return fmt.Errorf("marshal task failed: %w", err)
	}

	return messageIdx.Add([]byte(BucketTaskInfo), []byte(taskKey), taskJSON)
}

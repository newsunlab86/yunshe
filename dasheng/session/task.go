package session

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	bolt "go.etcd.io/bbolt"

	"github.com/newsunlab86/yunshe/account"
	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	"github.com/newsunlab86/yunshe/dasheng/msgops"
	"github.com/newsunlab86/yunshe/db"
	"github.com/newsunlab86/yunshe/storage"
)

var (
	historyStore sync.Map
)

type UserTask[M adk.MessageType] struct {
	acc  *account.Account
	tool *account.Tool

	taskID string

	isNewTask  bool
	mu         sync.Mutex
	storage    storage.Storage
	remotePath string
	approval   chan []interface{}
	lastUsed   time.Time
	createdAt  time.Time
}

const (
	MTChat             MessageType = "chat"
	MTApprovalRequest  MessageType = "approval_request"
	MTApprovalResponse MessageType = "approval_response"
)

func (s *UserTask[M]) Close() error {
	logger.Info("Closing session, ", "userID", s.acc.Fields.ID, "robotID", s.tool.Name, "taskID", s.taskID)
	return nil
}

func (s *UserTask[M]) IsHealthy() bool {
	return true
}

func (s *UserTask[M]) GetLastUsed() time.Time {
	return s.lastUsed
}

func (s *UserTask[M]) SetLastUsed(t time.Time) {
	s.lastUsed = t
}

func (s *UserTask[M]) GetCreatedAt() time.Time {
	return s.createdAt
}

func (s *UserTask[M]) GetApproval() chan []interface{} {
	return s.approval
}

func (s *UserTask[M]) GetAccount() *account.Account {
	return s.acc
}

func (s *UserTask[M]) GetTool() *account.Tool {
	return s.tool
}

func (s *UserTask[M]) GetTaskID() string {
	return s.taskID
}

func (s *UserTask[M]) Append(msg M, msgType MessageType) (string, error) {
	taskName := ""
	if s.isNewTask { // new task
		taskName = msgops.Text(msg)
		if len([]rune(taskName)) > 60 {
			taskName = string([]rune(taskName)[:60]) + "..."
		}
		s.isNewTask = false
	}

	msg = msgops.NormalizeForSession(msg)
	key := s.acc.Fields.ID + ":" + s.tool.Name + ":" + s.taskID
	messages, ok := historyStore.Load(key)
	if ok {
		messages = append(messages.([]M), msg)
	} else {
		messages = []M{msg}
		messages = append(messages.([]M), msg)
	}
	historyStore.Store(key, messages)

	id := uuid.New().String()
	fields := &MessageFields{
		UserID:  s.acc.Fields.ID,
		RobotID: s.tool.Name,

		ID:         id,
		Role:       msgops.Role(msg),
		Name:       id,
		CreateTime: time.Now().UnixMicro(),
		UpdateTime: time.Now().UnixMicro(),

		TaskID:   s.taskID,
		TaskName: taskName,
		Type:     msgType,
		Ext:      "",
	}

	chatMsg := NewChatMessage(fields, msgops.Text(msg), s.storage, s.remotePath)
	return id, chatMsg.Create()
}

func (s *UserTask[M]) GetMessages() []M {
	s.mu.Lock()
	defer s.mu.Unlock()

	key := s.acc.Fields.ID + ":" + s.tool.Name + ":" + s.taskID
	if messages, ok := historyStore.Load(key); ok {
		result := make([]M, len(messages.([]M)))
		copy(result, messages.([]M))
		return result
	}
	return []M{}
}

func (s *UserTask[M]) Load(taskId string) error {
	if s.isNewTask {
		return nil
	}

	var messages []*MessageFields = []*MessageFields{}
	var err error
	messages, _, err = s.ListMessagesByTask(0, 10) // Load latest 10 messages
	if err != nil {
		return err
	}

	var history []M
	length := len(messages)
	for i := length - 1; i >= 0; i-- {
		msg := messages[i]
		chatMsg := NewChatMessage(msg, "", s.storage, s.remotePath)
		err = chatMsg.Read()
		if err != nil {
			logger.Error("Read chat message error", "err", err)
			continue
		}
		if msg.Role == string(schema.User) {
			userMsg := msgops.NewUser[M](chatMsg.Body)
			history = append(history, userMsg)
		} else if msg.Role == string(schema.Assistant) {
			assistantMsg := msgops.NewAssistant[M](chatMsg.Body, []msgops.ToolCall{})
			history = append(history, assistantMsg)
		}
	}
	historyStore.Store(s.acc.Fields.ID+":"+s.tool.Name+":"+taskId, history)
	return nil
}
func (s *UserTask[M]) Approval(flags []interface{}) error {
	s.approval <- flags
	return nil
}

func (s *UserTask[M]) Cancel(messageID string, flags []interface{}) error {
	CancelAgent(s.taskID)
	return nil
}

func (s *UserTask[M]) GetTaskByID() (*TaskFields, error) {
	if messageIdx == nil {
		return nil, errors.New("message indexer not initialized")
	}

	taskKey := fmt.Sprintf("%s:%s:%s", s.acc.Fields.ID, s.tool.Name, s.taskID)
	rawDB := messageIdx.GetRawDB()
	var task TaskFields
	err := rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketTaskInfo))
		if bkt == nil {
			return errors.New("task bucket not found")
		}
		data := bkt.Get([]byte(taskKey))
		if data == nil {
			return errors.New("task not found")
		}
		return json.Unmarshal(data, &task)
	})
	if err != nil {
		return nil, err
	}
	return &task, nil
}

func (s *UserTask[M]) GetMessageByID(messageID string) (*MessageFields, error) {
	if messageIdx == nil {
		return nil, errors.New("message indexer not initialized")
	}

	msgKey := fmt.Sprintf("%s:%s:%s", s.acc.Fields.ID, s.tool.Name, messageID)
	rawDB := messageIdx.GetRawDB()
	var fields MessageFields
	err := rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketMessageInfo))
		if bkt == nil {
			return errors.New("message bucket not found")
		}
		data := bkt.Get([]byte(msgKey))
		if data == nil {
			return errors.New("message not found")
		}
		return json.Unmarshal(data, &fields)
	})
	if err != nil {
		return nil, err
	}
	return &fields, nil
}

func (s *UserTask[M]) ListMessagesByTask(offset, limit int) ([]*MessageFields, int, error) {
	if messageIdx == nil {
		return nil, 0, errors.New("message indexer not initialized")
	}

	if offset <= 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 20
	}

	rawDB := messageIdx.GetRawDB()
	var messages []*MessageFields
	var total int

	err := rawDB.View(func(tx *bolt.Tx) error {
		bktTask := tx.Bucket([]byte(BucketMessageByTask))
		if bktTask == nil {
			return nil
		}

		bktInfo := tx.Bucket([]byte(BucketMessageInfo))
		if bktInfo == nil {
			return errors.New("message info bucket not found")
		}

		prefix := []byte(s.acc.Fields.ID + ":" + s.tool.Name + ":" + s.taskID + ":")
		cursor := bktTask.Cursor()

		for k, _ := cursor.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = cursor.Next() {
			total++
		}

		count := 0

		for k, v := cursor.Last(); k != nil; k, v = cursor.Prev() {
			if !bytes.HasPrefix(k, prefix) {
				continue
			}
			if count >= offset+limit {
				break
			}
			if count >= offset {
				messageID := string(v)
				msgKey := []byte(s.acc.Fields.ID + ":" + s.tool.Name + ":" + messageID)
				data := bktInfo.Get(msgKey)
				if data == nil {
					return fmt.Errorf("message %s not found in info bucket", messageID)
				}
				var fields MessageFields
				if err := json.Unmarshal(data, &fields); err != nil {
					return err
				}
				messages = append(messages, &fields)
			}
			count++
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return messages, total, nil
}

func (s *UserTask[M]) readyDeleteMessageBatch(messageID string) ([]db.Entry, error) {
	msgFields, err := s.GetMessageByID(messageID)
	if err != nil {
		return []db.Entry{}, err
	}

	mFilePath := fmt.Sprintf("%s/%s.md", s.remotePath, messageID)
	if err := s.storage.Delete(mFilePath); err != nil {
		logger.Error("delete chat file failed.", "path", mFilePath, "err", mFilePath, err)
		// return []db.Entry{}, err
	}

	var entries []db.Entry

	msgKey := []byte(s.acc.Fields.ID + ":" + s.tool.Name + ":" + messageID)
	entries = append(entries, db.Entry{
		Bkt: []byte(BucketMessageInfo),
		Key: msgKey,
		Val: nil,
	})

	taskKey := fmt.Sprintf("%s:%s:%s:%019d:%s", s.acc.Fields.ID, s.tool.Name, msgFields.TaskID, msgFields.CreateTime, messageID)
	entries = append(entries, db.Entry{
		Bkt: []byte(BucketMessageByTask),
		Key: []byte(taskKey),
		Val: nil,
	})

	timeKey := fmt.Sprintf("%s:%s:%019d:%s", s.acc.Fields.ID, s.tool.Name, msgFields.CreateTime, messageID)
	entries = append(entries, db.Entry{
		Bkt: []byte(BucketMessageByTime),
		Key: []byte(timeKey),
		Val: nil,
	})

	return entries, nil
}

func (s *UserTask[M]) DeleteMessage(messageID string) error {
	if messageIdx == nil {
		return errors.New("message indexer not initialized")
	}

	entries, err := s.readyDeleteMessageBatch(messageID)
	if err != nil {
		return err
	}
	return messageIdx.BatchAdd(entries)
}

func (s *UserTask[M]) DeleteTask() error {
	if messageIdx == nil {
		return errors.New("message indexer not initialized")
	}

	rawDB := messageIdx.GetRawDB()
	var msgIDs []string

	err := rawDB.View(func(tx *bolt.Tx) error {
		bktTask := tx.Bucket([]byte(BucketMessageByTask))
		if bktTask == nil {
			return nil
		}

		prefix := []byte(s.acc.Fields.ID + ":" + s.tool.Name + ":" + s.taskID + ":")
		cursor := bktTask.Cursor()
		for k, v := cursor.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = cursor.Next() {
			msgIDs = append(msgIDs, string(v))
		}
		return nil
	})
	if err != nil {
		return err
	}

	var entries []db.Entry
	for _, msgID := range msgIDs {
		msgEntries, err := s.readyDeleteMessageBatch(msgID)
		if err != nil {
			return err
		}
		entries = append(entries, msgEntries...)
	}

	taskKey := []byte(s.acc.Fields.ID + ":" + s.tool.Name + ":" + s.taskID)
	entries = append(entries, db.Entry{
		Bkt: []byte(BucketTaskInfo),
		Key: taskKey,
		Val: nil,
	})

	return messageIdx.BatchAdd(entries)
}

func (s *UserTask[M]) SearchMessages(keyword string, page, pageSize int) ([]*MessageFields, int, error) {
	if messageIdx == nil {
		return nil, 0, errors.New("message indexer not initialized")
	}

	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	rawDB := messageIdx.GetRawDB()
	var allMessages []*MessageFields

	err := rawDB.View(func(tx *bolt.Tx) error {
		bktInfo := tx.Bucket([]byte(BucketMessageInfo))
		if bktInfo == nil {
			return nil
		}

		prefix := []byte(s.acc.Fields.ID + ":" + s.tool.Name + ":")
		cursor := bktInfo.Cursor()

		for k, v := cursor.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = cursor.Next() {
			var fields MessageFields
			if err := json.Unmarshal(v, &fields); err != nil {
				return err
			}
			if strings.Contains(strings.ToLower(fields.TaskName), strings.ToLower(keyword)) ||
				strings.Contains(strings.ToLower(fields.Role), strings.ToLower(keyword)) {
				allMessages = append(allMessages, &fields)
			}
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}

	total := len(allMessages)
	offset := (page - 1) * pageSize
	if offset >= total {
		return []*MessageFields{}, total, nil
	}

	end := offset + pageSize
	if end > total {
		end = total
	}

	return allMessages[offset:end], total, nil
}

func (s *UserTask[M]) UpdateTask(name string) error {
	if messageIdx == nil {
		return errors.New("message indexer not initialized")
	}

	taskKey := fmt.Sprintf("%s:%s:%s", s.acc.Fields.ID, s.tool.Name, s.taskID)
	rawDB := messageIdx.GetRawDB()
	var existingTask TaskFields
	err := rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketTaskInfo))
		if bkt == nil {
			return errors.New("task bucket not found")
		}
		data := bkt.Get([]byte(taskKey))
		if data == nil {
			return errors.New("task not found")
		}
		return json.Unmarshal(data, &existingTask)
	})
	if err != nil {
		return err
	}

	if name != "" {
		existingTask.Name = name
	}
	existingTask.UpdateTime = time.Now().UnixMicro()

	taskJSON, err := json.Marshal(existingTask)
	if err != nil {
		return fmt.Errorf("marshal task failed: %w", err)
	}

	return messageIdx.Update([]byte(BucketTaskInfo), []byte(taskKey), taskJSON)
}

func GetSession(acc *account.Account, tool *account.Tool, taskId string) (*UserTask[*schema.Message], error) {
	newTask := taskId == ""
	if newTask {
		taskId = uuid.New().String()
	}
	key := acc.Fields.ID + ":" + tool.Name + ":" + taskId

	storage, remotePath, err := createNewChatStorage(acc, tool, taskId)
	if err != nil {
		logger.Error("Create chat storage error.", "err", err)
		return nil, err
	}

	conn, err := common.ProxyPool().GetConnection(key, func() (common.ProxyConnection, error) {
		newSession := &UserTask[*schema.Message]{
			acc:        acc,
			tool:       tool,
			taskID:     taskId,
			isNewTask:  newTask,
			storage:    storage,
			remotePath: remotePath,
			approval:   make(chan []interface{}, 5),
			lastUsed:   time.Now(),
			createdAt:  time.Now(),
		}
		newSession.Load(taskId)
		return newSession, nil
	})

	if err != nil {
		return nil, err
	}
	sess := conn.(*UserTask[*schema.Message])
	return sess, err
}

// {config.chatList.fs, config.chatList.remote}/{tool.Name}/{taskId}
func createNewChatStorage(acc *account.Account, chatTool *account.Tool, taskId string) (storage.Storage, string, error) {
	config := acc.Fields.Properties.Config.ChatList

	fs := config["fs"].(string)

	// remote = {config.chatList.remote}/{tool.Name}/{taskId}/chat-list
	remote := strings.TrimSuffix(config["remote"].(string), "/") + "/" + chatTool.Name
	if taskId != "" {
		remote += "/" + taskId + "/chat-list"
	}
	storageTool := acc.GetTool(fs)
	if storageTool == nil {
		logger.Error("no storage tool", "tool", fs)
		return nil, "", fmt.Errorf("no storage tool %s", fs)
	}

	store, err := storage.GetStorage(storageTool.Type, storageTool.Parameters, storageTool.Name)
	if err != nil {
		return nil, "", err
	}
	return store, remote, nil
}

func ListTasks(acc *account.Account, tool *account.Tool, offset, limit int, sortBy string, sortDesc bool) ([]*TaskFields, int, error) {
	if messageIdx == nil {
		return nil, 0, errors.New("message indexer not initialized")
	}

	if offset <= 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 20
	}
	if sortBy == "" {
		sortBy = "update_time"
	}

	prefix := []byte(acc.Fields.ID + ":" + tool.Name + ":")

	rawDB := messageIdx.GetRawDB()
	var tasks []*TaskFields
	var total int

	err := rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketTaskInfo))
		if bkt == nil {
			return nil
		}

		var allTasks []*TaskFields
		cursor := bkt.Cursor()
		for k, v := cursor.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, v = cursor.Next() {
			var task TaskFields
			if err := json.Unmarshal(v, &task); err != nil {
				return err
			}
			allTasks = append(allTasks, &task)
		}

		total = len(allTasks)

		switch sortBy {
		case "id":
			sort.Slice(allTasks, func(i, j int) bool {
				if sortDesc {
					return allTasks[i].ID > allTasks[j].ID
				}
				return allTasks[i].ID < allTasks[j].ID
			})
		case "name":
			sort.Slice(allTasks, func(i, j int) bool {
				if sortDesc {
					return allTasks[i].Name > allTasks[j].Name
				}
				return allTasks[i].Name < allTasks[j].Name
			})
		case "create_time", "created", "ctime":
			sort.Slice(allTasks, func(i, j int) bool {
				if sortDesc {
					return allTasks[i].CreateTime > allTasks[j].CreateTime
				}
				return allTasks[i].CreateTime < allTasks[j].CreateTime
			})
		case "update_time", "updated", "utime":
			fallthrough
		default:
			sort.Slice(allTasks, func(i, j int) bool {
				if sortDesc {
					return allTasks[i].UpdateTime > allTasks[j].UpdateTime
				}
				return allTasks[i].UpdateTime < allTasks[j].UpdateTime
			})
		}

		for i := offset; i < offset+limit && i < len(allTasks); i++ {
			tasks = append(tasks, allTasks[i])
		}

		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return tasks, total, nil
}

func ListLatestMessages(acc *account.Account, tool *account.Tool, offset, limit int) ([]*MessageFields, int, error) {
	if messageIdx == nil {
		return nil, 0, errors.New("message indexer not initialized")
	}

	if offset <= 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 20
	}

	rawDB := messageIdx.GetRawDB()
	var messages []*MessageFields
	var total int

	err := rawDB.View(func(tx *bolt.Tx) error {
		bktTime := tx.Bucket([]byte(BucketMessageByTime))
		if bktTime == nil {
			return nil
		}

		bktInfo := tx.Bucket([]byte(BucketMessageInfo))
		if bktInfo == nil {
			return errors.New("message info bucket not found")
		}

		prefix := []byte(acc.Fields.ID + ":" + tool.Name + ":")
		cursor := bktTime.Cursor()

		for k, _ := cursor.Seek(prefix); k != nil && bytes.HasPrefix(k, prefix); k, _ = cursor.Next() {
			total++
		}

		count := 0
		for k, v := cursor.Last(); k != nil; k, v = cursor.Prev() {
			if !bytes.HasPrefix(k, prefix) {
				continue
			}
			if count >= offset+limit {
				break
			}
			if count >= offset {
				messageID := string(v)
				msgKey := []byte(acc.Fields.ID + ":" + tool.Name + ":" + messageID)
				data := bktInfo.Get(msgKey)
				if data == nil {
					return fmt.Errorf("message %s not found in info bucket", messageID)
				}
				var fields MessageFields
				if err := json.Unmarshal(data, &fields); err != nil {
					return err
				}
				messages = append(messages, &fields)
			}
			count++
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return messages, total, nil
}

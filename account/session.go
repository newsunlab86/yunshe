package account

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/newsunlab86/yunshe/db"

	bolt "go.etcd.io/bbolt"
)

const (
	BucketSession = "token_session"
)

var (
	sessionIndexer *db.BBoltIndexer
)

func SetSessionIndexer(idx *db.BBoltIndexer) {
	sessionIndexer = idx
}

type Session struct {
	Token       string   `json:"token"`
	UserID      string   `json:"userId"`
	Device      int64    `json:"device"`
	Permissions []string `json:"permissions"`
	ExpireAt    int64    `json:"expireAt"`
	CreateAt    int64    `json:"createAt"`
}

func CreateSession(userId string, permissions []string, expireMinutes int) (*Session, error) {
	if sessionIndexer == nil {
		return nil, errors.New("session indexer not initialized")
	}
	token := generateToken()
	now := time.Now().UnixMicro()
	expireAt := time.Now().Add(time.Minute * time.Duration(expireMinutes)).UnixMicro()

	sess := &Session{
		Token:       token,
		UserID:      userId,
		Permissions: permissions,
		ExpireAt:    expireAt,
		CreateAt:    now,
	}

	data, err := json.Marshal(sess)
	if err != nil {
		return nil, err
	}

	err = sessionIndexer.Add([]byte(BucketSession), []byte(token), data)
	if err != nil {
		return nil, err
	}
	return sess, nil
}

func ValidateToken(token string) (*Session, bool, error) {
	if sessionIndexer == nil {
		return nil, false, errors.New("session indexer not initialized")
	}
	rawDB := sessionIndexer.GetRawDB()

	var sess Session
	var found bool
	err := rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketSession))
		if bkt == nil {
			return errors.New("session bucket not exist")
		}
		val := bkt.Get([]byte(token))
		if val == nil {
			return nil
		}
		found = true
		return json.Unmarshal(val, &sess)
	})
	if err != nil {
		return nil, false, err
	}
	if !found {
		return nil, false, nil
	}

	nowUnixMicro := time.Now().UnixMicro()
	if sess.ExpireAt < nowUnixMicro {
		_ = DeleteSession(token)
		return nil, false, nil
	}

	return &sess, true, nil
}

func DeleteSession(token string) error {
	if sessionIndexer == nil {
		return errors.New("session indexer not initialized")
	}
	return sessionIndexer.Delete([]byte(BucketSession), []byte(token))
}

func generateToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}

package account

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/newsunlab86/yunshe/db"
	bolt "go.etcd.io/bbolt"
)

const (
	BucketVerifyCode = "verify_code"
)

var (
	vcodeIndexer *db.BBoltIndexer
)

func SetVCodeIndexer(idx *db.BBoltIndexer) {
	vcodeIndexer = idx
}

type VCode struct {
	UserID   string `json:"userId"` // email/phone
	Code     string `json:"code"`
	Type     string `json:"type"` // login/register/reset_pwd
	ExpireAt int64  `json:"expireAt"`
	CreateAt int64  `json:"createAt"`
	Used     bool   `json:"used"`
}

func GenerateVerifyCode() string {
	const charset = "0123456789"
	result := make([]byte, 6)
	max := big.NewInt(int64(len(charset)))

	for i := range result {
		n, _ := rand.Int(rand.Reader, max)
		result[i] = charset[n.Int64()]
	}
	return string(result)
}

func StoreVerifyCode(target, typ string) (*VCode, error) {
	if vcodeIndexer == nil {
		return nil, errors.New("vcode indexer not initialized")
	}

	vcode := &VCode{
		UserID:   target,
		Code:     GenerateVerifyCode(),
		Type:     typ,
		ExpireAt: time.Now().Add(5 * time.Minute).Unix(),
		CreateAt: time.Now().Unix(),
		Used:     false,
	}

	data, err := json.Marshal(vcode)
	if err != nil {
		return nil, fmt.Errorf("marshal vcode failed: %w", err)
	}

	err = vcodeIndexer.Add([]byte(BucketVerifyCode), []byte(target), data)
	if err != nil {
		return nil, fmt.Errorf("bbolt store vcode failed: %w", err)
	}
	return vcode, nil
}

func VerifyCode(userID, inputCode string) (*VCode, error) {
	if vcodeIndexer == nil {
		return nil, errors.New("vcode indexer not initialized")
	}
	rawDB := vcodeIndexer.GetRawDB()

	var vc VCode
	var found bool
	err := rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketVerifyCode))
		if bkt == nil {
			return errors.New("verify_code bucket not exists")
		}
		val := bkt.Get([]byte(userID))
		if val == nil {
			return nil
		}
		found = true
		return json.Unmarshal(val, &vc)
	})
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("verification code not found")
	}

	if vc.Code != inputCode {
		return nil, errors.New("verification code incorrect")
	}

	nowTs := time.Now().Unix()
	if vc.ExpireAt < nowTs {
		_ = DeleteVCode(userID)
		return nil, errors.New("verification code expired")
	}

	if vc.Used {
		return nil, errors.New("verification code already used")
	}

	return &vc, nil
}

func MarkVCodeUsed(userID string) error {
	if vcodeIndexer == nil {
		return errors.New("vcode indexer not initialized")
	}
	rawDB := vcodeIndexer.GetRawDB()

	var vc VCode
	err := rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(BucketVerifyCode))
		val := bkt.Get([]byte(userID))
		return json.Unmarshal(val, &vc)
	})
	if err != nil {
		return err
	}

	vc.Used = true
	data, err := json.Marshal(vc)
	if err != nil {
		return err
	}
	return vcodeIndexer.Update([]byte(BucketVerifyCode), []byte(userID), data)
}

func DeleteVCode(userID string) error {
	if vcodeIndexer == nil {
		return errors.New("vcode indexer not initialized")
	}
	return vcodeIndexer.Delete([]byte(BucketVerifyCode), []byte(userID))
}

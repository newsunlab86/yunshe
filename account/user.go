package account

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"github.com/newsunlab86/yunshe/db"

	bolt "go.etcd.io/bbolt"
)

const (
	BucketUserInfo  = "user_info"
	BucketUserIndex = "user_index"

	PreIndexEmail = "e:"
	PreIndexPhone = "p:"
	PreIndexUser  = "u:"
)

var userIndexer *db.BBoltIndexer

func SetUserIndexer(idx *db.BBoltIndexer) {
	userIndexer = idx
}

func CreateUser(u *AccountFields) error {
	if userIndexer == nil {
		return errors.New("user indexer not initialized")
	}
	rawDB := userIndexer.GetRawDB()

	err := rawDB.View(func(tx *bolt.Tx) error {
		bUser := tx.Bucket([]byte(BucketUserInfo))
		bIdx := tx.Bucket([]byte(BucketUserIndex))

		if bUser != nil && bUser.Get([]byte(u.ID)) != nil {
			return errors.New("uid already exists")
		}

		idxKeys := setSubIndex(u)

		for _, ik := range idxKeys {
			if bIdx != nil && bIdx.Get([]byte(ik)) != nil {
				return errors.New("username/phone/email duplicated")
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	userJSON, err := json.Marshal(u)
	if err != nil {
		return fmt.Errorf("marshal user failed: %w", err)
	}

	var batchEntries []db.Entry

	batchEntries = append(batchEntries, db.Entry{
		Bkt: []byte(BucketUserInfo),
		Key: []byte(u.ID),
		Val: userJSON,
	})

	idxItems := setSubIndex(u)
	for _, item := range idxItems {
		batchEntries = append(batchEntries, db.Entry{
			Bkt: []byte(BucketUserIndex),
			Key: []byte(item),
			Val: []byte(u.ID),
		})
	}

	err = userIndexer.BatchAdd(batchEntries)
	return err
}

func CheckIDType(input string) string {
	str := strings.TrimSpace(input)
	if str == "" {
		return ""
	}

	if regexp.MustCompile(`^1[3-9]\d{9}$`).MatchString(str) {
		return PreIndexPhone
	}

	if regexp.MustCompile(`^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,6}$`).MatchString(str) {
		return PreIndexEmail
	}

	if regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]{3,19}$`).MatchString(str) {
		return PreIndexUser
	}

	return PreIndexUser
}

func GenerateUsername(userId string) string {
	IDType := CheckIDType(userId)
	switch IDType {
	case PreIndexEmail:
		return GenerateUsernameByEmail(userId)
	case PreIndexPhone:
		return GenerateUsernameByPhone(userId)
	default:
		return userId
	}
}

func GenerateUsernameByEmail(email string) string {
	prefix := strings.Split(email, "@")[0]

	cleanPrefix := make([]rune, 0, len(prefix))
	for _, c := range prefix {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' {
			cleanPrefix = append(cleanPrefix, c)
		}
	}

	if len(cleanPrefix) > 20 {
		cleanPrefix = cleanPrefix[:20]
	}

	username := fmt.Sprintf("user_%s_%s", string(cleanPrefix), genRandomSuffix())

	if len(username) < 6 {
		username += genRandomSuffix()[:2]
	}

	return username
}

func genRandomSuffix() string {
	const digits = "0123456789"
	suffix := make([]byte, 4)
	for i := 0; i < 4; i++ {
		num, _ := rand.Int(rand.Reader, big.NewInt(int64(len(digits))))
		suffix[i] = digits[num.Int64()]
	}
	return string(suffix)
}

func GenerateUsernameByPhone(phone string) string {
	var suffix string
	if len(phone) >= 4 {
		suffix = phone[len(phone)-4:]
	} else {
		suffix = phone
	}

	username := fmt.Sprintf("user_phone_%s_%s", suffix, genRandomSuffix())
	return username
}

func setSubIndex(u *AccountFields) []string {
	idxItems := []string{}
	if u.UserId != "" {
		idxItems = append(idxItems, "u:"+u.UserId)
	}
	if u.Phone != "" {
		idxItems = append(idxItems, "p:"+u.Phone)
	}
	if u.Email != "" {
		idxItems = append(idxItems, "e:"+u.Email)
	}
	if u.Properties.Webdav.Username != "" {
		idxItems = append(idxItems, "w:"+u.Properties.Webdav.Username)
	}
	return idxItems
}

func GetUserByIndex(indexValue string) (*AccountFields, error) {
	rawDB := userIndexer.GetRawDB()
	var UID string
	err := rawDB.View(func(tx *bolt.Tx) error {
		bIdx := tx.Bucket([]byte(BucketUserIndex))
		if bIdx == nil {
			return errors.New("index bucket not found")
		}
		idxId := CheckIDType(indexValue) + indexValue
		uidBuf := bIdx.Get([]byte(idxId))
		if uidBuf == nil {
			return errors.New("user not found")
		}
		UID = string(uidBuf)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return GetUserByUID(UID)
}

func GetUserByWebdavUser(webdavUser string) (*AccountFields, error) {
	rawDB := userIndexer.GetRawDB()
	var UID string
	err := rawDB.View(func(tx *bolt.Tx) error {
		bIdx := tx.Bucket([]byte(BucketUserIndex))
		if bIdx == nil {
			return errors.New("index bucket not found")
		}
		idxId := "w:" + webdavUser
		uidBuf := bIdx.Get([]byte(idxId))
		if uidBuf == nil {
			return errors.New("user not found")
		}
		UID = string(uidBuf)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return GetUserByUID(UID)
}

func GetUserByUID(UID string) (*AccountFields, error) {
	rawDB := userIndexer.GetRawDB()
	var u AccountFields
	err := rawDB.View(func(tx *bolt.Tx) error {
		bUser := tx.Bucket([]byte(BucketUserInfo))
		if bUser == nil {
			return errors.New("user info bucket not found")
		}
		data := bUser.Get([]byte(UID))
		if data == nil {
			return errors.New("user lost")
		}
		return json.Unmarshal(data, &u)
	})
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func UpdateUserByUID(newUser *AccountFields) error {
	if userIndexer == nil {
		return errors.New("user indexer not initialized")
	}
	rawDB := userIndexer.GetRawDB()

	var oldUser AccountFields
	err := rawDB.View(func(tx *bolt.Tx) error {
		bUser := tx.Bucket([]byte(BucketUserInfo))
		if bUser == nil {
			return errors.New("user info bucket not found")
		}
		data := bUser.Get([]byte(newUser.ID))
		if data == nil {
			return errors.New("user not exists by uid")
		}
		if err := json.Unmarshal(data, &oldUser); err != nil {
			return fmt.Errorf("unmarshal old user failed: %w", err)
		}

		bIdx := tx.Bucket([]byte(BucketUserIndex))
		if bIdx == nil {
			return errors.New("index bucket not found")
		}

		newIdxKeys := setSubIndex(newUser)
		for _, ik := range newIdxKeys {
			existingUID := bIdx.Get([]byte(ik))
			if existingUID != nil {
				existingUIDStr := string(existingUID)
				if existingUIDStr != newUser.ID {
					return errors.New("username/phone/email already used by another user")
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	type batchItem struct {
		isDel bool
		bkt   []byte
		key   []byte
		val   []byte
	}
	var batchList []batchItem

	newUserJSON, err := json.Marshal(newUser)
	if err != nil {
		return fmt.Errorf("marshal new user failed: %w", err)
	}

	batchList = append(batchList, batchItem{
		isDel: false,
		bkt:   []byte(BucketUserInfo),
		key:   []byte(newUser.ID),
		val:   newUserJSON,
	})

	oldIdxKeys := setSubIndex(&oldUser)
	newIdxKeys := setSubIndex(newUser)

	for _, ik := range oldIdxKeys {
		batchList = append(batchList, batchItem{
			isDel: true,
			bkt:   []byte(BucketUserIndex),
			key:   []byte(ik),
		})
	}
	for _, ik := range newIdxKeys {
		batchList = append(batchList, batchItem{
			isDel: false,
			bkt:   []byte(BucketUserIndex),
			key:   []byte(ik),
			val:   []byte(newUser.ID),
		})
	}

	var batchEntries []db.Entry
	for _, item := range batchList {
		if item.isDel {
			batchEntries = append(batchEntries, db.Entry{
				Bkt: item.bkt,
				Key: item.key,
				Val: nil,
			})
		} else {
			batchEntries = append(batchEntries, db.Entry{
				Bkt: item.bkt,
				Key: item.key,
				Val: item.val,
			})
		}
	}

	return userIndexer.BatchAdd(batchEntries)
}

func DeleteUserByUID(UID string) error {
	if userIndexer == nil {
		return errors.New("user indexer not initialized")
	}
	rawDB := userIndexer.GetRawDB()

	var u AccountFields
	err := rawDB.View(func(tx *bolt.Tx) error {
		bUser := tx.Bucket([]byte(BucketUserInfo))
		if bUser == nil {
			return errors.New("user info bucket not found")
		}
		data := bUser.Get([]byte(UID))
		if data == nil {
			return errors.New("user not exists")
		}
		if err := json.Unmarshal(data, &u); err != nil {
			return fmt.Errorf("unmarshal user failed: %w", err)
		}

		bIdx := tx.Bucket([]byte(BucketUserIndex))
		if bIdx == nil {
			return errors.New("index bucket not found")
		}

		idxKeys := setSubIndex(&u)
		for _, ik := range idxKeys {
			existingUID := bIdx.Get([]byte(ik))
			if existingUID == nil {
				return fmt.Errorf("index %s not found in user_index bucket", ik)
			}
			if string(existingUID) != UID {
				return fmt.Errorf("index %s points to different user %s", ik, string(existingUID))
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	var batchEntries []db.Entry

	batchEntries = append(batchEntries, db.Entry{
		Bkt: []byte(BucketUserInfo),
		Key: []byte(UID),
		Val: nil,
	})

	idxKeys := setSubIndex(&u)
	for _, ik := range idxKeys {
		batchEntries = append(batchEntries, db.Entry{
			Bkt: []byte(BucketUserIndex),
			Key: []byte(ik),
			Val: nil,
		})
	}

	return userIndexer.BatchAdd(batchEntries)
}

func GetAllUsers() ([]*AccountFields, error) {
	if userIndexer == nil {
		return nil, errors.New("user indexer not initialized")
	}

	rawDB := userIndexer.GetRawDB()
	var users []*AccountFields

	err := rawDB.View(func(tx *bolt.Tx) error {
		bUser := tx.Bucket([]byte(BucketUserInfo))
		if bUser == nil {
			return errors.New("user info bucket not found")
		}

		cursor := bUser.Cursor()
		for k, v := cursor.First(); k != nil; k, v = cursor.Next() {
			var u AccountFields
			if err := json.Unmarshal(v, &u); err != nil {
				return fmt.Errorf("unmarshal user %s failed: %w", string(k), err)
			}
			users = append(users, &u)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return users, nil
}

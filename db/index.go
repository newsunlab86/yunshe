package db

import (
	"errors"
	"os"

	"github.com/newsunlab86/yunshe/common"
	"github.com/newsunlab86/yunshe/common/logger"
	bolt "go.etcd.io/bbolt"
)

const (
	opAdd    = "add"
	opDelete = "delete"
	opBatch  = "batch"
)

type Entry struct {
	Bkt, Key, Val []byte
}

type writeOp struct {
	op           string
	bucket       []byte
	key          []byte
	val          []byte
	batchEntries []Entry
	db           *bolt.DB
}

func (op *writeOp) DoWork() error {
	var err error
	switch op.op {
	case opAdd:
		err = op.execAdd(op.bucket, op.key, op.val)
	case opDelete:
		err = op.execDelete(op.bucket, op.key)
	case opBatch:
		err = op.execBatch(op.batchEntries)
	}
	return err
}

func (op *writeOp) OnStatus(status common.WorkStatus, err error) {
	// logger.Info("Indexer status updated", "DBPath", filepath.Base(op.db.Path()), "status", status.String())
}

func (op *writeOp) execAdd(bucket, key, val []byte) error {
	return op.db.Update(func(tx *bolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(bucket)
		if err != nil {
			return err
		}
		return b.Put(key, val)
	})
}

func (op *writeOp) execDelete(bucket, key []byte) error {
	return op.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucket)
		if b == nil {
			return errors.New("bucket not exists")
		}
		return b.Delete(key)
	})
}

func (op *writeOp) execBatch(entries []Entry) error {
	return op.db.Update(func(tx *bolt.Tx) error {
		for _, e := range entries {
			b, err := tx.CreateBucketIfNotExists(e.Bkt)
			if err != nil {
				return err
			}
			if e.Val == nil {
				err = b.Delete(e.Key)
			} else {
				err = b.Put(e.Key, e.Val)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

type BBoltIndexer struct {
	db *bolt.DB
}

func NewBBoltIndexer(dbPath string, mode os.FileMode) (*BBoltIndexer, error) {
	db, err := bolt.Open(dbPath, mode, &bolt.Options{})
	if err != nil {
		return nil, err
	}
	return &BBoltIndexer{db: db}, nil
}

func (bi *BBoltIndexer) Add(bucket, key, val []byte) error {
	op := &writeOp{
		op:     opAdd,
		bucket: bucket,
		key:    key,
		val:    val,
		db:     bi.db,
	}
	return op.DoWork()
}

func (bi *BBoltIndexer) Update(bucket, key, val []byte) error {
	return bi.Add(bucket, key, val)
}

func (bi *BBoltIndexer) Delete(bucket, key []byte) error {
	op := &writeOp{
		op:     opDelete,
		bucket: bucket,
		key:    key,
		db:     bi.db,
	}
	return op.DoWork()
}

func (bi *BBoltIndexer) BatchAdd(entries []Entry) error {
	op := &writeOp{
		op:           opBatch,
		batchEntries: entries,
		db:           bi.db,
	}
	return op.DoWork()
}

func (bi *BBoltIndexer) AddSync(bucket, key, val []byte) error {
	return bi.Add(bucket, key, val)
}

func (bi *BBoltIndexer) UpdateSync(bucket, key, val []byte) error {
	return bi.Update(bucket, key, val)
}

func (bi *BBoltIndexer) DeleteSync(bucket, key []byte) error {
	return bi.Delete(bucket, key)
}

func (bi *BBoltIndexer) BatchAddSync(entries []Entry) error {
	return bi.BatchAdd(entries)
}

func (bi *BBoltIndexer) Close() error {
	return bi.db.Close()
}

func (bi *BBoltIndexer) GetRawDB() *bolt.DB {
	return bi.db
}

func (bi *BBoltIndexer) DumpBucketDebug(bucketName string) error {
	rawDB := bi.GetRawDB()
	return rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(bucketName))
		if bkt == nil {
			logger.Debug("Bucket not exists", "bucketName", bucketName)
			return nil
		}
		cursor := bkt.Cursor()
		var k, v []byte
		for k, v = cursor.First(); k != nil; k, v = cursor.Next() {
			logger.Debug("", "KEY", string(k), "VAL", string(v))
		}
		return nil
	})
}

func (bi *BBoltIndexer) GetBucketMap(bucketName string, idxFn func(key string, val string)) map[string]bool {
	rawDB := bi.GetRawDB()
	idMap := make(map[string]bool)
	rawDB.View(func(tx *bolt.Tx) error {
		bkt := tx.Bucket([]byte(bucketName))
		if bkt == nil {
			logger.Debug("Bucket not exists", "bucketName", bucketName)
			return nil
		}
		cursor := bkt.Cursor()
		for k, v := cursor.First(); k != nil; k, v = cursor.Next() {
			idMap[string(k)] = true
			if idxFn != nil {
				idxFn(string(k), string(v))
			}
		}
		return nil
	})
	return idMap
}

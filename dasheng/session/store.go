package session

import (
	"context"
	"sync"

	"github.com/newsunlab86/yunshe/common/logger"
)

type inMemoryStore struct {
	mu sync.RWMutex
	m  map[string][]byte
}

func NewInMemoryStore() *inMemoryStore {
	return &inMemoryStore{m: make(map[string][]byte)}
}

func (s *inMemoryStore) Get(_ context.Context, checkPointID string) ([]byte, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.m[checkPointID]
	return v, ok, nil
}

func (s *inMemoryStore) Set(_ context.Context, checkPointID string, checkPoint []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[checkPointID] = checkPoint
	return nil
}

var cancelStore sync.Map

func RegisterAgentCancel(key string, cancel context.CancelFunc) {
	cancelStore.Store(key, cancel)
}

func UnregisterAgentCancel(key string) {
	cancelStore.Delete(key)
}

func CancelAgent(key string) {
	if cancel, ok := cancelStore.Load(key); ok {
		logger.Debug("Cancel agent")
		cancel.(context.CancelFunc)()
		cancelStore.Delete(key)
	}
}

package common

import (
	"sync"
	"time"
)

type ProxyConnection interface {
	Close() error
	IsHealthy() bool
	GetLastUsed() time.Time
	SetLastUsed(time.Time)
	GetCreatedAt() time.Time
}

type ConnectionCreator func() (ProxyConnection, error)

type ProxyConnectionPool struct {
	connections map[string]ProxyConnection
	mu          sync.RWMutex
	maxIdle     time.Duration
}

var _ProxyConnectionPool *ProxyConnectionPool = nil

func ProxyPool() *ProxyConnectionPool {
	if _ProxyConnectionPool == nil {
		_ProxyConnectionPool = NewProxyConnectionPool(5 * time.Minute)
	}
	return _ProxyConnectionPool
}

func NewProxyConnectionPool(maxIdle time.Duration) *ProxyConnectionPool {
	if maxIdle <= 0 {
		maxIdle = 5 * time.Minute
	}
	p := &ProxyConnectionPool{
		connections: make(map[string]ProxyConnection),
		maxIdle:     maxIdle,
	}
	go p.startCleanup()
	return p
}

func (p *ProxyConnectionPool) GetConnection(key string, creator ConnectionCreator) (ProxyConnection, error) {
	p.mu.RLock()
	if conn, exists := p.connections[key]; exists {
		if time.Since(conn.GetLastUsed()) < p.maxIdle && conn.IsHealthy() {
			conn.SetLastUsed(time.Now())
			p.mu.RUnlock()
			return conn, nil
		}
		p.mu.RUnlock()
		p.removeConnection(key)
	} else {
		p.mu.RUnlock()
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if conn, exists := p.connections[key]; exists {
		if time.Since(conn.GetLastUsed()) < p.maxIdle && conn.IsHealthy() {
			conn.SetLastUsed(time.Now())
			return conn, nil
		}
		p.removeConnectionLocked(key)
	}

	conn, err := creator()
	if err != nil {
		return nil, err
	}

	p.connections[key] = conn
	return conn, nil
}

func (p *ProxyConnectionPool) Release(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if conn, exists := p.connections[key]; exists {
		conn.SetLastUsed(time.Now())
	}
}

func (p *ProxyConnectionPool) Close(key string) {
	p.removeConnection(key)
}

func (p *ProxyConnectionPool) CloseAll() {
	p.mu.Lock()
	defer p.mu.Unlock()

	for key, conn := range p.connections {
		conn.Close()
		delete(p.connections, key)
	}
}

func (p *ProxyConnectionPool) removeConnection(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.removeConnectionLocked(key)
}

func (p *ProxyConnectionPool) removeConnectionLocked(key string) {
	if conn, exists := p.connections[key]; exists {
		conn.Close()
		delete(p.connections, key)
	}
}

func (p *ProxyConnectionPool) startCleanup() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		p.cleanup()
	}
}

func (p *ProxyConnectionPool) cleanup() {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now()
	for key, conn := range p.connections {
		if now.Sub(conn.GetLastUsed()) > p.maxIdle || !conn.IsHealthy() {
			conn.Close()
			delete(p.connections, key)
		}
	}
}

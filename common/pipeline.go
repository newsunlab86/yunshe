package common

import (
	"context"
	"fmt"
	"log"
	"sync"
)

type Work interface {
	DoWork() error
	OnStatus(status WorkStatus, err error)
}

type WorkStatus int

const (
	WorkPending WorkStatus = iota
	WorkRunning
	WorkCompleted
	WorkFailed
	WorkCancelled
)

func (s WorkStatus) String() string {
	switch s {
	case WorkPending:
		return "pending"
	case WorkRunning:
		return "running"
	case WorkCompleted:
		return "completed"
	case WorkFailed:
		return "failed"
	case WorkCancelled:
		return "cancelled"
	default:
		return "unknown"
	}
}

type Pipeline struct {
	name      string
	works     chan Work
	workerNum int
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	mu        sync.RWMutex
	isOpen    bool
	isClosed  bool
}

func NewPipeline(name string, bufferSize int, workerNum int) *Pipeline {
	ctx, cancel := context.WithCancel(context.Background())

	return &Pipeline{
		name:      name,
		works:     make(chan Work, bufferSize),
		workerNum: workerNum,
		ctx:       ctx,
		cancel:    cancel,
		isOpen:    false,
		isClosed:  false,
	}
}

func (p *Pipeline) Open() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.isOpen {
		return fmt.Errorf("pipeline is already open")
	}

	if p.isClosed {
		return fmt.Errorf("pipeline is closed")
	}

	p.isOpen = true

	for i := 0; i < p.workerNum; i++ {
		p.wg.Add(1)
		go p.worker(i)
	}

	return nil
}

func (p *Pipeline) worker(i int) {
	defer p.wg.Done()
	log.Printf("Pipeline worker started, name: %s, worker: %d", p.name, i+1)
	for {
		select {
		case <-p.ctx.Done():
			for item := range p.works {
				item.OnStatus(WorkCancelled, fmt.Errorf("pipeline cancelled"))
			}
			log.Printf("Pipeline worker stopped, name: %s, worker: %d", p.name, i+1)
			return
		case item, ok := <-p.works:
			if !ok {
				log.Printf("Pipeline worker cancelled, name: %s, worker: %d", p.name, i+1)
				return
			}

			item.OnStatus(WorkRunning, nil)

			err := item.DoWork()

			if err != nil {
				item.OnStatus(WorkFailed, err)
			} else {
				item.OnStatus(WorkCompleted, nil)
			}
		}
	}
}

func (p *Pipeline) Cancel() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.isOpen {
		return
	}

	p.cancel()
	p.wg.Wait()
	p.isOpen = false

	p.ctx, p.cancel = context.WithCancel(context.Background())
}

func (p *Pipeline) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.isOpen {
		return fmt.Errorf("pipeline is not open")
	}

	if p.isClosed {
		return fmt.Errorf("pipeline is already closed")
	}

	p.isClosed = true
	close(p.works)
	p.wg.Wait()
	p.isOpen = false

	return nil
}

func (p *Pipeline) AddWork(work Work, syncMode bool) error {
	p.mu.RLock()
	if !p.isOpen {
		p.mu.RUnlock()
		err := fmt.Errorf("pipeline is not open")
		work.OnStatus(WorkFailed, err)
		return err
	}
	p.mu.RUnlock()

	if syncMode {
		select {
		case p.works <- work:
			work.OnStatus(WorkPending, nil)
			return nil
		case <-p.ctx.Done():
			err := fmt.Errorf("pipeline cancelled")
			work.OnStatus(WorkFailed, err)
			return err
		}
	}

	select {
	case p.works <- work:
		work.OnStatus(WorkPending, nil)
		return nil
	default:
		err := fmt.Errorf("pipeline channel is full, work cannot be added in async mode")
		work.OnStatus(WorkFailed, err)
		return err
	}
}

func (p *Pipeline) IsOpen() bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.isOpen
}

func (p *Pipeline) GetWorkerCount() int {
	return p.workerNum
}

func (p *Pipeline) GetPendingWorkCount() int {
	return len(p.works)
}

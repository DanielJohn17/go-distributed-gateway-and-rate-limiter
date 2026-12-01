// Package pool
package pool

import (
	"sync"

	"github.com/DanielJohn17/go-distributed-gateway-and-rate-limiter/internal/config"
)

// DefaultBufferPool  is a globally accessible 32KB buffer pool.
var DefaultBufferPool = NewBufferPool(config.DefaultBufferSize)

type BufferPool struct {
	size int
	pool sync.Pool
}

func NewBufferPool(size int) *BufferPool {
	if size <= 0 {
		size = config.DefaultBufferSize
	}

	return &BufferPool{
		size: size,
		pool: sync.Pool{
			New: func() any {
				buf := make([]byte, size)
				return &buf
			},
		},
	}
}

func (p *BufferPool) Get() *[]byte {
	return p.pool.Get().(*[]byte)
}

func (p *BufferPool) Put(buf *[]byte) {
	if buf == nil || cap(*buf) < p.size {
		return
	}

	// Reset slice to full capacity
	*buf = (*buf)[:p.size]
	p.pool.Put(buf)
}

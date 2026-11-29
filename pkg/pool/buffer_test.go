// Package pool
package pool

import (
	"bytes"
	"io"
	"testing"

	"github.com/DanielJohn17/go-distributed-gateway-and-rate-limiter/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBufferPool(t *testing.T) {
	t.Run("Test if Get returns 32KB by default", func(t *testing.T) {
		pool := NewBufferPool(-1)

		buf := pool.Get()

		require.NotNil(t, buf, "Get() should never return a nil buffer")

		assert.Equal(t, config.DefaultBufferSize, len(*buf), "expected default buffer length of 32KB")
	})

	t.Run("Test if capacity and length of buffer are the same", func(t *testing.T) {
		pool := NewBufferPool(64 * 1024)

		buf := pool.Get()

		require.NotNil(t, buf, "Get() should never return a nil buffer")

		assert.Equal(t, cap(*buf), len(*buf), "buffer length should match capacity")
	})

	t.Run("Test if Put resets shrunk slice back to default size", func(t *testing.T) {
		pool := NewBufferPool(config.DefaultBufferSize)

		buf := pool.Get()
		require.NotNil(t, buf, "Get() should never return a nil buffer")

		*buf = (*buf)[:10]
		require.Equal(t, 10, len(*buf), "buffer length should be shrunk to 10 before Put")

		pool.Put(buf)
		assert.Equal(t, config.DefaultBufferSize, len(*buf), "Put() should reset shrunk buffer length to default size")

		reused := pool.Get()
		require.NotNil(t, reused, "Get() after Put() should not return nil")
		assert.Equal(t, config.DefaultBufferSize, len(*reused), "reused buffer should have default size length")
	})

	t.Run("Test if streaming >32KB payload keeps buffer at fixed 32KB capacity", func(t *testing.T) {
		pool := NewBufferPool(config.DefaultBufferSize)

		buf := pool.Get()
		require.NotNil(t, buf, "Get() should never return a nil buffer")

		payload := bytes.Repeat([]byte("a"), 100*1024)
		var dst bytes.Buffer

		n, err := io.CopyBuffer(&dst, bytes.NewReader(payload), *buf)
		require.NoError(t, err, "io.CopyBuffer should stream >32KB payload without error")
		assert.Equal(t, int64(len(payload)), n, "io.CopyBuffer should copy entire >32KB payload")
		assert.Equal(t, payload, dst.Bytes(), "streamed output should match original payload")
		assert.Equal(t, config.DefaultBufferSize, cap(*buf), "buffer capacity should stay fixed at 32KB")
		assert.Equal(t, config.DefaultBufferSize, len(*buf), "buffer length should stay fixed at 32KB")

		pool.Put(buf)
	})

	t.Run("Test if Put ignores nil and undersized buffers", func(t *testing.T) {
		pool := NewBufferPool(config.DefaultBufferSize)

		require.NotPanics(t, func() {
			pool.Put(nil)
		}, "Put(nil) should not panic")

		small := make([]byte, 16)
		require.NotPanics(t, func() {
			pool.Put(&small)
		}, "Put() with undersized buffer should not panic")

		buf := pool.Get()
		require.NotNil(t, buf, "Get() should never return a nil buffer")
		assert.Equal(t, config.DefaultBufferSize, len(*buf), "pool should not return an undersized buffer")
		assert.GreaterOrEqual(t, cap(*buf), config.DefaultBufferSize, "returned buffer capacity should be at least default size")
	})
}

func BenchmarkBufferPool(b *testing.B) {
	pool := NewBufferPool(config.DefaultBufferSize)
	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			buf := pool.Get()
			(*buf)[0] = 1
			pool.Put(buf)
		}
	})
}

var benchSink []byte

func BenchmarkUnpooledBuffer(b *testing.B) {
	b.ReportAllocs()

	for b.Loop() {
		buf := make([]byte, config.DefaultBufferSize)
		buf[0] = 1
		benchSink = buf
	}
}

func BenchmarkStreamWithPool(b *testing.B) {
	pool := NewBufferPool(config.DefaultBufferSize)
	payload := bytes.Repeat([]byte("a"), 100*1024)
	var reader bytes.Reader

	b.ReportAllocs()

	for b.Loop() {
		reader.Reset(payload)
		buf := pool.Get()
		if _, err := io.CopyBuffer(io.Discard, &reader, *buf); err != nil {
			b.Fatal(err)
		}
		pool.Put(buf)
	}
}

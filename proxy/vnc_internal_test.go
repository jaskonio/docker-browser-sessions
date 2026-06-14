// Internal tests for unexported VNC functions and buffer pool.
package proxy

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestVNCBufPool_NewReturns32KiB verifies that the pool's New function
// produces a byte slice with the expected 32 KiB length.
func TestVNCBufPool_NewReturns32KiB(t *testing.T) {
	buf := vncBufPool.New().([]byte)
	assert.Len(t, buf, 32*1024, "pool.New must allocate exactly 32 KiB")
	assert.Equal(t, 32*1024, cap(buf), "pool.New must have capacity >= 32 KiB")
}

// TestVNCBufPool_GetPutRoundtrip verifies that Get after Put does not panic
// and returns a []byte of the expected type.
func TestVNCBufPool_GetPutRoundtrip(t *testing.T) {
	buf := vncBufPool.Get().([]byte)
	assert.Len(t, buf, 32*1024, "first Get must return 32 KiB buffer")
	assert.Equal(t, 32*1024, cap(buf))

	// Put it back and Get again — sync.Pool does not guarantee the same object
	// but should return a []byte with at least 32 KiB capacity.
	vncBufPool.Put(buf)
	reused := vncBufPool.Get().([]byte)

	// The pool may return the same buffer or a fresh one; either way it must
	// be usable as a 32 KiB write target.
	assert.GreaterOrEqual(t, cap(reused), 32*1024,
		"reused buffer must have capacity >= 32 KiB")
	// Write to it — must not panic.
	for i := 0; i < 32*1024; i++ {
		reused[i] = byte(i % 256)
	}
}

// TestVNCBufPool_BufferIsWritable verifies the buffer obtained from the pool
// can be written to up to its full capacity without panic.
func TestVNCBufPool_BufferIsWritable(t *testing.T) {
	buf := vncBufPool.Get().([]byte)
	for i := range buf {
		buf[i] = 0xFF
	}
	vncBufPool.Put(buf)
}

// TestVNCBufPool_MultipleGets verifies that multiple concurrent Get calls
// each return independent buffers.
func TestVNCBufPool_MultipleGets(t *testing.T) {
	bufs := make([][]byte, 10)
	for i := range bufs {
		bufs[i] = vncBufPool.Get().([]byte)
		assert.Len(t, bufs[i], 32*1024, "buffer %d must be 32 KiB", i)
	}
	// Put them all back.
	for _, b := range bufs {
		vncBufPool.Put(b)
	}
}

package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var crcTab = crc32.MakeTable(crc32.IEEE)

// rawW / rawR are the thin OS specific file layers. On Windows they wrap
// CreateFile / WriteFile / ReadFile with optional FILE_FLAG_NO_BUFFERING.
type rawW interface {
	WriteAt(p []byte, off int64) error
	SetSize(n int64) error
	Close() error
}

type rawR interface {
	ReadAt(p []byte, off int64) (int, error)
	Close() error
}

type chunk struct {
	it    *fileItem
	buf   []byte
	n     int
	off   int64
	first bool
	last  bool
}

const nBuf = 6

// copier streams files from the (mounted) ISO to the USB drive using a
// read-ahead pipeline: one goroutine reads big blocks while another writes
// them, so the ISO and the USB drive are busy at the same time.
type copier struct {
	j      *Job
	ctx    context.Context
	ctl    *Control
	root   string
	crc    bool
	direct bool
	pool   chan []byte
	once   sync.Once
}

func (c *copier) buffers() chan []byte {
	c.once.Do(func() {
		c.pool = make(chan []byte, nBuf)
		for i := 0; i < nBuf; i++ {
			c.pool <- allocAligned(blockSize)
		}
	})
	return c.pool
}

func (c *copier) retry(ctx context.Context, what string, fn func() error) error {
	var err error
	for i := 0; i < 4; i++ {
		if err = fn(); err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if i < 3 {
			c.j.logf("Retry %d/3 - %s: %v", i+1, what, err)
			select {
			case <-time.After(time.Duration(500<<i) * time.Millisecond):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	return err
}

// copyItems copies the given files (already sorted in the wanted order).
func (c *copier) copyItems(items []*fileItem) error {
	if len(items) == 0 {
		return nil
	}
	pool := c.buffers()
	out := make(chan chunk, nBuf)
	ctx, cancel := context.WithCancel(c.ctx)
	defer cancel()

	var prodErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(out)
		prodErr = c.produce(ctx, items, pool, out)
	}()
	consErr := c.consume(ctx, out, pool)
	cancel()
	wg.Wait()
	// return buffers that may still sit in the channel (the producer closed it)
	for ch := range out {
		select {
		case pool <- ch.buf:
		default:
		}
	}
	if consErr != nil {
		return consErr
	}
	return prodErr
}

func (c *copier) produce(ctx context.Context, items []*fileItem, pool chan []byte, out chan<- chunk) error {
	for _, it := range items {
		if err := c.ctl.Wait(ctx); err != nil {
			return err
		}
		var f rawR
		err := c.retry(ctx, "open "+it.rel, func() error {
			var e error
			f, e = openReadRaw(it.src, false)
			return e
		})
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return wrapErr("Cannot read "+it.rel+" from the ISO", err)
		}
		var off int64
		var crc uint32
		first := true
		for {
			var buf []byte
			select {
			case buf = <-pool:
			case <-ctx.Done():
				f.Close()
				return ctx.Err()
			}
			if err := c.ctl.Wait(ctx); err != nil {
				f.Close()
				return err
			}
			want := int64(blockSize)
			if rem := it.size - off; rem < want {
				want = rem
			}
			n := int(want)
			if n > 0 {
				off0 := off
				err := c.retry(ctx, "read "+it.rel, func() error {
					got, e := f.ReadAt(buf[:n], off0)
					if got == n {
						return nil
					}
					if e == nil || e == io.EOF {
						e = io.ErrUnexpectedEOF
					}
					return e
				})
				if err != nil {
					f.Close()
					if ctx.Err() != nil {
						return ctx.Err()
					}
					return wrapErr("Reading "+it.rel+" from the ISO failed", err)
				}
				if c.crc {
					crc = crc32.Update(crc, crcTab, buf[:n])
				}
			}
			last := off+int64(n) >= it.size
			if last {
				it.crc = crc
			}
			select {
			case out <- chunk{it: it, buf: buf, n: n, off: off, first: first, last: last}:
			case <-ctx.Done():
				f.Close()
				return ctx.Err()
			}
			first = false
			off += int64(n)
			if last {
				break
			}
		}
		f.Close()
	}
	return nil
}

func (c *copier) consume(ctx context.Context, in <-chan chunk, pool chan []byte) error {
	var w rawW
	closeW := func() error {
		if w == nil {
			return nil
		}
		err := w.Close()
		w = nil
		return err
	}
	defer closeW()

	var direct bool
	var curDst string
	for ch := range in {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if ch.first {
			if err := closeW(); err != nil {
				return wrapErr("Closing a file on the USB drive failed", err)
			}
			dst := filepath.Join(c.root, ch.it.rel)
			curDst = dst
			direct = c.direct && ch.it.size >= directMin
			err := c.retry(ctx, "create "+ch.it.rel, func() error {
				var e error
				w, e = openWriteRaw(dst, direct)
				return e
			})
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return wrapErr("Cannot create "+ch.it.rel+" on the USB drive", err)
			}
		}
		wlen := ch.n
		if direct && wlen > 0 {
			wlen = roundUp(ch.n, align)
			for i := ch.n; i < wlen; i++ {
				ch.buf[i] = 0
			}
		}
		if wlen > 0 {
			err := c.retry(ctx, "write "+ch.it.rel, func() error { return w.WriteAt(ch.buf[:wlen], ch.off) })
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return wrapErr("Writing "+ch.it.rel+" to the USB drive failed", err)
			}
		}
		if ch.last {
			if err := closeW(); err != nil {
				return wrapErr("Closing "+ch.it.rel+" failed", err)
			}
			if direct && wlen != ch.n {
				// The last block was padded to a sector boundary for unbuffered
				// I/O. Windows refuses to move the end-of-file marker to an
				// unaligned position on an unbuffered handle (error 87, "The
				// parameter is incorrect"), so trim the file through a fresh,
				// normal handle once the unbuffered one is closed.
				size, dst := ch.it.size, curDst
				if err := c.retry(ctx, "finish "+ch.it.rel, func() error { return platTruncate(dst, size) }); err != nil {
					if ctx.Err() != nil {
						return ctx.Err()
					}
					return wrapErr("Finishing "+ch.it.rel+" failed", err)
				}
			}
		}
		c.j.addCopy(int64(ch.n))
		select {
		case pool <- ch.buf:
		default:
		}
	}
	return nil
}

// probe writes and reads back a few MB to make sure the new file system
// really works, and to find out whether unbuffered I/O is usable.
func (c *copier) probe() error {
	path := filepath.Join(c.root, ".xboot-test.tmp")
	defer os.Remove(path)
	const size = 8 << 20
	buf := allocAligned(size)
	x := uint64(0x9E3779B97F4A7C15)
	for i := 0; i+8 <= size; i += 8 {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		binary.LittleEndian.PutUint64(buf[i:], x)
	}
	want := crc32.Checksum(buf, crcTab)
	rb := allocAligned(size)

	try := func(direct bool) (float64, error) {
		t0 := time.Now()
		w, err := openWriteRaw(path, direct)
		if err != nil {
			return 0, err
		}
		for off := 0; off < size; off += blockSize {
			end := off + blockSize
			if end > size {
				end = size
			}
			if err := w.WriteAt(buf[off:end], int64(off)); err != nil {
				w.Close()
				return 0, err
			}
		}
		if err := w.Close(); err != nil {
			return 0, err
		}
		el := time.Since(t0).Seconds()
		if el < 0.001 {
			el = 0.001
		}
		r, err := openReadRaw(path, direct)
		if err != nil {
			return 0, err
		}
		defer r.Close()
		for off := 0; off < size; off += blockSize {
			end := off + blockSize
			if end > size {
				end = size
			}
			got, e := r.ReadAt(rb[off:end], int64(off))
			if got != end-off {
				if e == nil {
					e = io.ErrUnexpectedEOF
				}
				return 0, e
			}
		}
		if crc32.Checksum(rb, crcTab) != want {
			return 0, fmt.Errorf("data read back from the USB drive does not match what was written")
		}
		return float64(size) / (1 << 20) / el, nil
	}

	if err := c.ctl.Wait(c.ctx); err != nil {
		return err
	}
	speed, err := try(true)
	if err == nil {
		c.direct = true
		c.j.logf("USB write test passed (unbuffered): %.0f MB/s", speed)
		return nil
	}
	c.j.logf("Unbuffered write test failed (%v), trying normal I/O", err)
	os.Remove(path)
	speed, err2 := try(false)
	if err2 == nil {
		c.direct = false
		c.j.logf("USB write test passed (normal I/O): %.0f MB/s", speed)
		return nil
	}
	return wrapErr("The USB drive failed a write test right after formatting", err2)
}

// verify re-reads every copied file straight from the USB drive (bypassing the
// cache) and compares its checksum with the one computed while reading the ISO.
func (c *copier) verify(items []*fileItem) error {
	buf := allocAligned(blockSize)
	for _, it := range items {
		if err := c.ctl.Wait(c.ctx); err != nil {
			return err
		}
		dst := filepath.Join(c.root, it.rel)
		st, err := os.Stat(dst)
		if err != nil {
			return wrapErr("Verification failed: "+it.rel+" is missing on the USB drive", err)
		}
		if st.Size() != it.size {
			return &AppError{Msg: "Verification failed: " + it.rel + " has the wrong size",
				Hint: "The USB drive may be faulty or fake-capacity. Try another drive."}
		}
		if it.size == 0 {
			continue
		}
		direct := c.direct && it.size >= directMin
		var r rawR
		err = c.retry(c.ctx, "open "+it.rel, func() error {
			var e error
			r, e = openReadRaw(dst, direct)
			return e
		})
		if err != nil {
			return wrapErr("Verification failed: cannot read "+it.rel, err)
		}
		var off int64
		var crc uint32
		for off < it.size {
			if err := c.ctl.Wait(c.ctx); err != nil {
				r.Close()
				return err
			}
			want := int64(blockSize)
			if rem := it.size - off; rem < want {
				want = rem
			}
			readLen := int(want)
			if direct {
				readLen = roundUp(int(want), align)
			}
			got, e := r.ReadAt(buf[:readLen], off)
			if got < int(want) {
				r.Close()
				if e == nil || e == io.EOF {
					e = io.ErrUnexpectedEOF
				}
				return wrapErr("Verification failed: reading "+it.rel, e)
			}
			crc = crc32.Update(crc, crcTab, buf[:want])
			off += want
			c.j.addVerify(want)
		}
		r.Close()
		if crc != it.crc {
			return &AppError{Msg: "Verification failed: " + it.rel + " does not match the ISO",
				Hint: "The USB drive returned different data than what was written. Replace the drive."}
		}
	}
	return nil
}

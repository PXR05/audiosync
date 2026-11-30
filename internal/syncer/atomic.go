package syncer

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const tempSuffix = ".syncpixel.tmp"

var copyBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 256*1024)
		return &b
	},
}

func AtomicWriteStream(
	ctx context.Context,
	destPath string,
	r io.Reader,
	expectedSize int64,
	modTime time.Time,
	onBytes func(int64),
) (int64, error) {
	dir := filepath.Dir(destPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	base := filepath.Base(destPath)
	tmp, err := os.CreateTemp(dir, "."+base+".*"+tempSuffix)
	if err != nil {
		return 0, err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	bufPtr := copyBufPool.Get().(*[]byte)
	buf := *bufPtr
	defer copyBufPool.Put(bufPtr)

	var written int64
	for {
		if err := ctx.Err(); err != nil {
			_ = tmp.Close()
			return written, err
		}
		nr, rErr := r.Read(buf)
		if nr > 0 {
			nw, wErr := tmp.Write(buf[:nr])
			if nw > 0 {
				written += int64(nw)
				if onBytes != nil {
					onBytes(int64(nw))
				}
			}
			if wErr != nil {
				_ = tmp.Close()
				return written, wErr
			}
			if nw != nr {
				_ = tmp.Close()
				return written, io.ErrShortWrite
			}
		}
		if rErr != nil {
			if rErr == io.EOF {
				break
			}
			_ = tmp.Close()
			return written, rErr
		}
	}

	if expectedSize > 0 && written != expectedSize {
		_ = tmp.Close()
		return written, fmt.Errorf("size mismatch: got %d bytes, expected %d", written, expectedSize)
	}

	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return written, err
	}
	if err := tmp.Close(); err != nil {
		return written, err
	}
	if !modTime.IsZero() {
		_ = os.Chtimes(tmpPath, modTime, modTime)
	}
	if err := atomicReplace(tmpPath, destPath); err != nil {
		return written, err
	}
	cleanup = false
	return written, nil
}

func SweepStaleTempFiles(rootDir string) {
	_ = filepath.WalkDir(rootDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d == nil {
			return nil
		}
		if !d.IsDir() && (strings.HasSuffix(d.Name(), tempSuffix) || strings.Contains(d.Name(), ".syncpixel.")) {
			_ = os.Remove(p)
		}
		return nil
	})
}

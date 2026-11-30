//go:build !windows

package syncer

import "os"

func atomicReplace(srcPath, dstPath string) error {
	return os.Rename(srcPath, dstPath)
}

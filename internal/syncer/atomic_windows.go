//go:build windows

package syncer

import (
	"time"

	"golang.org/x/sys/windows"
)

func atomicReplace(srcPath, dstPath string) error {
	src, err := windows.UTF16PtrFromString(srcPath)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(dstPath)
	if err != nil {
		return err
	}
	flags := uint32(windows.MOVEFILE_REPLACE_EXISTING | windows.MOVEFILE_WRITE_THROUGH)
	for attempt := 0; attempt < 3; attempt++ {
		err = windows.MoveFileEx(src, dst, flags)
		if err == nil {
			return nil
		}
		if err == windows.ERROR_SHARING_VIOLATION || err == windows.ERROR_ACCESS_DENIED {
			time.Sleep(time.Duration(attempt+1) * 25 * time.Millisecond)
			continue
		}
		return err
	}
	return err
}

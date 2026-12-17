//go:build windows

package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	wmSettingChange = 0x001A
	hwndBroadcast   = 0xffff
	smtoAbortIfHung = 0x0002
)

func EnsureInstallDirOnUserPath() {
	if mygo.IsDev() {
		return
	}

	exe, err := os.Executable()
	if err != nil {
		return
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	dir := filepath.Clean(filepath.Dir(exe))

	info, err := os.Stat(filepath.Join(dir, "AudioSync.com"))
	if err != nil || info.IsDir() {
		return
	}

	k, _, err := registry.CreateKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()

	raw, valType, err := k.GetStringValue("Path")
	if err != nil {
		if !errors.Is(err, registry.ErrNotExist) {
			return
		}
		raw = ""
		valType = registry.EXPAND_SZ
	}

	updated, changed := appendUserPath(raw, dir, registry.ExpandString)
	if !changed {
		return
	}

	if valType == registry.EXPAND_SZ {
		err = k.SetExpandStringValue("Path", updated)
	} else {
		err = k.SetStringValue("Path", updated)
	}
	if err != nil {
		return
	}

	envPtr, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	user32 := windows.NewLazySystemDLL("user32.dll")
	sendMessageTimeout := user32.NewProc("SendMessageTimeoutW")
	_, _, _ = sendMessageTimeout.Call(
		uintptr(hwndBroadcast),
		uintptr(wmSettingChange),
		0,
		uintptr(unsafe.Pointer(envPtr)),
		uintptr(smtoAbortIfHung),
		uintptr(5000),
		0,
	)
}

func appendUserPath(raw, dir string, expand func(string) (string, error)) (string, bool) {
	target := normalizeWindowsPathEntry(dir)
	if target == "" {
		return raw, false
	}

	var parts []string
	for _, entry := range strings.Split(raw, ";") {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		parts = append(parts, trimmed)
		if strings.EqualFold(normalizeWindowsPathEntry(trimmed), target) {
			return raw, false
		}
		if expand != nil {
			if expanded, err := expand(trimmed); err == nil {
				if strings.EqualFold(normalizeWindowsPathEntry(expanded), target) {
					return raw, false
				}
			}
		}
	}

	parts = append(parts, target)
	return strings.Join(parts, ";"), true
}

func normalizeWindowsPathEntry(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimRight(p, `\/`)
	return p
}

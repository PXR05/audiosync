//go:build windows

package cli

import (
	"os"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	attachParentProcess            = ^uint32(0) // (DWORD)-1
	enableProcessedInput           = 0x0001
	enableLineInput                = 0x0002
	enableEchoInput                = 0x0004
	enableVirtualTerminalInput     = 0x0200
	enableVirtualTerminalOutput    = 0x0004
	keyEventRecordType             = 0x0001
	vkBack                         = 0x08
	vkReturn                       = 0x0D
	vkEscape                       = 0x1B
	vkSpace                        = 0x20
	vkLeft                         = 0x25
	vkUp                           = 0x26
	vkRight                        = 0x27
	vkDown                         = 0x28
	cpUTF8                         = 65001
)

var (
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procAttachConsole              = kernel32.NewProc("AttachConsole")
	procAllocConsole               = kernel32.NewProc("AllocConsole")
	procFreeConsole                = kernel32.NewProc("FreeConsole")
	procSetConsoleTitleW           = kernel32.NewProc("SetConsoleTitleW")
	procGetConsoleOutputCP         = kernel32.NewProc("GetConsoleOutputCP")
	procReadConsoleInputW          = kernel32.NewProc("ReadConsoleInputW")
	procGetConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")

	attachedParentConsole bool
	allocatedOwnConsole   bool
)

// AttachConsoleIfNeeded attaches to the parent terminal console when a Windows
// GUI-subsystem binary is invoked with CLI arguments from a terminal.
func AttachConsoleIfNeeded() {
	if isValidConsoleOrPipe(os.Stdout) && isValidConsoleOrPipe(os.Stdin) {
		return
	}
	r, _, _ := procAttachConsole.Call(uintptr(attachParentProcess))
	if r == 0 {
		return
	}
	attachedParentConsole = true
	reopenConsoleHandles()
}

// EnsureInteractiveConsole detaches from a shared parent console (where a
// GUI-subsystem process would race with the shell's line editor) and allocates
// a dedicated console window for interactive TUI prompts.
func EnsureInteractiveConsole() {
	if !attachedParentConsole {
		return
	}
	_, _, _ = procFreeConsole.Call()
	r, _, _ := procAllocConsole.Call()
	attachedParentConsole = false
	if r == 0 {
		return
	}
	allocatedOwnConsole = true
	if title, err := windows.UTF16PtrFromString("AudioSync CLI"); err == nil {
		_, _, _ = procSetConsoleTitleW.Call(uintptr(unsafe.Pointer(title)))
	}
	reopenConsoleHandlesForced()
}

func pauseBeforeExitOnOwnConsole() {
	if !allocatedOwnConsole || !isTTYFile(os.Stdin) {
		return
	}
	_, _ = os.Stdout.WriteString("Press any key to close...")
	if sess, err := newRawKeySession(os.Stdin); err == nil {
		_, _ = sess.readKey()
		sess.close()
	}
}

func reopenConsoleHandles() {
	if !isValidConsoleOrPipe(os.Stdin) {
		if f, err := os.OpenFile("CONIN$", os.O_RDWR, 0); err == nil {
			os.Stdin = f
		}
	}
	if !isValidConsoleOrPipe(os.Stdout) {
		if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
			os.Stdout = f
		}
	}
	if !isValidConsoleOrPipe(os.Stderr) {
		if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
			os.Stderr = f
		}
	}
}

func reopenConsoleHandlesForced() {
	if f, err := os.OpenFile("CONIN$", os.O_RDWR, 0); err == nil {
		os.Stdin = f
	}
	if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		os.Stdout = f
		os.Stderr = f
	}
}

func isValidConsoleOrPipe(f *os.File) bool {
	if f == nil {
		return false
	}
	h := windows.Handle(f.Fd())
	if h == 0 || h == windows.InvalidHandle {
		return false
	}
	t, err := windows.GetFileType(h)
	return err == nil && t != windows.FILE_TYPE_UNKNOWN
}

func isTTYFile(f *os.File) bool {
	if f == nil {
		return false
	}
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil
}

func enableVTFile(f *os.File) bool {
	if f == nil {
		return false
	}
	h := windows.Handle(f.Fd())
	var mode uint32
	if windows.GetConsoleMode(h, &mode) != nil {
		return false
	}
	if mode&enableVirtualTerminalOutput != 0 {
		return true
	}
	return windows.SetConsoleMode(h, mode|enableVirtualTerminalOutput) == nil
}

func isConsoleUTF8() bool {
	r, _, _ := procGetConsoleOutputCP.Call()
	return uint32(r) == cpUTF8
}

func termWidthFile(f *os.File) int {
	if f == nil {
		return 80
	}
	var info struct {
		size, cursor             [2]int16
		attributes               uint16
		left, top, right, bottom int16
		maxSize                  [2]int16
	}
	if r, _, _ := procGetConsoleScreenBufferInfo.Call(f.Fd(), uintptr(unsafe.Pointer(&info))); r == 0 {
		return 80
	}
	w := int(info.right - info.left + 1)
	if w <= 0 {
		return 80
	}
	return w
}

type inputRecord struct {
	EventType uint16
	_         uint16
	Event     [16]byte
}

type keyInputRecord struct {
	KeyDown         int32
	RepeatCount     uint16
	VirtualKeyCode  uint16
	VirtualScanCode uint16
	UnicodeChar     uint16
	ControlKeyState uint32
}

type rawKeySession struct {
	handle  windows.Handle
	oldMode uint32
	pending rune
}

func newRawKeySession(f *os.File) (*rawKeySession, error) {
	h := windows.Handle(f.Fd())
	var oldMode uint32
	if err := windows.GetConsoleMode(h, &oldMode); err != nil {
		return nil, err
	}
	newMode := oldMode &^ (enableEchoInput | enableLineInput | enableProcessedInput | enableVirtualTerminalInput)
	if err := windows.SetConsoleMode(h, newMode); err != nil {
		return nil, err
	}
	return &rawKeySession{handle: h, oldMode: oldMode}, nil
}

func (s *rawKeySession) close() {
	if s != nil {
		_ = windows.SetConsoleMode(s.handle, s.oldMode)
	}
}

func (s *rawKeySession) readKey() (keyEvent, error) {
	for {
		var rec inputRecord
		var read uint32
		r, _, err := procReadConsoleInputW.Call(
			uintptr(s.handle),
			uintptr(unsafe.Pointer(&rec)),
			1,
			uintptr(unsafe.Pointer(&read)),
		)
		if r == 0 {
			return keyEvent{}, err
		}
		if read == 0 || rec.EventType != keyEventRecordType {
			continue
		}
		kr := (*keyInputRecord)(unsafe.Pointer(&rec.Event[0]))
		if kr.KeyDown == 0 {
			continue
		}

		if kr.UnicodeChar == 3 {
			return keyEvent{kind: keyCtrlC}, nil
		}
		if kr.UnicodeChar == 21 {
			return keyEvent{kind: keyCtrlU}, nil
		}

		switch kr.VirtualKeyCode {
		case vkLeft:
			return keyEvent{kind: keyLeft}, nil
		case vkRight:
			return keyEvent{kind: keyRight}, nil
		case vkUp:
			return keyEvent{kind: keyUp}, nil
		case vkDown:
			return keyEvent{kind: keyDown}, nil
		case vkReturn:
			return keyEvent{kind: keyEnter}, nil
		case vkEscape:
			return keyEvent{kind: keyEsc}, nil
		case vkBack:
			return keyEvent{kind: keyBackspace}, nil
		case vkSpace:
			return keyEvent{kind: keySpace, r: ' '}, nil
		}

		if kr.UnicodeChar >= 32 {
			r := rune(kr.UnicodeChar)
			if utf16.IsSurrogate(r) {
				if s.pending == 0 {
					s.pending = r
					continue
				}
				combined := utf16.DecodeRune(s.pending, r)
				s.pending = 0
				return keyEvent{kind: keyRune, r: combined}, nil
			}
			s.pending = 0
			return keyEvent{kind: keyRune, r: r}, nil
		}
	}
}

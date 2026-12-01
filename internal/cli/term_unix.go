//go:build !windows

package cli

import (
	"errors"
	"os"
	"time"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

// AttachConsoleIfNeeded is a no-op on non-Windows platforms.
func AttachConsoleIfNeeded() {}

// EnsureInteractiveConsole is a no-op on non-Windows platforms.
func EnsureInteractiveConsole() {}

func pauseBeforeExitOnOwnConsole() {}

func isTTYFile(f *os.File) bool {
	if f == nil {
		return false
	}
	_, err := unix.IoctlGetTermios(int(f.Fd()), ioctlGetTermios)
	return err == nil
}

func enableVTFile(f *os.File) bool {
	return f != nil
}

func isConsoleUTF8() bool {
	return true
}

func termWidthFile(f *os.File) int {
	if f == nil {
		return 80
	}
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil || ws.Col == 0 {
		return 80
	}
	return int(ws.Col)
}

type rawKeySession struct {
	fd      int
	oldTerm unix.Termios
}

func newRawKeySession(f *os.File) (*rawKeySession, error) {
	fd := int(f.Fd())
	oldTerm, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
	if err != nil {
		return nil, err
	}
	raw := *oldTerm
	raw.Lflag &^= unix.ECHO | unix.ICANON | unix.ISIG | unix.IEXTEN
	raw.Iflag &^= unix.IXON | unix.ICRNL | unix.BRKINT | unix.INPCK | unix.ISTRIP
	raw.Cc[unix.VMIN] = 1
	raw.Cc[unix.VTIME] = 0
	if err := unix.IoctlSetTermios(fd, ioctlSetTermios, &raw); err != nil {
		return nil, err
	}
	return &rawKeySession{fd: fd, oldTerm: *oldTerm}, nil
}

func (s *rawKeySession) close() {
	if s != nil {
		_ = unix.IoctlSetTermios(s.fd, ioctlSetTermios, &s.oldTerm)
	}
}

func (s *rawKeySession) readByteWithTimeout(timeout time.Duration) (byte, bool, error) {
	pfd := []unix.PollFd{{Fd: int32(s.fd), Events: unix.POLLIN}}
	ms := int(timeout / time.Millisecond)
	for {
		n, err := unix.Poll(pfd, ms)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return 0, false, err
		}
		if n == 0 {
			return 0, false, nil
		}
		var b [1]byte
		nr, rErr := unix.Read(s.fd, b[:])
		if errors.Is(rErr, unix.EINTR) {
			continue
		}
		if rErr != nil {
			return 0, false, rErr
		}
		if nr == 0 {
			return 0, false, nil
		}
		return b[0], true, nil
	}
}

func (s *rawKeySession) readKey() (keyEvent, error) {
	var b [1]byte
	for {
		n, err := unix.Read(s.fd, b[:])
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return keyEvent{}, err
		}
		if n == 0 {
			continue
		}
		break
	}

	ch := b[0]
	switch ch {
	case 3:
		return keyEvent{kind: keyCtrlC}, nil
	case 21:
		return keyEvent{kind: keyCtrlU}, nil
	case '\r', '\n':
		return keyEvent{kind: keyEnter}, nil
	case 127, 8:
		return keyEvent{kind: keyBackspace}, nil
	case ' ':
		return keyEvent{kind: keySpace, r: ' '}, nil
	case 27:
		b1, ok, err := s.readByteWithTimeout(35 * time.Millisecond)
		if err != nil {
			return keyEvent{}, err
		}
		if !ok {
			return keyEvent{kind: keyEsc}, nil
		}
		if b1 == '[' || b1 == 'O' {
			b2, ok2, err := s.readByteWithTimeout(35 * time.Millisecond)
			if err != nil {
				return keyEvent{}, err
			}
			if !ok2 {
				return keyEvent{kind: keyEsc}, nil
			}
			switch b2 {
			case 'A':
				return keyEvent{kind: keyUp}, nil
			case 'B':
				return keyEvent{kind: keyDown}, nil
			case 'C':
				return keyEvent{kind: keyRight}, nil
			case 'D':
				return keyEvent{kind: keyLeft}, nil
			}
		}
		return keyEvent{kind: keyNone}, nil
	}

	if ch < utf8.RuneSelf {
		return keyEvent{kind: keyRune, r: rune(ch)}, nil
	}

	buf := []byte{ch}
	for !utf8.FullRune(buf) && len(buf) < utf8.UTFMax {
		nb, ok, err := s.readByteWithTimeout(35 * time.Millisecond)
		if err != nil || !ok {
			break
		}
		buf = append(buf, nb)
	}
	r, _ := utf8.DecodeRune(buf)
	return keyEvent{kind: keyRune, r: r}, nil
}

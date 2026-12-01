package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

type keyKind int

const (
	keyNone keyKind = iota
	keyUp
	keyDown
	keyLeft
	keyRight
	keyEnter
	keySpace
	keyEsc
	keyCtrlC
	keyCtrlU
	keyBackspace
	keyRune
)

type keyEvent struct {
	kind keyKind
	r    rune
}

type symbols struct {
	cornerTop    string
	rail         string
	cornerBottom string
	active       string
	done         string
	pointer      string
	ok           string
	fail         string
	warn         string
	radioOn      string
	radioOff     string
	checkOn      string
	checkOff     string
	arrow        string
}

func defaultSymbols(unicode bool) symbols {
	if !unicode {
		return symbols{
			cornerTop:    "+",
			rail:         "|",
			cornerBottom: "`",
			active:       "*",
			done:         "o",
			pointer:      ">",
			ok:           "+",
			fail:         "x",
			warn:         "!",
			radioOn:      "(*)",
			radioOff:     "( )",
			checkOn:      "[x]",
			checkOff:     "[ ]",
			arrow:        "->",
		}
	}
	return symbols{
		cornerTop:    "┌",
		rail:         "│",
		cornerBottom: "└",
		active:       "◆",
		done:         "◇",
		pointer:      "❯",
		ok:           "✓",
		fail:         "✗",
		warn:         "⚠",
		radioOn:      "●",
		radioOff:     "○",
		checkOn:      "◼",
		checkOff:     "◻",
		arrow:        "→",
	}
}

type theme struct {
	color bool
	sym   symbols
}

func newTheme(color, unicode bool) theme {
	return theme{
		color: color,
		sym:   defaultSymbols(unicode),
	}
}

func (t theme) wrap(code, s string) string {
	if !t.color || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (t theme) bold(s string) string   { return t.wrap("1", s) }
func (t theme) dim(s string) string    { return t.wrap("2", s) }
func (t theme) cyan(s string) string   { return t.wrap("36", s) }
func (t theme) green(s string) string  { return t.wrap("32", s) }
func (t theme) yellow(s string) string { return t.wrap("33", s) }
func (t theme) red(s string) string    { return t.wrap("31", s) }
func (t theme) accent(s string) string { return t.wrap("1;36", s) }

func supportsUnicode() bool {
	if runtime.GOOS == "windows" {
		if os.Getenv("WT_SESSION") != "" || os.Getenv("TERM_PROGRAM") != "" || os.Getenv("ConEmuANSI") == "ON" {
			return true
		}
		if strings.Contains(strings.ToLower(os.Getenv("TERM")), "xterm") {
			return true
		}
		return isConsoleUTF8()
	}
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		v := strings.ToLower(os.Getenv(k))
		if v != "" {
			return strings.Contains(v, "utf-8") || strings.Contains(v, "utf8")
		}
	}
	return true
}

func formatBytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}

func expandHome(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || p[0] != '~' {
		return p
	}
	if len(p) > 1 && p[1] != '/' && p[1] != '\\' {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if len(p) == 1 {
		return home
	}
	return filepath.Join(home, p[2:])
}

// truncateVisible truncates s to at most maxCols visible runes while preserving
// ANSI SGR escape sequences and appending a reset if truncated inside color.
func truncateVisible(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
	// Fast check: count visible runes.
	vis := visibleLen(s)
	if vis <= maxCols {
		return s
	}

	var b strings.Builder
	limit := maxCols
	if maxCols > 1 {
		limit = maxCols - 1
	}

	count := 0
	inEsc := false
	for i := 0; i < len(s); {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			inEsc = true
			b.WriteByte(s[i])
			i++
			continue
		}
		if inEsc {
			b.WriteByte(s[i])
			if (s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z') {
				inEsc = false
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if count >= limit {
			break
		}
		b.WriteRune(r)
		count++
		i += size
	}
	if maxCols > 1 {
		b.WriteString("…")
	}
	if strings.Contains(s, "\x1b[") {
		b.WriteString("\x1b[0m")
	}
	return b.String()
}

func visibleLen(s string) int {
	n := 0
	inEsc := false
	for i := 0; i < len(s); {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			inEsc = true
			i++
			continue
		}
		if inEsc {
			if (s[i] >= 'A' && s[i] <= 'Z') || (s[i] >= 'a' && s[i] <= 'z') {
				inEsc = false
			}
			i++
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		n++
		i += size
	}
	return n
}

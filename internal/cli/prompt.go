package cli

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// ErrCancelled is returned when the user aborts an interactive prompt (Esc or Ctrl+C).
var ErrCancelled = errors.New("cancelled")

// Option represents a selectable item in Select or MultiSelect prompts.
type Option struct {
	Value string
	Label string
	Hint  string
}

// Prompter renders a Clack-inspired guided terminal UI with interactive TTY
// key navigation and a clean line-buffered fallback for non-TTY streams.
type Prompter struct {
	in          io.Reader
	out         io.Writer
	inFile      *os.File
	outFile     *os.File
	reader      *bufio.Reader
	interactive bool
	theme       theme
}

// NewPrompter creates a Prompter bound to in and out.
func NewPrompter(in io.Reader, out io.Writer, noColor bool) *Prompter {
	inFile, inOK := in.(*os.File)
	outFile, outOK := out.(*os.File)

	isTTY := inOK && outOK && isTTYFile(inFile) && isTTYFile(outFile)
	vtOK := isTTY && enableVTFile(outFile)
	color := !noColor && os.Getenv("NO_COLOR") == "" && isTTY && vtOK

	return &Prompter{
		in:          in,
		out:         out,
		inFile:      inFile,
		outFile:     outFile,
		reader:      bufio.NewReader(in),
		interactive: isTTY && vtOK,
		theme:       newTheme(color, supportsUnicode()),
	}
}

func (p *Prompter) maxCols() int {
	w := 80
	if p.interactive && p.outFile != nil {
		w = termWidthFile(p.outFile)
	}
	if w <= 1 {
		return 79
	}
	return w - 1
}

func (p *Prompter) rail() string {
	return p.theme.dim(p.theme.sym.rail)
}

func (p *Prompter) writeLine(s string) {
	_, _ = fmt.Fprintln(p.out, truncateVisible(s, p.maxCols()))
}

func (p *Prompter) writeRaw(s string) {
	_, _ = fmt.Fprint(p.out, s)
}

func (p *Prompter) renderFrame(prevLines int, lines []string) int {
	cols := p.maxCols()
	var buf bytes.Buffer
	if prevLines > 0 {
		fmt.Fprintf(&buf, "\x1b[%dA\r", prevLines)
	}
	for _, l := range lines {
		buf.WriteString("\x1b[2K")
		buf.WriteString(truncateVisible(l, cols))
		buf.WriteString("\r\n")
	}
	buf.WriteString("\x1b[J")
	_, _ = p.out.Write(buf.Bytes())
	return len(lines)
}

func (p *Prompter) clearFrame(prevLines int) {
	if prevLines > 0 {
		p.writeRaw(fmt.Sprintf("\x1b[%dA\r\x1b[J", prevLines))
	}
}

// Intro prints the top rail and header for a guided flow.
func (p *Prompter) Intro(title, subtitle string) {
	p.writeLine("")
	header := p.theme.dim(p.theme.sym.cornerTop) + "  " + p.theme.accent(title)
	if subtitle != "" {
		header += " " + p.theme.dim("· "+subtitle)
	}
	p.writeLine(header)
	p.writeLine(p.rail())
}

// Outro prints the closing rail and completion message.
func (p *Prompter) Outro(msg string) {
	p.writeLine(p.theme.dim(p.theme.sym.cornerBottom) + "  " + p.theme.green(p.theme.sym.ok) + " " + p.theme.bold(msg))
	p.writeLine("")
}

// Cancel prints the closing rail for a cancelled flow.
func (p *Prompter) Cancel(msg string) {
	if msg == "" {
		msg = "Cancelled"
	}
	p.writeLine(p.theme.dim(p.theme.sym.cornerBottom) + "  " + p.theme.yellow(msg))
	p.writeLine("")
}

// StepInfo prints an informational line on the guide rail.
func (p *Prompter) StepInfo(msg string) {
	p.writeLine(p.rail() + "  " + p.theme.dim(msg))
}

// Success prints a green checkmark status line on the guide rail.
func (p *Prompter) Success(msg string) {
	p.writeLine(p.rail() + "  " + p.theme.green(p.theme.sym.ok) + " " + msg)
}

// Warn prints a yellow warning status line on the guide rail.
func (p *Prompter) Warn(msg string) {
	p.writeLine(p.rail() + "  " + p.theme.yellow(p.theme.sym.warn) + " " + p.theme.yellow(msg))
}

// Error prints a red error status line on the guide rail.
func (p *Prompter) Error(msg string) {
	p.writeLine(p.rail() + "  " + p.theme.red(p.theme.sym.fail) + " " + p.theme.red(msg))
}

// Summary renders key-value pairs cleanly aligned along the guide rail.
func (p *Prompter) Summary(rows [][2]string) {
	if len(rows) == 0 {
		return
	}
	maxKey := 0
	for _, r := range rows {
		if len(r[0]) > maxKey {
			maxKey = len(r[0])
		}
	}
	p.writeLine(p.rail())
	for _, r := range rows {
		pad := strings.Repeat(" ", maxKey-len(r[0])+2)
		p.writeLine(p.rail() + "  " + p.theme.dim(r[0]+pad) + r[1])
	}
	p.writeLine(p.rail())
}

func (p *Prompter) readLineTrimmed() (string, error) {
	line, err := p.reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimSpace(strings.TrimRight(line, "\r\n")), nil
}

// Text prompts for a single line of text with optional default, placeholder, and validation.
func (p *Prompter) Text(label, defaultVal, placeholder string, validate func(string) error) (string, error) {
	hint := ""
	if defaultVal != "" {
		hint = fmt.Sprintf(" [%s]", defaultVal)
	} else if placeholder != "" {
		hint = fmt.Sprintf(" (%s)", placeholder)
	}

	if !p.interactive {
		for {
			p.writeLine(p.theme.cyan(p.theme.sym.active) + "  " + p.theme.bold(label) + p.theme.dim(hint))
			p.writeRaw(p.rail() + "  " + p.theme.cyan(p.theme.sym.pointer) + " ")

			val, err := p.readLineTrimmed()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return "", ErrCancelled
				}
				return "", err
			}
			if val == "" && defaultVal != "" {
				val = defaultVal
			}
			if validate != nil {
				if vErr := validate(val); vErr != nil {
					p.Error(vErr.Error())
					p.writeLine(p.rail())
					continue
				}
			}
			p.writeLine(p.rail())
			return val, nil
		}
	}

	sess, err := newRawKeySession(p.inFile)
	if err != nil {
		return "", err
	}
	defer sess.close()

	p.writeRaw("\x1b[?25l")
	defer p.writeRaw("\x1b[?25h")

	var runes []rune
	cursor := 0
	errMsg := ""
	rendered := 0

	render := func() {
		var inputView string
		if len(runes) == 0 {
			if placeholder != "" && defaultVal == "" {
				inputView = p.theme.cyan("▏") + p.theme.dim(placeholder)
			} else {
				inputView = p.theme.cyan("▏")
			}
		} else {
			left := string(runes[:cursor])
			right := string(runes[cursor:])
			inputView = left + p.theme.cyan("▏") + right
		}
		lines := []string{
			p.theme.cyan(p.theme.sym.active) + "  " + p.theme.bold(label) + p.theme.dim(hint),
			p.rail() + "  " + p.theme.cyan(p.theme.sym.pointer) + " " + inputView,
		}
		if errMsg != "" {
			lines = append(lines, p.rail()+"  "+p.theme.red(p.theme.sym.fail)+" "+p.theme.red(errMsg))
		}
		rendered = p.renderFrame(rendered, lines)
	}

	render()
	for {
		ev, rErr := sess.readKey()
		if rErr != nil {
			return "", rErr
		}
		switch ev.kind {
		case keyCtrlC, keyEsc:
			p.clearFrame(rendered)
			return "", ErrCancelled
		case keyLeft:
			if cursor > 0 {
				cursor--
				render()
			}
		case keyRight:
			if cursor < len(runes) {
				cursor++
				render()
			}
		case keyBackspace:
			if cursor > 0 {
				runes = append(runes[:cursor-1], runes[cursor:]...)
				cursor--
				errMsg = ""
				render()
			}
		case keyCtrlU:
			runes = nil
			cursor = 0
			errMsg = ""
			render()
		case keySpace, keyRune:
			if ev.r >= 32 {
				runes = append(runes[:cursor], append([]rune{ev.r}, runes[cursor:]...)...)
				cursor++
				errMsg = ""
				render()
			}
		case keyEnter:
			val := strings.TrimSpace(string(runes))
			if val == "" && defaultVal != "" {
				val = defaultVal
			}
			if validate != nil {
				if vErr := validate(val); vErr != nil {
					errMsg = vErr.Error()
					render()
					continue
				}
			}
			p.clearFrame(rendered)
			display := val
			if display == "" {
				display = p.theme.dim("(empty)")
			} else {
				display = p.theme.dim(display)
			}
			p.writeLine(p.theme.green(p.theme.sym.done) + "  " + label)
			p.writeLine(p.rail() + "  " + display)
			p.writeLine(p.rail())
			return val, nil
		}
	}
}

// Password prompts for a secret, masking input with bullets in interactive TTY mode.
func (p *Prompter) Password(label string, required bool) (string, error) {
	if !p.interactive {
		for {
			p.writeLine(p.theme.cyan(p.theme.sym.active) + "  " + p.theme.bold(label))
			p.writeRaw(p.rail() + "  " + p.theme.cyan(p.theme.sym.pointer) + " ")
			val, err := p.readLineTrimmed()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return "", ErrCancelled
				}
				return "", err
			}
			if required && val == "" {
				p.Error("This field is required.")
				p.writeLine(p.rail())
				continue
			}
			p.writeLine(p.rail())
			return val, nil
		}
	}

	sess, err := newRawKeySession(p.inFile)
	if err != nil {
		return "", err
	}
	defer sess.close()

	var runes []rune
	errMsg := ""
	rendered := 0

	render := func() {
		lines := []string{
			p.theme.cyan(p.theme.sym.active) + "  " + p.theme.bold(label),
			p.rail() + "  " + p.theme.cyan(p.theme.sym.pointer) + " " + strings.Repeat("•", len(runes)),
		}
		if errMsg != "" {
			lines = append(lines, p.rail()+"  "+p.theme.red(p.theme.sym.fail)+" "+p.theme.red(errMsg))
		}
		rendered = p.renderFrame(rendered, lines)
	}

	render()
	for {
		ev, rErr := sess.readKey()
		if rErr != nil {
			return "", rErr
		}
		switch ev.kind {
		case keyCtrlC, keyEsc:
			p.clearFrame(rendered)
			return "", ErrCancelled
		case keyEnter:
			val := string(runes)
			if required && val == "" {
				errMsg = "This field is required."
				render()
				continue
			}
			p.clearFrame(rendered)
			masked := p.theme.dim("(empty)")
			if len(runes) > 0 {
				masked = p.theme.dim(strings.Repeat("•", min(len(runes), 12)))
			}
			p.writeLine(p.theme.green(p.theme.sym.done) + "  " + label)
			p.writeLine(p.rail() + "  " + masked)
			p.writeLine(p.rail())
			return val, nil
		case keyBackspace:
			if len(runes) > 0 {
				runes = runes[:len(runes)-1]
			}
			errMsg = ""
			render()
		case keySpace, keyRune:
			if ev.r >= 32 {
				runes = append(runes, ev.r)
				errMsg = ""
				render()
			}
		}
	}
}

// Confirm prompts for a yes/no boolean choice.
func (p *Prompter) Confirm(label string, defaultYes bool) (bool, error) {
	if !p.interactive {
		defHint := "y/N"
		if defaultYes {
			defHint = "Y/n"
		}
		for {
			p.writeLine(p.theme.cyan(p.theme.sym.active) + "  " + p.theme.bold(label) + " " + p.theme.dim("["+defHint+"]"))
			p.writeRaw(p.rail() + "  " + p.theme.cyan(p.theme.sym.pointer) + " ")
			val, err := p.readLineTrimmed()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return false, ErrCancelled
				}
				return false, err
			}
			if val == "" {
				p.writeLine(p.rail())
				return defaultYes, nil
			}
			switch strings.ToLower(val) {
			case "y", "yes", "true", "1":
				p.writeLine(p.rail())
				return true, nil
			case "n", "no", "false", "0":
				p.writeLine(p.rail())
				return false, nil
			default:
				p.Error("Please enter y or n.")
				p.writeLine(p.rail())
			}
		}
	}

	sess, err := newRawKeySession(p.inFile)
	if err != nil {
		return false, err
	}
	defer sess.close()

	p.writeRaw("\x1b[?25l")
	defer p.writeRaw("\x1b[?25h")

	yes := defaultYes
	rendered := 0

	render := func() {
		yesStr := p.theme.dim(p.theme.sym.radioOff + " Yes")
		noStr := p.theme.dim(p.theme.sym.radioOff + " No")
		if yes {
			yesStr = p.theme.green(p.theme.sym.radioOn) + " " + p.theme.bold("Yes")
		} else {
			noStr = p.theme.green(p.theme.sym.radioOn) + " " + p.theme.bold("No")
		}
		lines := []string{
			p.theme.cyan(p.theme.sym.active) + "  " + p.theme.bold(label),
			p.rail() + "  " + yesStr + "   " + noStr + "  " + p.theme.dim("(y/n, arrows, Enter)"),
		}
		rendered = p.renderFrame(rendered, lines)
	}

	render()
	for {
		ev, rErr := sess.readKey()
		if rErr != nil {
			return false, rErr
		}
		switch ev.kind {
		case keyCtrlC, keyEsc:
			p.clearFrame(rendered)
			return false, ErrCancelled
		case keyUp, keyDown, keyLeft, keyRight, keySpace:
			yes = !yes
			render()
		case keyRune:
			switch ev.r {
			case 'y', 'Y':
				yes = true
				render()
			case 'n', 'N':
				yes = false
				render()
			case 'h', 'j', 'k', 'l':
				yes = !yes
				render()
			}
		case keyEnter:
			p.clearFrame(rendered)
			ans := "No"
			if yes {
				ans = "Yes"
			}
			p.writeLine(p.theme.green(p.theme.sym.done) + "  " + label)
			p.writeLine(p.rail() + "  " + p.theme.dim(ans))
			p.writeLine(p.rail())
			return yes, nil
		}
	}
}

// Select prompts the user to pick one option from options.
func (p *Prompter) Select(label string, options []Option, defaultIdx int) (Option, error) {
	if len(options) == 0 {
		return Option{}, fmt.Errorf("no options available for %s", label)
	}
	if defaultIdx < 0 || defaultIdx >= len(options) {
		defaultIdx = 0
	}

	if !p.interactive {
		for {
			p.writeLine(p.theme.cyan(p.theme.sym.active) + "  " + p.theme.bold(label))
			for i, o := range options {
				marker := " "
				if i == defaultIdx {
					marker = p.theme.cyan("*")
				}
				line := fmt.Sprintf("%s  %s %d) %s", p.rail(), marker, i+1, o.Label)
				if o.Hint != "" {
					line += " " + p.theme.dim("— "+o.Hint)
				}
				p.writeLine(line)
			}
			p.writeRaw(fmt.Sprintf("%s  %s Choice [%d]: ", p.rail(), p.theme.cyan(p.theme.sym.pointer), defaultIdx+1))
			val, err := p.readLineTrimmed()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return Option{}, ErrCancelled
				}
				return Option{}, err
			}
			if val == "" {
				p.writeLine(p.rail())
				return options[defaultIdx], nil
			}
			if idx, err := strconv.Atoi(val); err == nil && idx >= 1 && idx <= len(options) {
				p.writeLine(p.rail())
				return options[idx-1], nil
			}
			for _, o := range options {
				if strings.EqualFold(val, o.Value) || strings.EqualFold(val, o.Label) {
					p.writeLine(p.rail())
					return o, nil
				}
			}
			p.Error(fmt.Sprintf("Enter a number between 1 and %d.", len(options)))
			p.writeLine(p.rail())
		}
	}

	sess, err := newRawKeySession(p.inFile)
	if err != nil {
		return Option{}, err
	}
	defer sess.close()

	p.writeRaw("\x1b[?25l")
	defer p.writeRaw("\x1b[?25h")

	cursor := defaultIdx
	offset := 0
	const maxVisible = 10
	rendered := 0

	adjustViewport := func() {
		if len(options) <= maxVisible {
			offset = 0
			return
		}
		if cursor < offset {
			offset = cursor
		}
		if cursor >= offset+maxVisible {
			offset = cursor - maxVisible + 1
		}
	}

	render := func() {
		adjustViewport()
		lines := []string{
			p.theme.cyan(p.theme.sym.active) + "  " + p.theme.bold(label) + " " + p.theme.dim("(↑/↓, Enter)"),
		}
		end := min(len(options), offset+maxVisible)
		for i := offset; i < end; i++ {
			o := options[i]
			if i == cursor {
				line := p.rail() + "  " + p.theme.cyan(p.theme.sym.radioOn) + " " + p.theme.bold(o.Label)
				if o.Hint != "" {
					line += " " + p.theme.dim("("+o.Hint+")")
				}
				lines = append(lines, line)
			} else {
				line := p.rail() + "  " + p.theme.dim(p.theme.sym.radioOff+" "+o.Label)
				lines = append(lines, line)
			}
		}
		if len(options) > maxVisible {
			lines = append(lines, p.rail()+"  "+p.theme.dim(fmt.Sprintf("Showing %d-%d of %d", offset+1, end, len(options))))
		}
		rendered = p.renderFrame(rendered, lines)
	}

	render()
	for {
		ev, rErr := sess.readKey()
		if rErr != nil {
			return Option{}, rErr
		}
		switch ev.kind {
		case keyCtrlC, keyEsc:
			p.clearFrame(rendered)
			return Option{}, ErrCancelled
		case keyUp:
			cursor = (cursor - 1 + len(options)) % len(options)
			render()
		case keyDown:
			cursor = (cursor + 1) % len(options)
			render()
		case keyRune:
			if ev.r == 'k' {
				cursor = (cursor - 1 + len(options)) % len(options)
				render()
			} else if ev.r == 'j' {
				cursor = (cursor + 1) % len(options)
				render()
			} else if ev.r >= '1' && ev.r <= '9' {
				idx := int(ev.r - '1')
				if idx < len(options) {
					cursor = idx
					render()
				}
			}
		case keyEnter:
			p.clearFrame(rendered)
			picked := options[cursor]
			p.writeLine(p.theme.green(p.theme.sym.done) + "  " + label)
			p.writeLine(p.rail() + "  " + p.theme.dim(picked.Label))
			p.writeLine(p.rail())
			return picked, nil
		}
	}
}

// MultiSelect prompts the user to toggle zero or more options from options.
func (p *Prompter) MultiSelect(label string, options []Option) ([]Option, error) {
	return p.MultiSelectWithDefaults(label, options, nil)
}

// MultiSelectWithDefaults prompts the user to toggle options, pre-selecting any
// option whose Value or Label is in defaultSelected.
func (p *Prompter) MultiSelectWithDefaults(label string, options []Option, defaultSelected []string) ([]Option, error) {
	if len(options) == 0 {
		return nil, nil
	}

	if !p.interactive {
		p.writeLine(p.theme.cyan(p.theme.sym.active) + "  " + p.theme.bold(label) + " " + p.theme.dim("(comma-separated numbers, or 'all')"))
		for i, o := range options {
			line := fmt.Sprintf("%s  %d) %s", p.rail(), i+1, o.Label)
			if o.Hint != "" {
				line += " " + p.theme.dim("— "+o.Hint)
			}
			p.writeLine(line)
		}
		p.writeRaw(p.rail() + "  " + p.theme.cyan(p.theme.sym.pointer) + " Selection: ")
		val, err := p.readLineTrimmed()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, ErrCancelled
			}
			return nil, err
		}
		p.writeLine(p.rail())
		if val == "" {
			return nil, nil
		}
		if strings.EqualFold(val, "all") {
			out := make([]Option, len(options))
			copy(out, options)
			return out, nil
		}
		seen := make(map[int]bool)
		var out []Option
		for _, part := range strings.Split(val, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if idx, err := strconv.Atoi(part); err == nil && idx >= 1 && idx <= len(options) {
				if !seen[idx-1] {
					seen[idx-1] = true
					out = append(out, options[idx-1])
				}
				continue
			}
			for i, o := range options {
				if strings.EqualFold(part, o.Value) || strings.EqualFold(part, o.Label) {
					if !seen[i] {
						seen[i] = true
						out = append(out, o)
					}
					break
				}
			}
		}
		return out, nil
	}

	sess, err := newRawKeySession(p.inFile)
	if err != nil {
		return nil, err
	}
	defer sess.close()

	p.writeRaw("\x1b[?25l")
	defer p.writeRaw("\x1b[?25h")

	selected := make([]bool, len(options))
	if len(defaultSelected) > 0 {
		defSet := make(map[string]bool, len(defaultSelected))
		for _, v := range defaultSelected {
			defSet[v] = true
		}
		for i, o := range options {
			if defSet[o.Value] || defSet[o.Label] {
				selected[i] = true
			}
		}
	}
	cursor := 0
	offset := 0
	const maxVisible = 10
	rendered := 0

	adjustViewport := func() {
		if len(options) <= maxVisible {
			offset = 0
			return
		}
		if cursor < offset {
			offset = cursor
		}
		if cursor >= offset+maxVisible {
			offset = cursor - maxVisible + 1
		}
	}

	selectedCount := func() int {
		n := 0
		for _, s := range selected {
			if s {
				n++
			}
		}
		return n
	}

	render := func() {
		adjustViewport()
		lines := []string{
			p.theme.cyan(p.theme.sym.active) + "  " + p.theme.bold(label) + " " + p.theme.dim("(Space toggle, a all, Enter done)"),
		}
		end := min(len(options), offset+maxVisible)
		for i := offset; i < end; i++ {
			o := options[i]
			box := p.theme.dim(p.theme.sym.checkOff)
			if selected[i] {
				box = p.theme.green(p.theme.sym.checkOn)
			}
			prefix := "  "
			lbl := o.Label
			if i == cursor {
				prefix = p.theme.cyan(p.theme.sym.pointer) + " "
				lbl = p.theme.bold(o.Label)
			} else if !selected[i] {
				lbl = p.theme.dim(o.Label)
			}
			line := p.rail() + "  " + prefix + box + " " + lbl
			if o.Hint != "" {
				line += " " + p.theme.dim("("+o.Hint+")")
			}
			lines = append(lines, line)
		}
		footer := fmt.Sprintf("%d selected", selectedCount())
		if len(options) > maxVisible {
			footer += fmt.Sprintf(" · showing %d-%d of %d", offset+1, end, len(options))
		}
		lines = append(lines, p.rail()+"  "+p.theme.dim(footer))
		rendered = p.renderFrame(rendered, lines)
	}

	render()
	for {
		ev, rErr := sess.readKey()
		if rErr != nil {
			return nil, rErr
		}
		switch ev.kind {
		case keyCtrlC, keyEsc:
			p.clearFrame(rendered)
			return nil, ErrCancelled
		case keyUp:
			cursor = (cursor - 1 + len(options)) % len(options)
			render()
		case keyDown:
			cursor = (cursor + 1) % len(options)
			render()
		case keySpace:
			selected[cursor] = !selected[cursor]
			render()
		case keyRune:
			switch ev.r {
			case 'k':
				cursor = (cursor - 1 + len(options)) % len(options)
				render()
			case 'j':
				cursor = (cursor + 1) % len(options)
				render()
			case 'a', 'A':
				allSelected := selectedCount() == len(options)
				for i := range selected {
					selected[i] = !allSelected
				}
				render()
			}
		case keyEnter:
			p.clearFrame(rendered)
			var out []Option
			var names []string
			for i, o := range options {
				if selected[i] {
					out = append(out, o)
					names = append(names, o.Label)
				}
			}
			summary := "(none)"
			if len(names) > 0 && len(names) <= 3 {
				summary = strings.Join(names, ", ")
			} else if len(names) > 3 {
				summary = fmt.Sprintf("%d items selected", len(names))
			}
			p.writeLine(p.theme.green(p.theme.sym.done) + "  " + label)
			p.writeLine(p.rail() + "  " + p.theme.dim(summary))
			p.writeLine(p.rail())
			return out, nil
		}
	}
}

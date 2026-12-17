package desktop

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"audiosync/internal/devices"

	"github.com/egoist/mygo/ui"
)

func hRule(c *ui.Context, col ui.Color) {
	ui.Box(c).FillWidth().Height(1).Background(col)
}

func vRule(c *ui.Context, col ui.Color) {
	ui.Box(c).Width(1).FillHeight().Background(col)
}

func row(c *ui.Context) ui.Element {
	return ui.Row(c).FillWidth().AlignItems(ui.Center)
}

func label(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).SingleLine().FontSize(13).TextColor(pal(c).fgStrong)
}

func hint(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).SingleLine().Font(fontMono).FontSize(11).TextColor(pal(c).muted)
}

func faintText(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).SingleLine().Font(fontMono).FontSize(11).TextColor(pal(c).faint)
}

func squircle(c *ui.Context, icon *ui.SVG, size float32, variant string) ui.Element {
	p := pal(c)
	bg, fg, bd := p.bg, p.fgStrong, p.border
	switch variant {
	case "ok":
		bg, fg, bd = p.okSoft, p.ok, ui.Transparent
	case "live":
		bg, fg, bd = p.liveSoft, p.live, ui.Transparent
	case "inverted":
		bg, fg, bd = p.primaryBg, p.primaryFg, ui.Transparent
	}
	iconSize := float32(18)
	if size <= 28 {
		iconSize = 15
	} else if size >= 44 {
		iconSize = 22
	}
	b := ui.Box(c).Size(size, size).Background(bg).Center().Shrink(0)
	if bd != ui.Transparent {
		b.Border(1, bd)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(iconSize, iconSize).TextColor(fg)
	})
	return b
}

func pill(c *ui.Context, text, variant string) ui.Element {
	p := pal(c)
	bg, fg, bd := p.surfaceSubtle, p.muted, p.border
	switch variant {
	case "accent":
		bg, fg = p.surfaceSubtle, p.fgStrong
	case "live":
		bg, fg, bd = p.liveSoft, p.live, ui.Transparent
	case "ok":
		bg, fg, bd = p.okSoft, p.ok, ui.Transparent
	case "warn":
		bg, fg, bd = p.warnSoft, p.warn, ui.Transparent
	case "danger":
		bg, fg, bd = p.dangerSoft, p.danger, ui.Transparent
	}
	b := ui.Row(c).Padding(3, 8).Background(bg).AlignItems(ui.Center).Shrink(0)
	if bd != ui.Transparent {
		b.Border(1, bd)
	}
	b.Children(func() {
		ui.Text(c, text).SingleLine().FontSize(11).Bold().TextColor(fg)
	})
	return b
}

func paneCount(c *ui.Context, text string) ui.Element {
	p := pal(c)
	return ui.Row(c).Height(20).Padding(0, 6).Background(p.surface).Border(1, p.border).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Text(c, text).SingleLine().FontSize(10.5).TextColor(p.faint)
	})
}

func statusDot(c *ui.Context, state string) {
	p := pal(c)
	switch state {
	case "live":
		d := ui.Box(c).Size(8, 8).Background(p.live).Shrink(0)
		if !c.Preferences().ReduceMotion {
			phase := d.Loop("pulse", 1600*time.Millisecond, ui.Bounce(ui.EaseInOut))
			scale := 1 + 0.35*phase
			d.Scale(scale, scale).Opacity(1 - 0.4*phase)
		}
	case "online":
		ui.Box(c).Size(8, 8).Background(p.ok).Shrink(0)
	default:
		ui.Box(c).Size(8, 8).Border(1.5, p.muted).Shrink(0)
	}
}

func progressBar(c *ui.Context, pct float32, variant string) {
	p := pal(c)
	if pct < 0 {
		pct = 0
	} else if pct > 1 {
		pct = 1
	}
	track := ui.Box(c).FillWidth().Height(12).Background(p.surface).Border(1, p.border).Label(fmt.Sprintf("%.0f%%", pct*100))
	animPct := track.AnimateWith("width", pct, 120*time.Millisecond, ui.Linear)

	fillCol := p.fgStrong
	switch variant {
	case "ok":
		fillCol = p.ok
	case "live":
		fillCol = p.live
	case "warn":
		fillCol = p.warn
	}

	track.DrawOver(func(painter *ui.Painter, r ui.Rect) {
		innerX := r.X + 2
		innerY := r.Y + 2
		innerW := r.W - 4
		innerH := r.H - 4
		if innerW <= 0 || innerH <= 0 {
			return
		}
		const cellW, gap = float32(7), float32(2)
		step := cellW + gap
		count := int((innerW + gap) / step)
		if count <= 0 {
			return
		}
		lit := int(animPct*float32(count) + 0.5)
		for i := 0; i < count; i++ {
			col := p.surfaceSubtle
			if i < lit {
				col = fillCol
			}
			painter.Fill(ui.Rect{
				X: innerX + float32(i)*step,
				Y: innerY,
				W: cellW,
				H: innerH,
			}, col, 0)
		}
	})
}

func flatBtn(c *ui.Context, accessibleLabel string, fn func()) ui.Element {
	p := pal(c)
	b := ui.ButtonBase(c).Label(accessibleLabel).FillHeight().OnClick(fn)
	target := ui.Transparent
	if b.Pressed() {
		target = p.surfacePressed
	} else if b.Hovered() {
		target = p.surfaceSubtle
	}
	b.Background(b.AnimateColor("face", target, ui.Animation{Duration: 120 * time.Millisecond}))
	return b
}

type btnVariant uint8

const (
	btnDefault btnVariant = iota
	btnPrimary
	btnSoft
	btnGhost
	btnDanger
	btnFlush
)

func btn(c *ui.Context, text string, variant btnVariant, sm bool, fn func()) ui.Element {
	return btnIcons(c, text, variant, sm, nil, nil, fn)
}

func btnIcons(c *ui.Context, text string, variant btnVariant, sm bool, leadIcon, trailIcon *ui.SVG, fn func()) ui.Element {
	p := pal(c)
	h := float32(32)
	px := float32(13)
	fs := float32(12)
	if sm {
		h = 28
		px = 11
		fs = 11.5
	}

	b := ui.ButtonBase(c).Label(text).Height(h).Padding(0, px).Gap(6).Shrink(0).OnClick(fn)

	var bg, fg, bd ui.Color
	switch variant {
	case btnPrimary:
		bg, fg, bd = p.primaryBg, p.primaryFg, p.primaryBg
		if b.Hovered() {
			b.Opacity(0.88)
		}
	case btnSoft:
		bg, fg, bd = p.surfaceSubtle, p.fgStrong, p.border
		if b.Hovered() {
			bg = p.surfacePressed
			bd = p.borderStrong
		}
	case btnGhost:
		bg, fg, bd = ui.Transparent, p.muted, ui.Transparent
		if b.Hovered() {
			bg = p.surfaceSubtle
			fg = p.fgStrong
		}
	case btnDanger:
		bg, fg, bd = ui.Transparent, p.danger, p.dangerSoft
		if b.Hovered() {
			bg = p.dangerSoft
			bd = p.danger
		}
	case btnFlush:
		bg, fg, bd = p.surface, p.fgStrong, ui.Transparent
		if b.Hovered() {
			bg = p.surfaceSubtle
		}
	default:
		bg, fg, bd = p.surface, p.fgStrong, p.border
		if b.Hovered() {
			bg = p.surfaceSubtle
			bd = p.borderStrong
		}
	}

	if b.Pressed() {
		b.Opacity(0.78)
	}
	b.Background(bg)
	if b.Focused() {
		bd = p.live
	}
	if bd != ui.Transparent {
		if variant == btnDefault || (variant == btnFlush && b.Focused()) {
			b.DrawOver(func(painter *ui.Painter, r ui.Rect) {
				painter.Stroke(r, bd, 0, 1)
			})
		} else {
			b.Border(1, bd)
		}
	}
	b.Children(func() {
		if leadIcon != nil {
			ui.Icon(c, leadIcon).Size(14, 14).TextColor(fg)
		}
		t := ui.Text(c, text).SingleLine().FontSize(fs).TextColor(fg)
		if variant == btnPrimary {
			t.Bold()
		}
		if trailIcon != nil {
			ui.Icon(c, trailIcon).Size(14, 14).TextColor(fg)
		}
	})
	return b
}

func iconBtn(c *ui.Context, icon *ui.SVG, iconSize float32, tooltip string, dark bool, fn func()) ui.Element {
	p := pal(c)
	b := ui.ButtonBase(c).Label(tooltip).Tooltip(tooltip).Size(44, 44).Center().Shrink(0).OnClick(fn)
	fg := p.fgStrong
	if dark {
		fg = p.primaryFg
		b.Background(p.primaryBg)
		if b.Hovered() {
			b.Opacity(0.88)
		}
	} else {
		bg := ui.Transparent
		if b.Pressed() {
			bg = p.surfacePressed
		} else if b.Hovered() {
			bg = p.surfaceSubtle
		}
		b.Background(b.AnimateColor("icon-face", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(iconSize, iconSize).TextColor(fg)
	})
	return b
}

// sharpSwitch renders a 44x26 0px-radius toggle switch matching .toggle-switch.
func sharpSwitch(c *ui.Context, on *bool, accessibleLabel string) ui.Element {
	p := pal(c)
	sw := ui.SwitchBase(c, on).Label(accessibleLabel).Size(44, 26).Shrink(0)
	bg := p.surfaceSubtle
	bd := p.borderStrong
	var knobX float32 = 2
	if *on {
		bg = p.fgStrong
		bd = p.fgStrong
		knobX = 20
	}
	sw.Background(bg).Border(1, bd)
	x := sw.Animate("knob", knobX, 180*time.Millisecond)
	sw.DrawOver(func(painter *ui.Painter, r ui.Rect) {
		painter.Fill(ui.Rect{
			X: r.X + x,
			Y: r.Y + 3,
			W: 20,
			H: 20,
		}, p.bg, 0)
	})
	return sw
}

func switchRow(c *ui.Context, on *bool, title, desc string, isFirst, isLast bool) ui.Element {
	p := pal(c)
	padTop := float32(12)
	padBot := float32(12)
	if isFirst {
		padTop = 0
	}
	if isLast {
		padBot = 0
	}
	r := ui.Row(c.Key(title)).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Padding(padTop, 0, padBot, 0)
	if !isLast {
		r.BorderWidth(0, 0, 1, 0).BorderColor(p.border)
	}
	var sw ui.Element
	r.Children(func() {
		ui.Column(c).Grow(1).Basis(0).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(13).TextColor(p.fgStrong)
			if desc != "" {
				ui.Text(c, desc).Font(fontMono).FontSize(11.5).TextColor(p.muted)
			}
		})
		sw = sharpSwitch(c, on, title)
	})
	return sw
}

func segmented(c *ui.Context, options []string, selected *int, flush bool) ui.Element {
	p := pal(c)
	seg := ui.SegmentedBase(c, selected, len(options))
	if flush {
		seg.Track.Height(40).Background(p.bg).BorderWidth(0, 0, 0, 1).BorderColor(p.navRule)
	} else {
		seg.Track.Background(p.inputBg).Border(1, p.borderStrong).Padding(0).Gap(0)
	}
	seg.Track.Children(func() {
		for i, opt := range options {
			s := seg.Segment(i).Center().Shrink(0)
			if flush {
				s.FillHeight().Padding(0, 13)
				if i < len(options)-1 {
					s.BorderWidth(0, 1, 0, 0).BorderColor(p.border)
				}
			} else {
				s.Height(30).Padding(0, 11)
				if i < len(options)-1 {
					s.BorderWidth(0, 1, 0, 0).BorderColor(p.border)
				}
			}
			active := *selected == i
			fg := p.faint
			if active {
				s.Background(p.primaryBg)
				fg = p.primaryFg
				s.DrawOver(func(painter *ui.Painter, r ui.Rect) {
					if flush {
						painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 2, W: r.W, H: 2}, p.live, 0)
					} else {
						painter.Stroke(r, p.live, 0, 1)
					}
				})
			} else if s.Hovered() {
				s.Background(p.surfaceSubtle)
				fg = p.fgStrong
			}
			s.Children(func() {
				t := ui.Text(c, opt).SingleLine().FontSize(11.5).TextColor(fg)
				if active {
					t.Bold()
				}
			})
		}
	})
	return seg.Track
}

func field(c *ui.Context, lbl, fieldHint string, build func()) {
	p := pal(c)
	ui.Column(c.Key("field:" + lbl)).FillWidth().Gap(5).Children(func() {
		ui.Text(c, lbl).SingleLine().FontSize(11.5).TextColor(p.muted)
		build()
		if fieldHint != "" {
			ui.Text(c, fieldHint).FontSize(12).TextColor(p.muted)
		}
	})
}

func fieldRow(c *ui.Context, left, right func()) {
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Children(left)
		ui.Column(c).Grow(1).Basis(0).Children(right)
	})
}

func styledInput(c *ui.Context, value *string, placeholder string, password bool) ui.Element {
	p := pal(c)
	inp := ui.TextInput(c, value).Height(34).Padding(0, 10).Font(fontMono).Background(p.inputBg)
	bd := p.borderStrong
	if inp.Focused() {
		bd = p.live
	} else if inp.Hovered() {
		bd = p.muted
	}
	inp.Border(1, bd)
	if placeholder != "" {
		inp.Placeholder(placeholder)
	}
	if password {
		inp.Password()
	}
	return inp
}

type numInputState struct {
	text string
	last int
}

func styledNumber(c *ui.Context, value *int, lo, hi int, w float32, onChange func()) {
	p := pal(c)
	wrap := ui.Row(c.Key("numwrap"))
	if w > 0 {
		wrap.Width(w)
	} else {
		wrap.FillWidth()
	}
	st := ui.Local(wrap, "num", func() numInputState {
		return numInputState{text: strconv.Itoa(*value), last: *value}
	})
	wrap.Children(func() {
		inp := ui.TextInput(c, &st.text).FillWidth().Height(34).Padding(0, 10).Font(fontMono).Background(p.inputBg)
		bd := p.borderStrong
		if inp.Focused() {
			bd = p.live
		} else if inp.Hovered() {
			bd = p.muted
		}
		inp.Border(1, bd)
		if *value != st.last && !inp.Focused() {
			st.text = strconv.Itoa(*value)
			st.last = *value
		}
		if inp.Changed() {
			if n, err := strconv.Atoi(strings.TrimSpace(st.text)); err == nil {
				if n < lo {
					n = lo
				} else if n > hi {
					n = hi
				}
				*value = n
				st.last = n
				if onChange != nil {
					onChange()
				}
			}
		}
	})
}

func styledSelectKV(c *ui.Context, selected *string, keys, labels []string) ui.Element {
	p := pal(c)
	sel := ui.SelectBase(c, selected)
	currentLabel := *selected
	for i, k := range keys {
		if k == *selected && i < len(labels) {
			currentLabel = labels[i]
			break
		}
	}
	bg, bd := p.inputBg, p.borderStrong
	if sel.Open() || sel.Trigger.Focused() {
		bd = p.live
	} else if sel.Trigger.Hovered() {
		bg = p.surfaceSubtle
		bd = p.muted
	}
	sel.Trigger.FillWidth().Height(34).Padding(0, 10).Background(bg).Border(1, bd).
		AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		ui.Text(c, currentLabel).SingleLine().FontSize(13).TextColor(p.fgStrong).Grow(1).Basis(0)
		ui.Icon(c, iconChevronDown).Size(14, 14).TextColor(p.muted)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Background(p.surface).Border(1, p.borderStrong).Padding(2)
		for i, k := range keys {
			lbl := k
			if i < len(labels) {
				lbl = labels[i]
			}
			item := sel.Item(k).FillWidth().Height(30).Padding(0, 10).AlignItems(ui.Center)
			fg := p.fgStrong
			if item.Highlighted() {
				item.Background(p.primaryBg)
				fg = p.primaryFg
			}
			item.Children(func() {
				ui.Text(c, lbl).SingleLine().FontSize(12.5).TextColor(fg)
			})
		}
	})
	return sel.Trigger
}

func inputGroup(c *ui.Context, buildInput func(), btnLabel string, disabled bool, onBtn func()) {
	inputGroupIcon(c, buildInput, btnLabel, nil, disabled, onBtn)
}

func inputGroupIcon(c *ui.Context, buildInput func(), btnLabel string, btnIcon *ui.SVG, disabled bool, onBtn func()) {
	p := pal(c)
	ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Grow(1).Basis(0).Children(buildInput)
		b := btnIcons(c, btnLabel, btnFlush, true, btnIcon, nil, onBtn).Height(34).Disabled(disabled)
		bd := p.borderStrong
		if b.Focused() {
			bd = p.live
		} else if b.Hovered() {
			bd = p.muted
		}
		b.DrawOver(func(painter *ui.Painter, r ui.Rect) {
			painter.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, bd, 0)
			painter.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, bd, 0)
			painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, bd, 0)
		})
	})
}

func pageHead(c *ui.Context, title string, onBack func(), actions func()) {
	p := pal(c)
	ui.Row(c).FillWidth().Height(44).Background(p.bg).BorderWidth(0, 0, 1, 0).BorderColor(p.navRule).AlignItems(ui.Stretch).Children(func() {
		iconBtn(c, iconArrowLeft, 18, "Back to Home", false, onBack)
		vRule(c, p.border)
		ui.Row(c).Grow(1).Basis(0).Padding(0, 16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).SingleLine().FontSize(13).Bold().TextColor(p.fgStrong)
		})
		if actions != nil {
			actions()
		}
	})
}

func sectionHead(c *ui.Context, title, count string, right func()) {
	p := pal(c)
	ui.Row(c).FillWidth().Height(36).Background(p.surfaceRaised).BorderWidth(0, 0, 1, 0).BorderColor(p.border).AlignItems(ui.Stretch).Children(func() {
		ui.Row(c).Grow(1).Basis(0).Padding(0, 16).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, title).SingleLine().FontSize(11.5).Bold().TextColor(p.muted)
			if count != "" {
				paneCount(c, count)
			}
		})
		if right != nil {
			right()
		}
	})
}

func emptyPane(c *ui.Context, icon *ui.SVG, title, message, ctaLabel string, onCTA func()) {
	p := pal(c)
	box := ui.Column(c).FillWidth().Grow(1).Basis(0).Center().Padding(28, 20).Gap(8)
	dotGrid(box, p)
	box.Children(func() {
		squircle(c, icon, 34, "")
		if title != "" {
			ui.Text(c, title).FontSize(14).TextColor(p.fgStrong).TextAlign(ui.Center)
		}
		ui.Text(c, message).Font(fontMono).FontSize(11.5).TextColor(p.muted).MaxWidth(340).TextAlign(ui.Center)
		if ctaLabel != "" && onCTA != nil {
			btn(c, ctaLabel, btnPrimary, true, onCTA).Margin(4, 0, 0, 0)
		}
	})
}

func spinner(c *ui.Context, size float32) {
	p := pal(c)
	el := ui.Box(c).Size(size, size).Shrink(0)
	var phase float32
	if !c.Preferences().ReduceMotion {
		phase = el.Loop("spin", 900*time.Millisecond, ui.Linear)
	}
	cells := [8][2]float32{
		{0, 0}, {1, 0}, {2, 0},
		{2, 1}, {2, 2}, {1, 2},
		{0, 2}, {0, 1},
	}
	el.Draw(func(painter *ui.Painter, r ui.Rect) {
		step := r.W / 3
		for i, cell := range cells {
			d := phase*8 - float32(i)
			for d < 0 {
				d += 8
			}
			for d >= 8 {
				d -= 8
			}
			alpha := float32(0.16)
			if c.Preferences().ReduceMotion {
				alpha = 0.55
			} else if d < 4 {
				alpha = 1.0 - (d/4.0)*0.84
			}
			col := ui.RGBA(p.fgStrong.R, p.fgStrong.G, p.fgStrong.B, alpha)
			x0 := r.X + cell[0]*step
			y0 := r.Y + cell[1]*step
			painter.Fill(ui.Rect{
				X: x0,
				Y: y0,
				W: step,
				H: step,
			}, col, 0)
		}
	})
}

func loadingPane(c *ui.Context, message string) {
	p := pal(c)
	box := ui.Column(c).FillWidth().Grow(1).Basis(0).Center().Padding(28, 20).Gap(10)
	dotGrid(box, p)
	box.Children(func() {
		ui.Box(c).Size(34, 34).Background(p.bg).Border(1, p.border).Center().Shrink(0).Children(func() {
			spinner(c, 16)
		})
		ui.Text(c, message).Font(fontMono).FontSize(11.5).TextColor(p.muted).MaxWidth(340).TextAlign(ui.Center)
	})
}

type bandKind uint8

const (
	bandDefault bandKind = iota
	bandSheen
	bandSwitches
	bandKV
)

func dialogBand(c *ui.Context, kind bandKind, isLast bool, fn func()) {
	p := pal(c)
	col := ui.Column(c).FillWidth()
	switch kind {
	case bandSwitches:
		col.Padding(12, 16).Background(p.surface)
	case bandKV:
		col.Padding(12, 16).Gap(6).Background(p.surfaceRaised)
	case bandSheen:
		col.Padding(16).Gap(10)
		surfaceSheen(col, p)
	default:
		col.Padding(16).Gap(14).Background(p.surface)
	}
	if !isLast {
		col.BorderWidth(0, 0, 1, 0).BorderColor(p.border)
	}
	col.Children(fn)
}

func testBanner(c *ui.Context, text, variant string) {
	if text == "" {
		return
	}
	p := pal(c)
	bg, fg := p.bg, p.fgStrong
	switch variant {
	case "ok":
		bg, fg = p.okSoft, p.ok
	case "err":
		bg, fg = p.dangerSoft, p.danger
	}
	ui.Row(c).FillWidth().Padding(11, 16).Background(bg).BorderWidth(1, 0, 0, 0).BorderColor(p.border).Children(func() {
		ui.Text(c, text).Font(fontMono).FontSize(11.5).TextColor(fg).Grow(1).Basis(0).Selectable()
	})
}

type ruleTag struct {
	text      string
	highlight bool
}

type gridRowOpts struct {
	key        string
	index      int
	icon       *ui.SVG
	iconStyle  string
	title      string
	titleRight string
	sub        string
	subColor   ui.Color
	tags       []ruleTag
	action     string
	actionKind btnVariant
	disabled   bool
	onEdit     func()
	onAction   func()
}

func gridRow(c *ui.Context, o gridRowOpts) {
	p := pal(c)
	accessTitle := o.title
	if o.titleRight != "" {
		accessTitle += " → " + o.titleRight
	}
	tooltip := accessTitle
	if o.sub != "" {
		tooltip += " · " + o.sub
	}
	r := ui.Row(c.Key(o.key)).FillWidth().MinHeight(58).AlignItems(ui.Stretch).BorderWidth(0, 0, 1, 0).BorderColor(p.border)
	r.Children(func() {
		mainBtn := ui.ButtonBase(c).Label(accessTitle).Tooltip(tooltip).Grow(1).Basis(0).
			Padding(10, 16).Gap(12).AlignItems(ui.Center).Justify(ui.Start).OnClick(o.onEdit)
		if o.onEdit != nil && mainBtn.Hovered() {
			mainBtn.Background(p.surfaceSubtle)
		} else {
			mainBtn.Background(p.surface)
		}
		mainBtn.Children(func() {
			if o.index > 0 {
				ui.Text(c, fmt.Sprintf("%02d", o.index)).SingleLine().FontSize(11).TextColor(p.live).Width(20)
			}
			squircle(c, o.icon, 32, o.iconStyle)
			ui.Column(c).Grow(1).Basis(0).Gap(4).Clip().Children(func() {
				if o.titleRight != "" {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Clip().Children(func() {
						label(c, o.title)
						ui.Text(c, "→").SingleLine().FontSize(13).TextColor(p.live)
						label(c, o.titleRight)
					})
				} else {
					label(c, o.title)
				}
				if len(o.tags) > 0 {
					ui.Row(c).FillWidth().Gap(5).Wrap().Children(func() {
						for _, tg := range o.tags {
							bd, fg := p.border, p.muted
							if tg.highlight {
								bd = p.live
								fg = p.fgStrong
							}
							ui.Row(c).Padding(2, 6).Background(p.bg).Border(1, bd).AlignItems(ui.Center).Shrink(0).Children(func() {
								ui.Text(c, tg.text).SingleLine().FontSize(10.5).TextColor(fg)
							})
						}
					})
				} else if o.sub != "" {
					sub := hint(c, o.sub)
					if o.subColor != (ui.Color{}) {
						sub.TextColor(o.subColor)
					}
				}
			})
		})
		if o.action != "" {
			vRule(c, p.border)
			act := btn(c, o.action, o.actionKind, true, o.onAction).
				MinWidth(80).FillHeight().Padding(0, 16).Disabled(o.disabled)
			act.BorderWidth(0)
		}
	})
}

func detectedVolumeRow(c *ui.Context, v devices.DetectedVolume, index int, variant string, action func()) {
	p := pal(c)
	title := v.VolumeLabel
	if title == "" {
		title = "Removable drive"
	}
	title = fmt.Sprintf("%s (%s)", title, v.MountPath)
	sub := fmt.Sprintf("%s · %s free of %s", v.BusType, fmtBytes(v.FreeBytes), fmtBytes(v.TotalBytes))

	r := ui.Row(c.Key("vol:"+v.MountPath)).FillWidth().MinHeight(58).AlignItems(ui.Stretch).BorderWidth(0, 0, 1, 0).BorderColor(p.border)
	surfaceSheen(r, p)
	r.Children(func() {
		ui.Row(c).Grow(1).Basis(0).Padding(10, 16).Gap(12).AlignItems(ui.Center).Children(func() {
			if variant == "option" && index > 0 {
				faintText(c, fmt.Sprintf("%02d", index)).Width(20)
			}
			sqSize := float32(34)
			if variant == "option" {
				sqSize = 28
			}
			squircle(c, iconUSB, sqSize, "ok")
			ui.Column(c).Grow(1).Basis(0).Gap(4).Clip().Children(func() {
				label(c, title).Bold()
				hint(c, sub)
				if variant == "option" && v.TotalBytes > 0 {
					progressBar(c, storageUsagePct(v.TotalBytes, v.FreeBytes), "ok")
				}
			})
		})
		if action != nil {
			vRule(c, p.border)
			action()
		}
	})
}

package desktop

import (
	"runtime"

	"github.com/egoist/mygo/ui"
)

type palette struct {
	dark           bool
	bg             ui.Color
	surface        ui.Color
	surfaceRaised  ui.Color
	surfaceSubtle  ui.Color
	surfacePressed ui.Color
	inputBg        ui.Color
	fg             ui.Color
	fgStrong       ui.Color
	muted          ui.Color
	faint          ui.Color
	border         ui.Color
	borderStrong   ui.Color
	navRule        ui.Color
	dot            ui.Color
	sheen          ui.Color
	sheenAngle     float32
	primaryBg      ui.Color
	primaryFg      ui.Color
	ok             ui.Color
	okSoft         ui.Color
	live           ui.Color
	liveSoft       ui.Color
	warn           ui.Color
	warnSoft       ui.Color
	danger         ui.Color
	dangerSoft     ui.Color
}

var (
	lightPalette = palette{
		dark:           false,
		bg:             ui.Hex("#fbfbfb"),
		surface:        ui.Hex("#ffffff"),
		surfaceRaised:  ui.Hex("#f1f1f1"),
		surfaceSubtle:  ui.Hex("#eeeeee"),
		surfacePressed: ui.Hex("#dddddd"),
		inputBg:        ui.Hex("#ffffff"),
		fg:             ui.Hex("#333333"),
		fgStrong:       ui.Hex("#161616"),
		muted:          ui.Hex("#5c5c5c"),
		faint:          ui.Hex("#6b6b6b"),
		border:         ui.RGBA(0, 0, 0, 0.10),
		borderStrong:   ui.RGBA(0, 0, 0, 0.20),
		navRule:        ui.Hex("#e0e0e0"),
		dot:            ui.Hex("#dcdcdc"),
		sheen:          ui.RGBA(0, 0, 0, 0.05),
		sheenAngle:     0,
		primaryBg:      ui.Hex("#161616"),
		primaryFg:      ui.Hex("#fbfbfb"),
		ok:             ui.Hex("#159447"),
		okSoft:         ui.RGBA(21, 148, 71, 0.12),
		live:           ui.Hex("#3b5cf6"),
		liveSoft:       ui.RGBA(59, 92, 246, 0.12),
		warn:           ui.Hex("#c26d0a"),
		warnSoft:       ui.RGBA(194, 109, 10, 0.11),
		danger:         ui.Hex("#b82d35"),
		dangerSoft:     ui.RGBA(184, 45, 53, 0.10),
	}

	darkPalette = palette{
		dark:           true,
		bg:             ui.Hex("#0c0c0c"),
		surface:        ui.Hex("#161616"),
		surfaceRaised:  ui.Hex("#1f1f1f"),
		surfaceSubtle:  ui.Hex("#242424"),
		surfacePressed: ui.Hex("#333333"),
		inputBg:        ui.Hex("#0f0f0f"),
		fg:             ui.Hex("#d8d8d8"),
		fgStrong:       ui.Hex("#fafafa"),
		muted:          ui.Hex("#aeaeae"),
		faint:          ui.Hex("#8f8f8f"),
		border:         ui.RGBA(255, 255, 255, 0.10),
		borderStrong:   ui.RGBA(255, 255, 255, 0.20),
		navRule:        ui.Hex("#2e2e2e"),
		dot:            ui.Hex("#2a2a2a"),
		sheen:          ui.RGBA(255, 255, 255, 0.035),
		sheenAngle:     180,
		primaryBg:      ui.Hex("#fafafa"),
		primaryFg:      ui.Hex("#0c0c0c"),
		ok:             ui.Hex("#6bd586"),
		okSoft:         ui.RGBA(107, 213, 134, 0.14),
		live:           ui.Hex("#6b8fff"),
		liveSoft:       ui.RGBA(107, 143, 255, 0.16),
		warn:           ui.Hex("#f0b429"),
		warnSoft:       ui.RGBA(240, 180, 41, 0.15),
		danger:         ui.Hex("#e05252"),
		dangerSoft:     ui.RGBA(224, 82, 82, 0.15),
	}
)

func pal(c *ui.Context) palette {
	if c.Theme().Dark {
		return darkPalette
	}
	return lightPalette
}

func makeTheme(dark bool) *ui.Theme {
	p := lightPalette
	t := ui.LightTheme()
	if dark {
		p = darkPalette
		t = ui.DarkTheme()
	}
	t.Background = p.bg
	t.Surface = p.surface
	t.SurfaceHover = p.surfaceSubtle
	t.SurfacePressed = p.surfacePressed
	t.Text = p.fgStrong
	t.TextMuted = p.muted
	t.Border = p.borderStrong
	t.Focus = p.live
	t.Danger = p.danger
	t.Success = p.ok
	t.Radius = 0
	t.FontSize = 14
	t.Font = map[string]string{
		"windows": "Cascadia Mono",
		"darwin":  "Menlo",
		"linux":   "DejaVu Sans Mono",
	}[runtime.GOOS]
	t.Accent = p.primaryBg
	t.AccentText = p.primaryFg
	t.AccentHover = p.muted
	t.AccentPressed = p.fgStrong
	thumbAlpha := uint8(0)
	if dark {
		thumbAlpha = 255
	}
	t.ScrollbarStyle = ui.ScrollbarStyle{
		TrackWidth: 6,
		ThumbWidth: 6,
		Square:     true,
		Flush:      true,
		MinLength:  24,
		Track:      ui.Transparent,
		Thumb:      ui.RGBA(thumbAlpha, thumbAlpha, thumbAlpha, 0.18),
		Hover:      ui.RGBA(thumbAlpha, thumbAlpha, thumbAlpha, 0.34),
		Active:     ui.RGBA(thumbAlpha, thumbAlpha, thumbAlpha, 0.50),
	}
	return t
}

func fontScale(size string) float32 {
	switch size {
	case "small":
		return 12.5 / 14.0
	case "large":
		return 15.5 / 14.0
	case "xlarge":
		return 17.0 / 14.0
	default:
		return 1.0
	}
}

func surfaceSheen(e ui.Element, p palette) ui.Element {
	return e.Draw(func(painter *ui.Painter, r ui.Rect) {
		painter.Fill(r, p.surface, 0)
		from, to := p.sheen, ui.Transparent
		if p.sheenAngle == 0 {
			from, to = ui.Transparent, p.sheen
		}
		painter.FillGradient(r, ui.LinearGradient{
			From:  from,
			To:    to,
			Angle: 180,
		}, 0)
	})
}

func dotGrid(e ui.Element, p palette) ui.Element {
	return e.Draw(func(painter *ui.Painter, r ui.Rect) {
		painter.Fill(r, p.bg, 0)
		const step = 6
		for y := r.Y + 3; y < r.Y+r.H; y += step {
			for x := r.X + 3; x < r.X+r.W; x += step {
				painter.Fill(ui.Rect{X: x, Y: y, W: 1.5, H: 1.5}, p.dot, 0.75)
			}
		}
	})
}

package desktop

import (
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
		bg:             ui.Hex("#f3f3ef"),
		surface:        ui.Hex("#ffffff"),
		surfaceRaised:  ui.Hex("#ebebe5"),
		surfaceSubtle:  ui.Hex("#e5e5df"),
		surfacePressed: ui.Hex("#d8d8d0"),
		inputBg:        ui.Hex("#ffffff"),
		fg:             ui.Hex("#262624"),
		fgStrong:       ui.Hex("#0e0e0e"),
		muted:          ui.Hex("#585852"),
		faint:          ui.Hex("#74746e"),
		border:         ui.RGBA(14, 14, 14, 0.14),
		borderStrong:   ui.RGBA(14, 14, 14, 0.26),
		navRule:        ui.RGBA(14, 14, 14, 0.18),
		dot:            ui.RGBA(14, 14, 14, 0.14),
		sheen:          ui.RGBA(14, 14, 14, 0.03),
		sheenAngle:     0,
		primaryBg:      ui.Hex("#0e0e0e"),
		primaryFg:      ui.Hex("#f3f3ef"),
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
		bg:             ui.Hex("#0e0e0e"),
		surface:        ui.Hex("#161616"),
		surfaceRaised:  ui.Hex("#1c1c1c"),
		surfaceSubtle:  ui.Hex("#242424"),
		surfacePressed: ui.Hex("#303030"),
		inputBg:        ui.Hex("#101010"),
		fg:             ui.Hex("#dcdcd6"),
		fgStrong:       ui.Hex("#ffffff"),
		muted:          ui.Hex("#a6a6a0"),
		faint:          ui.Hex("#84847e"),
		border:         ui.RGBA(255, 255, 255, 0.13),
		borderStrong:   ui.RGBA(255, 255, 255, 0.24),
		navRule:        ui.RGBA(255, 255, 255, 0.16),
		dot:            ui.RGBA(255, 255, 255, 0.12),
		sheen:          ui.RGBA(255, 255, 255, 0.025),
		sheenAngle:     180,
		primaryBg:      ui.Hex("#ffffff"),
		primaryFg:      ui.Hex("#0e0e0e"),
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
	t.FontSize = 13.5
	t.Font = fontPixel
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

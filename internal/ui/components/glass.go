package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
	"musicgo/internal/ui/theme"
)

// HeaderHeight is the height of the app header row, in DIPs.
const HeaderHeight = float32(72)

// PlayerBarHeight is the height of the player bar, in DIPs. The compact
// bar, over a window narrower than the page breakpoint, is taller.
func PlayerBarHeight() float32 {
	if PageWidth() < 836 {
		return 96
	}
	return 84
}

// ChromeTop is the space a page keeps above its content: the glass header
// plus the page's own margin. The content scrolls beneath the header, so
// this padding travels with it instead of clipping the viewport.
func ChromeTop() float32 { return HeaderHeight + 24 }

// ChromeBottom is the space a page keeps below its content: the glass
// player bar plus the page's own margin.
func ChromeBottom() float32 { return PlayerBarHeight() + 32 }

// glassFrag is the frosted-glass base: the blurred backdrop, unchanged.
// The surface tint is painted over it in Go, so the themes stay defined
// in one place.
const glassFrag = `package main

func Fragment(dst vec4, pos vec2) vec4 {
	return backdropSample(pos)
}`

var glassShader = shader.MustCompile(glassFrag)

// DrawGlass paints a frosted-glass surface over r with a subtle bottom hairline
// for the top header bar.
func DrawGlass(p *ui.Painter, r ui.Rect, th *theme.Theme, tint s.Color) {
	glassShader.Draw(p, r, shader.Options{BackdropBlur: 40})
	alpha := float32(0.72)
	if !th.IsDark() {
		alpha = 0.80
	}
	p.Fill(r, tint.Alpha(alpha), 0)
	if th.IsDark() {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, s.RGBA(255, 255, 255, 0.06), 0)
	} else {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, s.RGBA(16, 16, 18, 0.07), 0)
	}
}

// DrawGlassTop paints the docked bottom player bar with a crisp 1px top hairline.
func DrawGlassTop(p *ui.Painter, r ui.Rect, th *theme.Theme, tint s.Color) {
	glassShader.Draw(p, r, shader.Options{BackdropBlur: 36})
	alpha := float32(0.88)
	if !th.IsDark() {
		alpha = 0.92
	}
	p.Fill(r, tint.Alpha(alpha), 0)
	if th.IsDark() {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, s.RGBA(255, 255, 255, 0.08), 0)
	} else {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, s.RGBA(16, 16, 18, 0.08), 0)
	}
}

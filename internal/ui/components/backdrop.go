package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/ui/theme"
)

// DrawArtworkBackdrop paints the cover aura behind the open hero: blurred
// cover art (or a warm rose-amber glow when artwork is absent) veiled into
// the page background, so color appears to come from the artwork itself and
// the hero needs no card box or border.
func DrawArtworkBackdrop(p *ui.Painter, r ui.Rect, th *theme.Theme, bitmap *ui.Bitmap, radius float32) {
	draw := func() {
		p.Fill(r, th.PanelBg, 0)
		if bitmap != nil {
			p.Image(bitmap, ui.Rect{X: r.X - 72, Y: r.Y - 72, W: r.W + 144, H: r.H + 144}, ui.Cover)
			// Apple Music style full-page accent: the artwork tint is
			// strongest at the top and fades completely into the page
			// background at the bottom edge, so the header and the list
			// below it read as one surface instead of a floating card.
			if th.IsDark() {
				p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: th.PanelBg.Alpha(0.18), At: 0},
					{Color: th.PanelBg.Alpha(0.52), At: 0.55},
					{Color: th.PanelBg.Alpha(0.88), At: 0.85},
					{Color: th.PanelBg.Alpha(1), At: 1},
				}}, 0)
			} else {
				p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
					{Color: th.PanelBg.Alpha(0.30), At: 0},
					{Color: th.PanelBg.Alpha(0.62), At: 0.55},
					{Color: th.PanelBg.Alpha(0.90), At: 0.85},
					{Color: th.PanelBg.Alpha(1), At: 1},
				}}, 0)
			}
		} else {
			rose := th.AuraRose
			amber := th.AuraAmber
			if rose.A == 0 {
				rose = s.Hex("#E64468")
			}
			if amber.A == 0 {
				amber = s.Hex("#E66121")
			}
			alphaA, alphaB := float32(0.14), float32(0.10)
			if !th.IsDark() {
				alphaA, alphaB = 0.08, 0.05
			}
			p.FillGradient(r, ui.LinearGradient{Angle: 120, Stops: []ui.GradientStop{
				{Color: rose.Alpha(alphaA), At: 0},
				{Color: th.PanelBg.Alpha(0.0), At: 0.55},
				{Color: amber.Alpha(alphaB), At: 1},
			}}, 0)
		}
	}
	// Always clip: the artwork rect is expanded past r for blur bleed,
	// and without a clip the un-veiled spill paints over whatever sits
	// below the hero (tabs and the first song row).
	p.Clip(r, radius, draw)
}

// Solid surfaces preserve the monochrome palette independently of desktop blur.
func SidebarSurface(th *theme.Theme) s.Color { return opaque(th.SidebarBg) }
func ContentSurface(th *theme.Theme) s.Color { return opaque(th.PanelBg) }
func HeaderSurface(th *theme.Theme) s.Color  { return opaque(th.HeaderBg) }
func PlaybarSurface(th *theme.Theme) s.Color { return opaque(th.PlayBarBg) }
func opaque(color s.Color) s.Color           { return s.RGBA(color.R, color.G, color.B, 1) }

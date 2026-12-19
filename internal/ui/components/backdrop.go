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
			p.Image(bitmap, ui.Rect{X: r.X - 144, Y: r.Y - 144, W: r.W + 288, H: r.H + 288}, ui.Cover)
			if th.IsDark() {
				p.FillGradient(r, ui.LinearGradient{Angle: 125, Stops: []ui.GradientStop{
					{Color: th.PanelBg.Alpha(0.80), At: 0},
					{Color: th.PanelBg.Alpha(0.93), At: 1},
				}}, 0)
			} else {
				p.FillGradient(r, ui.LinearGradient{Angle: 125, Stops: []ui.GradientStop{
					{Color: th.PanelBg.Alpha(0.87), At: 0},
					{Color: th.PanelBg.Alpha(0.95), At: 1},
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
	if radius > 0 {
		p.Clip(r, radius, draw)
	} else {
		draw()
	}
}

// Solid surfaces preserve the monochrome palette independently of desktop blur.
func SidebarSurface(th *theme.Theme) s.Color { return opaque(th.SidebarBg) }
func ContentSurface(th *theme.Theme) s.Color { return opaque(th.PanelBg) }
func HeaderSurface(th *theme.Theme) s.Color  { return opaque(th.HeaderBg) }
func PlaybarSurface(th *theme.Theme) s.Color { return opaque(th.PlayBarBg) }
func opaque(color s.Color) s.Color           { return s.RGBA(color.R, color.G, color.B, 1) }

package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/ui/anim"
	"musicgo/internal/ui/components"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

// One stable artwork travels above both pages. Its layout and image size
// stay fixed: the compositor moves/scales it instead of relaying out a
// matched-geometry cover at every intermediate size.
func (app *App) renderTravellingArtwork(th *theme.Theme, smallOnly bool) {
	c := ui.Current()
	sizeReader := c.Size()

	destMemo := ui.NewMemo(func() ui.Rect {
		sz := sizeReader.Get()
		return components.LyricCoverBounds(sz.Width, sz.Height)
	})

	poseFn := func() s.Transform {
		sz := sizeReader.Get()
		dest := destMemo.Get()
		if smallOnly || !app.ShowFullScreenLyric.Get() {
			// Player bar is barH tall (84 wide, 96 compact): 10-DIP seek track,
			// then a centered 44-DIP artwork inside the remaining (barH - 10) DIPs.
			coverY := sz.Height - (components.PlayerBarHeight()+34)/2
			if dest.W <= 0 {
				return s.Transform{X: 20, Y: coverY, Scale: 1, OriginX: s.Frac(0), OriginY: s.Frac(0)}
			}
			return s.Transform{X: 20, Y: coverY, Scale: 44 / dest.W, OriginX: s.Frac(0), OriginY: s.Frac(0)}
		}
		_ = app.playStateVer.Get()
		scale := components.LyricCoverScale(app.Player)
		return s.Transform{
			X:       dest.X + dest.W*(1-scale)/2,
			Y:       dest.Y + dest.H*(1-scale)/2,
			Scale:   scale,
			OriginX: s.Frac(0),
			OriginY: s.Frac(0),
		}
	}

	cover := ui.ButtonBase().Key("travelling_artwork").Group().
		Label(func() string {
			if smallOnly || !app.ShowFullScreenLyric.Get() {
				return "展开播放详情"
			}
			return "歌词封面"
		}).
		Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0),
			s.Dynamic(func() s.Attr {
				dest := destMemo.Get()
				attrs := []s.Attr{s.Width(dest.W), s.Height(dest.H)}
				if !app.ShowFullScreenLyric.Get() {
					attrs = append(attrs, s.Cursor(s.CursorPointer))
				}
				return s.Of(attrs...)
			}),
			s.Pose(poseFn),
			ui.Animate(&ui.Transition{Animation: anim.Immersive, Pose: true}),
		).
		OnClick(func() {
			if !app.ShowFullScreenLyric.Peek() {
				app.ShowFullScreenLyric.Set(true)
			}
		})

	cover.Children(func() {
		app.renderArtworkCard(th, destMemo)
		ui.Show(func() bool { return !app.ShowFullScreenLyric.Get() }, func() {
			ui.Box().Key("expand_hint").Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill),
				s.Radius(components.LyricCoverRadius), s.Background(s.RGBA(80, 80, 80, 0.8)),
				s.Align(s.Center), s.Justify(s.Center),
				s.Opacity(0),
				s.GroupHover(s.Opacity(1)),
				s.Dynamic(func() s.Attr {
					if cover.FocusVisible() {
						return s.Opacity(1)
					}
					return s.Attr{}
				}),
			).PassThrough(true).Children(func() {
				ui.Icon(icons.ChevronDown).Style(
					s.Rotate(180),
					s.TextColor(s.Hex("#ffffff")),
					s.Dynamic(func() s.Attr {
						arrowSize := destMemo.Get().W * 26 / 44
						return s.Of(s.Width(arrowSize), s.Height(arrowSize))
					}),
				)
			})
		})
	})
}

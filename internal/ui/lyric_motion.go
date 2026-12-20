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

	// The container transform's shared progress (0 = capsule,
	// 1 = lyric page), created in View and also driving the expanding
	// container and the staged fades, so cover and container move as
	// one object. The cover only translates and scales uniformly —
	// no squash & stretch.
	progress := app.lyricExpand
	if progress == nil {
		progress = ui.NewAnimated(0, anim.Immersive)
		if !smallOnly && app.ShowFullScreenLyric.Peek() {
			progress.Jump(1)
		}
		ui.Watch(func() bool {
			return !smallOnly && app.ShowFullScreenLyric.Get()
		}, func(open, _ bool) {
			if open {
				progress.Animate(1, anim.Immersive)
			} else {
				progress.Animate(0, anim.ImmersiveClose)
			}
		})
	}

	// Pausing shrinks the landed cover to 88%; keep that on its own
	// gentle spring so the live pose does not snap.
	landedScale := ui.AnimateTo(func() float32 {
		_ = app.playStateVer.Get()
		return components.LyricCoverScale(app.Player)
	}, anim.Lyric)

	poseFn := func() s.Transform {
		sz := sizeReader.Get()
		dest := destMemo.Get()
		origin := components.PlayerCoverOrigin(sz.Width, sz.Height)
		if dest.W <= 0 {
			return s.Transform{X: origin.X, Y: origin.Y, Scale: 1, OriginX: s.Frac(0), OriginY: s.Frac(0)}
		}
		largeScale := landedScale.Get()
		small := s.Transform{X: origin.X, Y: origin.Y, Scale: components.PlayerCoverSize / dest.W}
		large := s.Transform{
			X:     dest.X + dest.W*(1-largeScale)/2,
			Y:     dest.Y + dest.H*(1-largeScale)/2,
			Scale: largeScale,
		}
		t := progress.Get()
		if smallOnly {
			t = 0
		}
		lerp := func(a, b float32) float32 { return a + (b-a)*t }
		return s.Transform{
			X: lerp(small.X, large.X), Y: lerp(small.Y, large.Y),
			Scale:   lerp(small.Scale, large.Scale),
			OriginX: s.Frac(0), OriginY: s.Frac(0),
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
			ui.LivePose(poseFn),
		).
		OnClick(func() {
			if !app.ShowFullScreenLyric.Peek() {
				app.ShowFullScreenLyric.Set(true)
			}
		})

	cover.Children(func() {
		// Press feedback lives on an inner wrapper so it never fights the
		// travelling pose: a slight 0.98 dip under the pointer.
		ui.Box().Key("artwork_press").Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill),
			s.GroupPressed(s.Scale(0.98)),
			ui.Animate(&ui.Transition{Animation: anim.CoverPress, Pose: true}),
		).Children(func() {
			app.renderArtworkCard(th, destMemo)
		})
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

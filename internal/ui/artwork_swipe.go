package ui

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/plugin"
	"musicgo/internal/ui/anim"
	"musicgo/internal/ui/components"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

const artworkSwipeDuration = 340 * time.Millisecond

// Pointer and animation state belong to the UI thread.
type artworkSwipeState struct {
	offset       *ui.Signal[ui.Point]
	shown        *ui.Signal[ui.Point]
	dragging     *ui.Signal[bool]
	swiping      *ui.Signal[bool]
	progress     *ui.Signal[float32]
	from         float32
	direction    float32
	previewScale float32
	outgoing     *ui.Bitmap
}

func (st *artworkSwipeState) ensure() {
	if st.offset == nil {
		st.offset = ui.NewSignal(ui.Point{})
	}
	if st.shown == nil {
		st.shown = ui.NewSignal(ui.Point{})
	}
	if st.dragging == nil {
		st.dragging = ui.NewSignal(false)
	}
	if st.swiping == nil {
		st.swiping = ui.NewSignal(false)
	}
	if st.progress == nil {
		st.progress = ui.NewSignal(float32(1))
	}
}

func (app *App) renderArtworkCard(th *theme.Theme, destMemo *ui.Memo[ui.Rect]) {
	c := ui.Current()
	st := &app.artworkSwipe
	st.ensure()

	paint := func(card ui.Element, getArt func() *ui.Bitmap) {
		card.Cache().Style(
			s.Radius(components.LyricCoverRadius), s.Background(th.CardBg),
			s.Shadow(s.BoxShadow{X: 0, Y: 20, Blur: 60, Color: s.RGBA(0, 0, 0, 0.16)}),
			s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Show(func() bool { return getArt() != nil }, func() {
				ui.Image(func() ui.ImageSource {
					if bm := getArt(); bm != nil {
						return bm
					}
					return nil
				}).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(components.LyricCoverRadius))
			}, func() {
				ui.Icon(icons.Album).Style(s.Width(80), s.Height(80), s.TextColor(th.TextSub))
			})
		})
	}

	currentArt := func() *ui.Bitmap {
		_ = app.songVer.Get()
		song := app.Player.CurrentSong()
		if song == nil || song.Artwork == "" {
			return nil
		}
		return app.Images.Get(song.Artwork)
	}

	// Reset swipe state when closing lyric mode or resizing.
	ui.Watch(func() bool { return app.ShowFullScreenLyric.Get() }, func(open, _ bool) {
		if !open {
			st.offset.Set(ui.Point{})
			st.shown.Set(ui.Point{})
			st.swiping.Set(false)
			st.outgoing = nil
		}
	})

	// Animated swipe-out transition after a committed track switch.
	ui.Show(st.swiping, func() {
		paint(ui.Box().Key("artwork_incoming").Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill),
			ui.LivePose(func() s.Transform {
				p := st.progress.Get()
				ease := 1 - float32(math.Pow(float64(1-p), 3))
				sc := st.previewScale + (1-st.previewScale)*ease
				return s.Transform{Scale: sc}
			}),
		), currentArt)

		outgoing := st.outgoing
		paint(ui.Box().Key("artwork_outgoing").Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill),
			ui.LiveOpacity(func() float32 {
				p := st.progress.Get()
				ease := 1 - float32(math.Pow(float64(1-p), 3))
				return 1 - ease*ease
			}),
			ui.LivePose(func() s.Transform {
				p := st.progress.Get()
				size := max(float32(1), destMemo.Get().W)
				ease := 1 - float32(math.Pow(float64(1-p), 3))
				x := st.from + (st.direction*size*1.15-st.from)*ease
				return s.Transform{X: x, Rotate: max(-8, min(x/size*7, 8))}
			}),
		), func() *ui.Bitmap { return outgoing })
	}, func() {
		canSwipe := func() bool {
			_ = app.songVer.Get()
			return app.ShowFullScreenLyric.Get() && app.Player.CurrentSong() != nil && !app.lyricMoving.Get()
		}

		// Preview card revealed underneath while dragging horizontally.
		ui.Show(func() bool {
			return canSwipe() && absArtworkOffset(st.shown.Get().X) > 0.01
		}, func() {
			previewSong := func() *plugin.MusicItem {
				_ = app.songVer.Get()
				if st.shown.Get().X < 0 {
					return app.Player.PreviousSongPreview()
				}
				return app.Player.NextSongPreview()
			}
			preview := ui.Box().Key("artwork_preview").PassThrough(true).Style(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill),
				ui.LivePose(func() s.Transform {
					size := max(float32(1), destMemo.Get().W)
					sc := 0.94 + 0.06*min(absArtworkOffset(st.shown.Get().X)/(size*0.9), 1)
					return s.Transform{Scale: sc}
				}),
			)
			paint(preview, func() *ui.Bitmap {
				item := previewSong()
				if item == nil || item.Artwork == "" {
					return nil
				}
				return app.Images.Get(item.Artwork)
			})
		})

		// Interactive foreground card
		ui.DynamicOn(canSwipe, func(interactive bool) {
			card := ui.Box().Key("artwork_card").Style(
				s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(s.Fill), s.Height(s.Fill),
			)
			if interactive {
				// Preload adjacent artworks quietly.
				for _, item := range []*plugin.MusicItem{app.Player.PreviousSongPreview(), app.Player.NextSongPreview()} {
					if item != nil && item.Artwork != "" {
						app.Images.Peek(item.Artwork)
					}
				}
				size := max(float32(1), destMemo.Peek().W)
				card.Style(
					s.Dynamic(func() s.Attr {
						if st.dragging.Get() {
							return s.Cursor(s.CursorGrabbing)
						}
						return s.Cursor(s.CursorGrab)
					}),
					ui.LivePose(func() s.Transform {
						sz := max(float32(1), destMemo.Get().W)
						x := st.shown.Get().X
						return s.Transform{Rotate: max(-8, min(x/sz*7, 8))}
					}),
				).Draggable(st.offset, ui.DraggableOptions{
					Axis:      s.Horizontal,
					Bounds:    &ui.Rect{X: -size * 0.9, W: size * 1.8},
					Rigid:     true,
					Animation: anim.Normal,
					Dragging:  st.dragging,
					Shown:     st.shown,
					Snap:      func(ui.Point) ui.Point { return ui.Point{} },
					OnDragEnd: func(vel ui.Point) {
						sz := max(float32(1), destMemo.Peek().W)
						distance := st.shown.Peek().X
						projected := distance + vel.X*0.18
						if absArtworkOffset(distance) >= sz*0.22 ||
							(absArtworkOffset(distance) >= 24 && absArtworkOffset(projected) >= sz*0.4 && distance*projected > 0) {
							prevSong := app.Player.CurrentSong()
							var prevKey string
							var prevBM *ui.Bitmap
							if prevSong != nil {
								prevKey = string(prevSong.Key())
								if prevSong.Artwork != "" {
									prevBM = app.Images.Peek(prevSong.Artwork)
								}
							}
							if distance < 0 {
								app.Player.Prev()
							} else {
								app.Player.Next()
							}
							cur := app.Player.CurrentSong()
							st.offset.Set(ui.Point{})
							st.shown.Set(ui.Point{})
							if cur != nil && string(cur.Key()) != prevKey && !c.Preferences().ReduceMotion {
								st.from = distance
								st.outgoing = prevBM
								st.previewScale = 0.94 + 0.06*min(absArtworkOffset(distance)/(sz*0.9), 1)
								st.direction = 1
								if distance < 0 {
									st.direction = -1
								}
								st.progress.Set(0)
								st.swiping.Set(true)
								started := c.Now()
								ui.OnFrame(func(f ui.Frame) bool {
									p := min(float32(f.Now.Sub(started))/float32(artworkSwipeDuration), 1)
									st.progress.Set(p)
									if p >= 1 {
										st.swiping.Set(false)
										st.outgoing = nil
										return false
									}
									return true
								})
							}
						}
					},
				})
			}
			paint(card, currentArt)
		})
	})
}

func absArtworkOffset(x float32) float32 {
	return max(x, -x)
}

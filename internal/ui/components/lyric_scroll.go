package components

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/lyric"
	"musicgo/internal/player"
	"musicgo/internal/ui/anim"
)

func renderScrollableLyrics(
	eng *player.Engine,
	parsed *lyric.ParsedLyric,
	playback *PlayerBarState,
	sigs PlaybackSignals,
	lyricTick *ui.Signal[uint64],
) {
	c := ui.Current()
	const fontSize = 28
	ivory := s.Hex("#F7F4EF")

	pane := ui.Box().Key(parsed).Label("同步歌词").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip))
	if parsed == nil || len(parsed.Lines) == 0 {
		pane.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text("纯音乐，请欣赏").Style(s.FontSize(22), s.FontWeight(s.Medium), s.TextColor(ivory.Alpha(0.42)))
			})
		})
		return
	}

	scrollState := ui.NewScrollState()
	browsing := ui.NewSignal(false)
	var resumeCancel func()
	ui.OnCleanup(func() {
		if resumeCancel != nil {
			resumeCancel()
		}
	})
	markBrowsing := func() {
		browsing.Set(true)
		if resumeCancel != nil {
			resumeCancel()
		}
		resumeCancel = c.After(6*time.Second, func() {
			browsing.Set(false)
		})
	}

	// Cancel browsing whenever the user seeks.
	if playback != nil && playback.SeekRevision != nil {
		ui.Watch(playback.SeekRevision.Get, func(rev, prev uint64) {
			if rev != prev {
				if resumeCancel != nil {
					resumeCancel()
					resumeCancel = nil
				}
				browsing.Set(false)
			}
		})
	}

	currentPos := func() float64 {
		_ = lyricTick.Get()
		if sigs.PlaybackVer != nil {
			_ = sigs.PlaybackVer.Get()
		}
		if playback != nil {
			return playback.Position(eng)
		}
		return eng.Position()
	}

	activeIdx := ui.NewMemo(func() int {
		return parsed.FindCurrentIndex(currentPos())
	})

	rowEls := make([]ui.Element, len(parsed.Lines))
	initialized := false

	pane.Children(func() {
		scroll := ui.ScrollView().Scrollbars(false).Key("lines").
			Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, 8, 0, 0)).
			TrackScroll(scrollState)
		scrollSize := scroll.Size()

		scroll.OnScroll(func(ev ui.ScrollEvent) bool {
			if ev.DX != 0 || ev.DY != 0 {
				markBrowsing()
			}
			return false
		})
		scroll.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress {
				markBrowsing()
			}
		})

		scroll.Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				// Keep the active line at 30% of the viewport, including both ends.
				ui.Box().Style(s.NoShrink(true), s.Height(func() s.Length {
					return s.Px(max(0, scrollSize.Get().Height*0.3))
				}))
				for i, line := range parsed.Lines {
					i, line := i, line
					isActive := ui.NewMemo(func() bool { return activeIdx.Get() == i })

					row := ui.ButtonBase().Key(i).Label(fmt.Sprintf("歌词跳转_%d", i)).
						Ref(&rowEls[i]).
						Style(
							s.Direction(s.Vertical), s.Width(s.Fill), s.NoShrink(true),
							s.Padding(10, 12), s.Gap(6), s.Align(s.Start), s.Radius(12), s.Cursor(s.CursorPointer),
							s.Origin(0, 0.5),
							s.Hover(s.Background(ivory.Alpha(0.06))),
							s.FocusVisible(s.Background(ivory.Alpha(0.06))),
							ui.Animate(&ui.Transition{Animation: anim.Lyric, Pose: true, Colors: true}),
							s.Dynamic(func() s.Attr {
								if isActive.Get() {
									return s.Scale(1)
								}
								return s.Scale(0.94)
							}),
						).FocusRing(false)

					row.Children(func() {
						// Entrance stagger: lines near the active one rise
						// first, the rest follow in a soft cascade, in
						// rhythm with the cover landing beside them.
						dist := i - activeIdx.Peek()
						if dist < 0 {
							dist = -dist
						}
						enterDelay := time.Duration(min(dist, 5)) * 34 * time.Millisecond
						ui.Column().Style(
							s.Width(s.Fill), s.Align(s.Start), s.Gap(6),
							ui.Animate(&ui.Transition{Animation: ui.Animation{
								Spring: ui.SpringOptions{Duration: 620 * time.Millisecond, Bounce: 0.18},
								Delay:  enterDelay,
							}, Opacity: true, Pose: true}),
							s.Enter(s.Y(20), s.Opacity(0)),
							s.Dynamic(func() s.Attr {
								if isActive.Get() {
									return s.Of(s.Opacity(1), s.Hover(s.Opacity(1)))
								}
								return s.Of(s.Opacity(0.28), s.Hover(s.Opacity(0.55)))
							}),
						).Children(func() {
							textStyle := s.Of(s.Width(s.Fill), s.TextAlign(s.Start), s.FontSize(fontSize), s.FontWeight(s.Semibold), s.LineHeight(1.32), s.LetterSpacing(-0.3), s.TextColor(ivory))
							if len(line.Words) > 0 {
								ui.Show(isActive, func() {
									ui.Spans(func() []ui.Span {
										pos := currentPos()
										spans := make([]ui.Span, len(line.Words))
										for j, word := range line.Words {
											spans[j] = ui.Span{Text: word.Text, Style: s.TextColor(ivory.Alpha(0.36 + 0.64*word.Progress(pos)))}
										}
										return spans
									}).Label(line.Text).Style(textStyle)
								}, func() {
									ui.Text(line.Text).Style(textStyle)
								})
							} else {
								ui.Text(line.Text).Style(textStyle)
							}
							if line.Translation != "" {
								ui.Text(line.Translation).Style(s.Width(s.Fill), s.TextAlign(s.Start), s.FontSize(15), s.FontWeight(s.Regular), s.TextColor(ivory.Alpha(0.54)))
							}
						})
					})

					row.OnClick(func() {
						if playback != nil {
							playback.SeekPending.Set(false)
							playback.SeekDragging.Set(false)
							playback.SeekRevision.Set(playback.SeekRevision.Peek() + 1)
						}
						eng.Seek(float64(line.TimeMs) / 1000)
						if resumeCancel != nil {
							resumeCancel()
							resumeCancel = nil
						}
						browsing.Set(false)
					})
				}
				ui.Box().Style(s.NoShrink(true), s.Height(func() s.Length {
					return s.Px(max(0, scrollSize.Get().Height*0.7))
				}))
			})
		})

		// Auto-scroll to the active lyric line whenever it changes or the viewport resizes.
		ui.Effect(func() {
			idx := activeIdx.Get()
			sz := scrollSize.Get()
			isBrowsing := browsing.Get()
			if playback != nil && playback.SeekRevision != nil {
				_ = playback.SeekRevision.Get()
			}
			if isBrowsing || sz.Height <= 0 || idx < 0 || idx >= len(rowEls) {
				return
			}
			active := rowEls[idx]
			if !active.Valid() {
				return
			}
			scrollNow := func() {
				if !active.Valid() || !scroll.Valid() {
					return
				}
				box := scroll.LayoutBounds()
				lineBounds := active.LayoutBounds()
				if box.H <= 0 || lineBounds.H <= 0 {
					return
				}
				target := min(scrollState.MaxY(), max(0, lineBounds.Y-box.Y-box.H*0.3+scrollState.Y()))
				if !initialized || c.Preferences().ReduceMotion || (playback != nil && playback.SeekPending.Peek()) {
					scrollState.ScrollTo(0, target)
				} else {
					scrollState.ScrollTo(0, target, anim.LyricScroll)
				}
				initialized = true
			}
			// Defer one tick after initial layout so spacer heights are applied.
			if !initialized {
				c.After(16*time.Millisecond, scrollNow)
			} else {
				scrollNow()
			}
		})
	})
}

// LyricCoverScale keeps the paused artwork at 88% of its playing size.
// Loading retains the full size so buffering does not pulse the cover.
func LyricCoverScale(eng *player.Engine) float32 {
	if eng.State() == player.StatePaused {
		return 0.88
	}
	return 1
}

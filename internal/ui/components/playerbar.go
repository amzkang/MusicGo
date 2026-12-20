package components

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/player"
	"musicgo/internal/plugin"
	"musicgo/internal/store"
	"musicgo/internal/ui/anim"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

// PlaybackSignals carries fine-grained revision signals from the application
// so playback ticks only update progress, timestamps, and lyrics.
type PlaybackSignals struct {
	SongVer      *ui.Signal[uint64]
	PlayStateVer *ui.Signal[uint64]
	PlaybackVer  *ui.Signal[uint64]
	LyricVer     *ui.Signal[uint64]
	DataVer      *ui.Signal[uint64]
}

// artworkKey names the artwork of a song, so that the cover of the player
// bar and the one of the lyric page are the same picture, moving from one
// place to the other.
func artworkKey(song *plugin.MusicItem) string {
	if song == nil {
		return ""
	}
	return string(song.Key())
}

// PlayerBarState holds persistent reactive state for player controls.
type PlayerBarState struct {
	Volume               *ui.Signal[float64]
	VolumePushed         float64
	LastVolume           float64
	DragProgress         float64
	SeekRatio            *ui.Signal[float64]
	SeekPending          *ui.Signal[bool]
	SeekDragging         *ui.Signal[bool]
	SeekRevision         *ui.Signal[uint64]
	ShowLyrics           bool
	ArtworkHidden        bool
	ActiveBar            func() bool
	DesktopLyricsVisible *ui.Signal[bool]
	Queue                QueueDrawerState
	// ExpandProgress is the container-transform progress (0 capsule,
	// 1 lyric page); the capsule's controls fade out as it starts
	// growing and back in as it shrinks home.
	ExpandProgress *ui.Animated
}

// NewPlayerBarState initializes a PlayerBarState with live signals.
func NewPlayerBarState(vol float64) PlayerBarState {
	return PlayerBarState{
		Volume:               ui.NewSignal(vol),
		VolumePushed:         vol,
		LastVolume:           vol,
		SeekRatio:            ui.NewSignal(0.0),
		SeekPending:          ui.NewSignal(false),
		SeekDragging:         ui.NewSignal(false),
		SeekRevision:         ui.NewSignal[uint64](0),
		DesktopLyricsVisible: ui.NewSignal(false),
		Queue:                NewQueueDrawerState(),
	}
}

// Ensure guarantees every signal field on PlayerBarState is initialized.
func (s *PlayerBarState) Ensure(vol float64) {
	if s.Volume == nil {
		s.Volume = ui.NewSignal(vol)
		s.VolumePushed = vol
	}
	if s.SeekRatio == nil {
		s.SeekRatio = ui.NewSignal(0.0)
	}
	if s.SeekPending == nil {
		s.SeekPending = ui.NewSignal(false)
	}
	if s.SeekDragging == nil {
		s.SeekDragging = ui.NewSignal(false)
	}
	if s.SeekRevision == nil {
		s.SeekRevision = ui.NewSignal[uint64](0)
	}
	if s.DesktopLyricsVisible == nil {
		s.DesktopLyricsVisible = ui.NewSignal(false)
	}
	s.Queue.Ensure()
}

// Position is the shared cursor for the time label and immersive lyrics. While
// dragging it previews the target; the decoder is moved only when released.
func (s *PlayerBarState) Position(eng *player.Engine) float64 {
	if s.SeekPending != nil && s.SeekPending.Get() {
		return s.SeekRatio.Get() * eng.Duration()
	}
	return eng.Position()
}

// PositionPeek reads Position without tracking signals (for Draw / handlers).
func (s *PlayerBarState) PositionPeek(eng *player.Engine) float64 {
	if s.SeekPending != nil && s.SeekPending.Peek() {
		return s.SeekRatio.Peek() * eng.Duration()
	}
	return eng.Position()
}

// RenderPlayerBar renders the native playback controls.
func RenderPlayerBar(
	th *theme.Theme,
	eng *player.Engine,
	state *PlayerBarState,
	sigs PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	configMgr *store.ConfigManager,
	st *store.Store,
	redraw func(),
	onToggleDetail func(),
	onToggleDesktopLyric func(),
) {
	c := ui.Current()
	state.Ensure(eng.Volume())

	// The library player is a floating dark card with large corners in
	// both themes, so its controls use an ivory-on-dark palette
	// regardless of the page theme. The queue drawer keeps the page
	// theme; the immersive lyric bar keeps its own.
	pageTheme := th
	if !state.ShowLyrics {
		capsule := *th
		ivory := style.Hex("#F7F2E9")
		capsule.TextMain = ivory
		capsule.TextSub = ivory.Alpha(0.72)
		capsule.TextMuted = ivory.Alpha(0.5)
		capsule.Primary = ivory
		capsule.HoverBg = style.RGBA(255, 255, 255, 0.12)
		capsule.ActiveBg = style.RGBA(255, 255, 255, 0.2)
		capsule.Border = style.RGBA(255, 255, 255, 0.16)
		capsule.CardBg = style.Hex("#26211D")
		th = &capsule
	}

	// Periodic 1s tick while playing so timestamps stay fresh even without
	// fine-grained progress events.
	timeTick := ui.NewSignal[uint64](0)
	ui.Watch(func() bool {
		if sigs.PlayStateVer != nil {
			_ = sigs.PlayStateVer.Get()
		}
		return eng.IsPlaying()
	}, func(playing, _ bool) {
		if !playing {
			return
		}
		var cancel func()
		var schedule func()
		schedule = func() {
			cancel = c.After(time.Second, func() {
				timeTick.Set(timeTick.Peek() + 1)
				if eng.IsPlaying() {
					schedule()
				}
			})
		}
		schedule()
		ui.OnCleanup(func() {
			if cancel != nil {
				cancel()
			}
		})
	})

	// Keep volume slider synchronized when changed externally (hotkeys / media keys).
	ui.Watch(func() uint64 {
		if sigs.PlayStateVer != nil {
			return sigs.PlayStateVer.Get()
		}
		return 0
	}, func(_, _ uint64) {
		if engVol := eng.Volume(); engVol != state.VolumePushed {
			state.VolumePushed = engVol
			state.Volume.Set(engVol)
		}
	})

	// Sync seek slider position from playback progress when user isn't dragging.
	ui.Watch(func() uint64 {
		var v uint64
		if sigs.PlaybackVer != nil {
			v += sigs.PlaybackVer.Get()
		}
		if sigs.SongVer != nil {
			v += sigs.SongVer.Get() * 31
		}
		return v + timeTick.Get()*131
	}, func(_, _ uint64) {
		if state.SeekPending.Peek() {
			return
		}
		dur := eng.Duration()
		if dur > 0 {
			ratio := max(0, min(1, eng.Position()/dur))
			state.SeekRatio.Set(ratio)
		} else {
			state.SeekRatio.Set(0)
		}
	})

	barHeightFn := func() float32 {
		if state.ShowLyrics {
			return 96
		}
		return PlayerBarHeight()
	}
	bar := ui.Column().
		Label("pb_bar").
		Style(
			style.Width(style.Fill),
			style.Height(func() style.Length { return style.Px(barHeightFn()) }),
			style.NoShrink(true), style.BorderWidth(0), style.BorderColor(th.Border),
		)
	if !state.ShowLyrics {
		// Center the capsule in the content area beside the sidebar,
		// hovering above the bottom edge.
		bar.Style(
			style.Align(style.Center), style.Justify(style.End),
			style.Padding(0, 0, PlayerCapsuleBottom, SidebarWidth),
		)
	}

	bar.Children(func() {
		build := func() {
			// Seek track: top edge in the immersive bar, embedded at the
			// capsule's bottom in the library.
			renderSeek := func() {
				hoverTip := ui.NewSignal("")
				commitSeek := func() {
					dur := eng.Duration()
					if dur <= 0 || !state.SeekPending.Peek() {
						return
					}
					state.SeekPending.Set(false)
					state.SeekRevision.Set(state.SeekRevision.Peek() + 1)
					state.DragProgress = state.SeekRatio.Peek() * dur
					eng.Seek(state.DragProgress)
				}

				seekSlider := ui.SliderBase(state.SeekRatio, 0, 1).Key("pb_seek_slider").
					Label("播放进度").
					Tooltip(hoverTip).
					Style(style.Dynamic(func() style.Attr {
						if state.ShowLyrics {
							return style.Of(style.Width(style.Fill), style.Height(10), style.Padding(0, 0, 0, 0))
						}
						// Inset 20px from both card ends, matching the
						// row padding. The custom Draw paints the full
						// bounds rect (padding does not shrink it), so
						// the bounds themselves must stay inside the
						// card or the track spills past the corners.
						return style.Of(
							style.Position(style.Absolute), style.Left(20), style.Bottom(6),
							style.Width(func() style.Length { return style.Px(PlayerCapsuleWidth() - 40) }),
							style.Height(8), style.Padding(0, 0, 0, 0),
						)
					}), style.Cursor(style.CursorPointer))

				seekSlider.OnPointer(func(ev ui.PointerEvent) {
					if ev.Button != 0 {
						return
					}
					switch ev.Kind {
					case ui.PointerPress:
						state.SeekDragging.Set(true)
					case ui.PointerRelease, ui.PointerCancel:
						state.SeekDragging.Set(false)
						commitSeek()
					}
				})
				seekSlider.OnChange(func() {
					if eng.Duration() <= 0 {
						return
					}
					state.SeekPending.Set(true)
					if !state.SeekDragging.Peek() {
						commitSeek()
					}
				})
				seekSlider.OnPointerMove(func(x, _ float32) {
					dur := eng.Duration()
					if dur <= 0 {
						hoverTip.Set("")
						return
					}
					if width := seekSlider.Bounds().W; width > 0 {
						seconds := int(max(0, min(1, float64(x/width))) * dur)
						hoverTip.Set(fmt.Sprintf("%02d:%02d", seconds/60, seconds%60))
					}
				})
				seekSlider.OnHover(func(in bool) {
					if !in {
						hoverTip.Set("")
					}
				})

				seekSlider.Draw(func(p *ui.Painter, r ui.Rect) {
					dur := eng.Duration()
					ratio := state.SeekRatio.Peek()
					if !state.SeekPending.Peek() && dur > 0 {
						ratio = max(0, min(1, eng.Position()/dur))
					}
					if eng.IsPlaying() && !state.SeekDragging.Peek() {
						p.AnimationFrameRate(30)
					}
					trackH := float32(3)
					if !state.ShowLyrics {
						trackH = 4
					}
					if state.SeekDragging.Peek() {
						trackH = 6
					}
					y := r.Y + (r.H-trackH)/2
					track := th.Border
					if !state.ShowLyrics {
						track = style.RGBA(255, 255, 255, 0.30)
					}
					p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: trackH}, track, trackH/2)

					filled := r.W * float32(max(0, min(1, ratio)))
					if filled > 0 {
						fill := th.ProgressColor()
						if !state.ShowLyrics {
							fill = style.Hex("#E8A2B4")
						}
						p.Fill(ui.Rect{X: r.X, Y: y, W: filled, H: trackH}, fill, trackH/2)
					}
				})

				ui.Effect(func() {
					_ = state.SeekRatio.Get()
					_ = state.SeekDragging.Get()
					_ = state.SeekPending.Get()
					if sigs.PlaybackVer != nil {
						_ = sigs.PlaybackVer.Get()
					}
					if sigs.PlayStateVer != nil {
						_ = sigs.PlayStateVer.Get()
					}
					if sigs.SongVer != nil {
						_ = sigs.SongVer.Get()
					}
					seekSlider.Repaint()
				})

			}
			renderRow := func() {
				ui.Row().
					Style(style.Width(style.Fill), style.Dynamic(func() style.Attr {
						if state.ShowLyrics {
							return style.Of(style.Grow(1), style.MinHeight(0), style.Padding(0, 20))
						}
						return style.Of(style.Height(PlayerCapsuleHeight), style.NoShrink(true), style.Padding(0, 20))
					}), style.Align(style.Center)).
					Children(func() {
						// Left Part: Track Information
						leftStyle := style.Of(style.Basis(264), style.Grow(0), style.NoShrink(true), style.Width(264), style.Align(style.Center), style.Gap(14))
						if state.ShowLyrics {
							leftStyle = style.Of(style.Basis(200), style.Grow(0), style.MinWidth(200), style.MaxWidth(200), style.Align(style.Center), style.Gap(12))
						}
						left := ui.Row().Key("pb_left_info").Style(leftStyle)
						left.Children(func() {
							if state.ShowLyrics {
								ui.Text(func() string {
									_ = timeTick.Get()
									if sigs.PlaybackVer != nil {
										_ = sigs.PlaybackVer.Get()
									}
									if sigs.SongVer != nil {
										_ = sigs.SongVer.Get()
									}
									dur := eng.Duration()
									shown := state.Position(eng)
									return fmt.Sprintf("%02d:%02d / %02d:%02d", int(shown)/60, int(shown)%60, int(dur)/60, int(dur)%60)
								}).Style(style.FontSize(12), style.TextColor(th.TextSub))
								ui.Show(func() bool {
									if sigs.PlayStateVer != nil {
										_ = sigs.PlayStateVer.Get()
									}
									return eng.LastError() != ""
								}, func() {
									ui.Text(func() string {
										if sigs.PlayStateVer != nil {
											_ = sigs.PlayStateVer.Get()
										}
										return eng.LastError()
									}).Style(style.FontSize(11), style.TextColor(th.TextSub), style.SingleLine(true), style.Ellipsis("…"))
								})
								return
							}

							// Cover slot placeholder (travelling artwork floats above it)
							ui.Box().Key("pb_cover_slot").Style(style.Width(PlayerCoverSize), style.Height(PlayerCoverSize), style.NoShrink(true))

							// Text Info Column
							ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
								hasSong := func() bool {
									if sigs.SongVer != nil {
										_ = sigs.SongVer.Get()
									}
									s := eng.CurrentSong()
									return s != nil && s.Title != ""
								}
								ui.Show(hasSong, func() {
									ui.Row().Style(style.Align(style.Center), style.Gap(6)).Children(func() {
										ui.Text(func() string {
											if sigs.SongVer != nil {
												_ = sigs.SongVer.Get()
											}
											s := eng.CurrentSong()
											if s == nil {
												return ""
											}
											return s.Title
										}).
											Style(style.Grow(1), style.MinWidth(0), style.FontSize(15), style.FontWeight(style.Semibold), style.TextColor(th.TextMain), style.SingleLine(true), style.Ellipsis("…")).
											ContentTransition(ui.ContentTransition{})
									})

									ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
										ui.Dynamic(func() {
											if sigs.PlayStateVer != nil {
												_ = sigs.PlayStateVer.Get()
											}
											if sigs.SongVer != nil {
												_ = sigs.SongVer.Get()
											}
											if errMsg := eng.LastError(); errMsg != "" {
												if len([]rune(errMsg)) > 16 {
													errMsg = string([]rune(errMsg)[:15]) + "..."
												}
												ui.Text(errMsg).Style(style.FontSize(11), style.TextColor(th.Danger))
												return
											}
											if eng.State() == player.StateLoading {
												ui.Text("正在缓冲音源...").Style(style.FontSize(11), style.TextColor(th.TextSub))
												return
											}
											artist := "未知歌手"
											if s := eng.CurrentSong(); s != nil && s.Artist != "" {
												artist = s.Artist
											}
											ui.Text(artist).Style(style.Grow(1), style.MinWidth(0), style.FontSize(12), style.TextColor(th.TextSub), style.SingleLine(true), style.Ellipsis("…"))
											ui.Text(func() string {
												_ = timeTick.Get()
												if sigs.PlaybackVer != nil {
													_ = sigs.PlaybackVer.Get()
												}
												dur := eng.Duration()
												shown := state.Position(eng)
												return fmt.Sprintf("%02d:%02d/%02d:%02d",
													int(shown)/60, int(shown)%60,
													int(dur)/60, int(dur)%60)
											}).Style(style.NoShrink(true), style.FontSize(11), style.TextColor(th.TextMuted), style.SingleLine(true))
										})
									})
								}, func() {
									ui.Text("暂无播放歌曲").Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(th.TextMain))
									ui.Text("双击歌曲开始播放").Style(style.FontSize(11), style.TextColor(th.TextMuted))
								})
							})
						})

						colorAnim := ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}, Colors: true})

						renderMode := func() {
							modeMeta := func() (*ui.SVG, string, style.Color) {
								if sigs.PlayStateVer != nil {
									_ = sigs.PlayStateVer.Get()
								}
								mode := eng.Mode()
								col := th.PrimaryText()
								if mode == player.ModeSequence {
									col = th.TextMain
								}
								switch mode {
								case player.ModeRepeatOne:
									return icons.RepeatOne, "单曲循环", col
								case player.ModeShuffle:
									return icons.Shuffle, "随机播放", col
								case player.ModeSequence:
									return icons.Repeat, "顺序播放", col
								default:
									return icons.Repeat, "列表循环", col
								}
							}
							modeBtn := ui.ButtonBase().Key("pb_btn_mode").
								Style(style.Width(36), style.Height(36), style.Radius(18), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), colorAnim).
								Tooltip(func() string { _, tip, _ := modeMeta(); return tip })

							HoverLights(modeBtn, th)
							Scales(modeBtn, 1.08, 0.92)
							modeBtn.Children(func() {
								ui.Icon(func() *ui.SVG { icon, _, _ := modeMeta(); return icon }).
									Style(style.Width(16), style.Height(16), style.TextColor(func() style.Color { _, _, col := modeMeta(); return col })).
									ContentTransition(ui.ContentTransition{Animation: anim.Quick})
							})
							modeBtn.OnClick(func() {
								eng.ToggleMode()
							})
						}

						// Center Part: Controller buttons
						ui.Row().Key("pb_center_ctrls").
							Style(style.Grow(1), style.MinWidth(0), style.Justify(style.Center), style.Align(style.Center), style.Gap(16)).
							Children(func() {
								if state.ShowLyrics {
									renderMode()
								}
								// Previous Track
								prevBtn := ui.ButtonBase().Key("btn_prev").
									Style(style.Width(36), style.Height(36), style.Radius(18), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), colorAnim).
									Tooltip("上一首")
								HoverLights(prevBtn, th)
								Scales(prevBtn, 1.08, 0.92)
								prevBtn.Children(func() {
									ui.Icon(icons.SkipLeft).Style(style.Width(18), style.Height(18), style.TextColor(th.TextMain))
								})
								prevBtn.OnClick(func() {
									eng.Prev()
								})

								// Play / Pause: 44px circular primary button, the bar's only solid accent
								buttonTheme := th.PlaybackButtonTheme(th.ToMyGoTheme())
								playBtn := ui.ButtonBase().Key("btn_play_pause").
									Label("btn_play_pause").
									Style(
										style.Width(44), style.Height(44), style.Radius(22),
										style.Background(buttonTheme.Accent),
										style.Hover(style.Background(buttonTheme.AccentHover)),
										style.Pressed(style.Background(buttonTheme.AccentPressed)),
										style.Align(style.Center), style.Justify(style.Center),
										style.Cursor(style.CursorPointer), colorAnim,
									).Tooltip("播放 / 暂停")
								Scales(playBtn, 1.05, 0.94)
								playBtn.Children(func() {
									ui.Icon(func() *ui.SVG {
										if sigs.PlayStateVer != nil {
											_ = sigs.PlayStateVer.Get()
										}
										if eng.IsPlaying() {
											return icons.Pause
										}
										return icons.Play
									}).
										Style(
											style.Width(20), style.Height(20),
											style.TextColor(buttonTheme.AccentText),
											style.Dynamic(func() style.Attr {
												if sigs.PlayStateVer != nil {
													_ = sigs.PlayStateVer.Get()
												}
												if eng.IsPlaying() {
													return style.Margin(0)
												}
												return style.Margin(0, 0, 0, 1)
											}),
										).
										ContentTransition(ui.ContentTransition{Animation: anim.Quick})
								})
								playBtn.OnClick(func() {
									eng.TogglePlay()
								})

								// Next Track
								nextBtn := ui.ButtonBase().Key("btn_next").
									Style(style.Width(36), style.Height(36), style.Radius(18), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), colorAnim).
									Tooltip("下一首")
								HoverLights(nextBtn, th)
								Scales(nextBtn, 1.08, 0.92)
								nextBtn.Children(func() {
									ui.Icon(icons.SkipRight).Style(style.Width(18), style.Height(18), style.TextColor(th.TextMain))
								})
								nextBtn.OnClick(func() {
									eng.Next()
								})

								if !state.ShowLyrics {
									renderMode()
								} else {
									ui.Box().Style(style.Width(32), style.Height(32))
								}
							})

						// Right Part: Volume, Lyrics Toggle, and Queue Drawer Popover
						ui.Row().Key("pb_right_tools").
							Style(style.NoShrink(true), style.Justify(style.End), style.Align(style.Center), style.Gap(14)).
							Children(func() {
								RenderQualityControl(th, eng, configMgr, sigs.PlayStateVer, redraw)

								// Volume Icon & Slider
								ui.Row().Style(style.Align(style.Center), style.Gap(6)).OnScroll(func(ev ui.ScrollEvent) bool {
									if ev.DY == 0 {
										return false
									}
									step := 0.05
									if ev.DY > 0 {
										step = -step
									}
									v := max(0, min(1, eng.Volume()+step))
									state.VolumePushed = v
									state.Volume.Set(v)
									eng.SetVolume(v)
									return true
								}).Children(func() {
									mute := ui.ButtonBase().Key("pb_mute").Label("静音或恢复音量").Tooltip("静音 / 恢复音量").
										Style(style.Width(28), style.Height(28), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer))
									mute.Children(func() {
										ui.Icon(func() *ui.SVG {
											if state.Volume.Get() <= 0.001 {
												return icons.VolumeMute
											}
											return icons.Volume
										}).Style(style.Width(16), style.Height(16), style.TextColor(th.TextSub))
									})
									mute.OnClick(func() {
										cur := state.Volume.Peek()
										if cur > 0.001 {
											state.LastVolume = cur
											cur = 0
										} else {
											cur = state.LastVolume
											if cur <= 0 {
												cur = 0.8
											}
										}
										state.VolumePushed = cur
										state.Volume.Set(cur)
										eng.SetVolume(cur)
									})

									volSlider := ui.Slider(state.Volume, 0, 1).Key("pb_volume_slider").Style(style.Width(72), style.NoShrink(true), style.Cursor(style.CursorPointer))
									volSlider.OnChange(func() {
										v := state.Volume.Peek()
										state.VolumePushed = v
										eng.SetVolume(v)
									})
								})

								// Desktop Lyrics Toggle Button
								lrcBtn := ui.ButtonBase().Key("pb_btn_lyric").
									Label("pb_btn_lyric").
									Style(style.Width(36), style.Height(36), style.Radius(theme.RadiusPill), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer), colorAnim).
									Tooltip("桌面悬浮歌词")
								HoverLights(lrcBtn, th)
								Scales(lrcBtn, 1, 0.9)
								lrcCol := ui.AnimateColorTo(func() style.Color {
									if state.DesktopLyricsVisible.Get() {
										return th.PrimaryText()
									}
									return th.TextSub
								}, anim.Quick)
								lrcBtn.Children(func() {
									ui.Text("词").Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(lrcCol.Get))
								})
								lrcBtn.OnClick(func() {
									if onToggleDesktopLyric != nil {
										onToggleDesktopLyric()
									}
								})

								// Queue Drawer Button & Popover
								queueBtn := ui.ButtonBase().Key("pb_btn_queue").Label("播放队列").
									Style(
										style.Width(36), style.Height(36), style.Radius(theme.RadiusPill),
										style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
										style.Hover(style.Background(th.HoverBg)),
										style.Pressed(style.Background(th.ActiveBg)),
										style.Dynamic(func() style.Attr {
											if state.Queue.Open.Get() {
												return style.Background(th.ActiveBg)
											}
											return style.Attr{}
										}),
										colorAnim,
									).Tooltip("播放队列")
								Scales(queueBtn, 1, 0.9)
								queueBtn.Children(func() {
									ui.Icon(icons.Playlist).Style(
										style.Width(16), style.Height(16),
										style.TextColor(func() style.Color {
											if state.Queue.Open.Get() {
												return th.PrimaryText()
											}
											return th.TextMain
										}),
									)
								})
								queueBtn.OnClick(func() {
									state.Queue.Open.Set(!state.Queue.Open.Peek())
								})

								queueTheme := pageTheme
								if state.ShowLyrics {
									palette := *th
									palette.CardBg = style.Hex("#343434")
									queueTheme = &palette
								}
								renderQueueDrawer(queueTheme, queueBtn, eng, &state.Queue, state.ActiveBar, sigs, getImage, st, redraw, barHeightFn)
							})
					})
			}
			if state.ShowLyrics {
				renderSeek()
				renderRow()
			} else {
				renderRow()
				renderSeek()
			}
		}
		if state.ShowLyrics {
			build()
			return
		}
		ui.Column().Key("pb_capsule").Style(
			style.Dynamic(func() style.Attr {
				return style.Width(PlayerCapsuleWidth())
			}),
			style.Height(PlayerCapsuleHeight), style.NoShrink(true),
			style.Radius(PlayerCardRadius),
			style.Background(style.RGBA(28, 22, 19, 0.98)),
			style.BorderWidth(1), style.BorderColor(style.RGBA(255, 255, 255, 0.14)),
			style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 40, Color: style.RGBA(20, 10, 6, 0.36)}),
			ui.LiveOpacity(func() float32 {
				if state.ExpandProgress == nil {
					return 1
				}
				t := state.ExpandProgress.Get() / 0.3
				t = max(0, min(1, t))
				return 1 - t*t*(3-2*t)
			}),
		).Children(build)
	})
}

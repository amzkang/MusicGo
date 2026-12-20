package components

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/player"
	"musicgo/internal/store"
	"musicgo/internal/ui/anim"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

// QueueDrawerState holds UI-owned reactive state for the playback queue drawer.
type QueueDrawerState struct {
	Open *ui.Signal[bool]
}

// NewQueueDrawerState creates a QueueDrawerState with an initialized Open signal.
func NewQueueDrawerState() QueueDrawerState {
	return QueueDrawerState{Open: ui.NewSignal(false)}
}

// Ensure initializes the Open signal if zero-valued.
func (q *QueueDrawerState) Ensure() {
	if q.Open == nil {
		q.Open = ui.NewSignal(false)
	}
}

// Native drag values carry occurrence IDs, never indices from an earlier frame.
type queueDrag uint64

func renderQueueDrawer(
	th *theme.Theme,
	anchor ui.Element,
	eng *player.Engine,
	state *QueueDrawerState,
	activeBar func() bool,
	sigs PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	st *store.Store,
	redraw func(),
	barHeight func() float32,
) {
	c := ui.Current()
	state.Ensure()
	sizeReader := c.Size()

	ui.Overlay(func() {
		ui.Show(func() bool {
			return state.Open.Get() && (activeBar == nil || activeBar())
		}, func() {
			snapMemo := ui.NewMemoFunc(func() player.QueueSnapshot {
				if sigs.PlayStateVer != nil {
					_ = sigs.PlayStateVer.Get()
				}
				if sigs.SongVer != nil {
					_ = sigs.SongVer.Get()
				}
				if sigs.DataVer != nil {
					_ = sigs.DataVer.Get()
				}
				return eng.QueueSnapshot(0)
			}, nil)

			entriesMemo := ui.NewMemoFunc(func() []player.QueueEntry {
				return snapMemo.Get().Entries
			}, nil)

			var listEl *ui.ListElement[player.QueueEntry, uint64]

			panel := ui.Column().Key("queue_panel").Label("播放队列面板").
				Style(
					s.Position(s.Absolute), s.Top(0), s.Right(0),
					s.Dynamic(func() s.Attr {
						sz := sizeReader.Get()
						panelWidth := min(float32(504), max(float32(0), sz.Width-16))
						bh := float32(84)
						if barHeight != nil {
							bh = barHeight()
						}
						return s.Of(s.Width(panelWidth), s.Height(max(float32(0), sz.Height-bh)))
					}),
					s.Background(opaque(th.CardBg)), s.BorderColor(th.Border), s.BorderWidth(0, 0, 0, 1),
					ui.Animate(&ui.Transition{Animation: anim.Normal, Pose: true, Opacity: true}),
					s.Enter(s.X(28), s.Opacity(0)),
					s.Exit(s.X(28), s.Opacity(0)),
				).
				OnClick(func() {}).
				OverlayShortcut(0, ui.KeyEscape, func() {
					state.Open.Set(false)
				}).
				OnPressOutside(func() {
					state.Open.Set(false)
				})

			panel.Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(74), s.NoShrink(true), s.Padding(0, 8, 0, 22), s.Align(s.Center)).Children(func() {
					ui.Text("播放队列").Style(s.FontSize(18), s.TextColor(th.TextMain))
					ui.Spacer()
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						locate := IconButton(th, "定位当前播放歌曲", icons.Playlist, th.TextSub).
							Key("queue_locate").
							Disabled(func() bool {
								snap := snapMemo.Get()
								return snap.Current < 0 || snap.Current >= len(snap.Entries)
							})
						locate.OnClick(func() {
							snap := snapMemo.Peek()
							if listEl != nil && snap.Current >= 0 && snap.Current < len(snap.Entries) {
								listEl.ScrollTo(snap.Current, s.Center)
							}
						})
						clear := IconButton(th, "清空队列并停止播放", icons.Trash, th.TextSub).
							Key("queue_clear").
							Disabled(func() bool { return len(entriesMemo.Get()) == 0 })
						clear.OnClick(func() {
							eng.ClearQueue()
						})
					})
				})
				ui.Row().Style(s.Width(s.Fill), s.Height(29), s.NoShrink(true), s.Padding(0, 22), s.Align(s.Center)).Children(func() {
					ui.Text(func() string {
						return fmt.Sprintf("共%d首歌曲", len(entriesMemo.Get()))
					}).Style(s.FontSize(12), s.TextColor(th.TextSub))
				})

				ui.Show(func() bool { return len(entriesMemo.Get()) == 0 }, func() {
					ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						EmptyState(th, icons.Playlist, "播放队列暂无歌曲")
					})
				}, func() {
					listEl = ui.List(entriesMemo, func(e player.QueueEntry) uint64 { return e.ID }, func(entry player.QueueEntry, r ui.ListRow) {
						renderQueueEntry(th, entry, r, snapMemo, eng, sigs, getImage, st, redraw)
					}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(0, 12, 0, 12))
					listEl.Scrollbars(false)
					listEl.Key("queue_list").Label("队列歌曲列表").OnDrop(func(dragged queueDrag, _ ui.Point) {
						eng.MoveQueueEntry(uint64(dragged), 0)
					})

					// Scroll to the current song once the drawer opens.
					snap := snapMemo.Peek()
					if snap.Current >= 0 && snap.Current < len(snap.Entries) {
						target := snap.Current
						c.After(0, func() {
							if listEl != nil {
								listEl.ScrollTo(target, s.Center)
							}
						})
					}
				})
			})
		})
	})
}

func renderQueueEntry(
	th *theme.Theme,
	entry player.QueueEntry,
	r ui.ListRow,
	snapMemo *ui.Memo[player.QueueSnapshot],
	eng *player.Engine,
	sigs PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	st *store.Store,
	redraw func(),
) {
	song := entry.Song
	title, artist := song.Title, song.Artist
	if title == "" {
		title = "未知歌曲"
	}
	if artist == "" {
		artist = "未知歌手"
	}

	isCurrent := ui.NewMemo(func() bool {
		return r.Index() == snapMemo.Get().Current
	})
	isNext := ui.NewMemo(func() bool {
		return !isCurrent.Get() && entry.ID == snapMemo.Get().NextID
	})
	dragging := ui.NewSignal(false)
	dragOver := ui.NewSignal(false)

	buildMenu := func(m *ui.Menu) {
		snap := snapMemo.Peek()
		index := -1
		for i, e := range snap.Entries {
			if e.ID == entry.ID {
				index = i
				break
			}
		}
		m.Item("下一首播放").Disabled(index == snap.Current).OnClick(func() {
			eng.QueueEntryNext(entry.ID)
		})
		songPlaylistMenu(m, entry.Song, st, redraw, nil)
		m.Separator()
		m.Item("上移").Disabled(index <= 0).OnClick(func() {
			if index > 0 && index < len(snap.Entries) {
				eng.MoveQueueEntry(entry.ID, snap.Entries[index-1].ID)
			}
		})
		m.Item("下移").Disabled(index < 0 || index >= len(snap.Entries)-1).OnClick(func() {
			if index >= 0 && index+1 < len(snap.Entries) {
				before := uint64(0)
				if index+2 < len(snap.Entries) {
					before = snap.Entries[index+2].ID
				}
				eng.MoveQueueEntry(entry.ID, before)
			}
		})
		m.Item("移出队列").OnClick(func() {
			eng.RemoveQueueEntry(entry.ID)
		})
	}

	rowLabel := title + " / " + artist
	if song.Duration > 0 {
		seconds := int(song.Duration)
		rowLabel += fmt.Sprintf(" / %02d:%02d", seconds/60, seconds%60)
	}

	stripeBg := opaque(th.CardBg).Mix(th.TextMain, 0.025)
	row := ui.Row().Key(entry.ID).Group().Label(rowLabel).
		Style(
			s.Width(s.Fill), s.Height(64), s.NoShrink(true), s.Radius(4), s.Padding(0, 10), s.Gap(12),
			s.Align(s.Center), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(th.HoverBg)),
			s.FocusVisible(s.BorderWidth(1), s.BorderColor(th.Primary)),
			ui.Animate(&ui.Transition{Animation: anim.Quick, Colors: true}),
			s.Dynamic(func() s.Attr {
				if isCurrent.Get() {
					return s.Background(th.SelectedBg())
				}
				if r.Index()%2 == 0 {
					return s.Background(stripeBg)
				}
				return s.Attr{}
			}),
			ui.LiveOpacity(func() float32 {
				if dragging.Get() {
					return 0.45
				}
				return 1
			}),
		).
		Focusable().
		Drag(queueDrag(entry.ID)).
		OnDragging(func(on bool) { dragging.Set(on) }).
		ContextMenu(buildMenu)

	row.OnDragOver(func(dragged queueDrag, over bool) {
		dragOver.Set(over && uint64(dragged) != entry.ID)
	})
	row.OnDrop(func(dragged queueDrag, _ ui.Point) {
		dragOver.Set(false)
		eng.MoveQueueEntry(uint64(dragged), entry.ID)
	})
	row.DrawOver(func(p *ui.Painter, rect ui.Rect) {
		if dragOver.Peek() {
			p.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: rect.W, H: 2}, th.Primary, 1)
		}
	})
	ui.Effect(func() {
		_ = dragOver.Get()
		row.Repaint()
	})

	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
			eng.ActivateQueueEntry(entry.ID)
		}
	})
	row.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods == 0 && (ev.Key == ui.KeyEnter || ev.Key == ui.KeySpace) {
			eng.ActivateQueueEntry(entry.ID)
			return true
		}
		return false
	})

	row.Children(func() {
		isPlayingCurrent := func() bool {
			if !isCurrent.Get() {
				return false
			}
			st := snapMemo.Get().State
			return st == player.StatePlaying || st == player.StateLoading
		}
		cover := ui.ButtonBase().Key("play").
			Label(func() string {
				if isPlayingCurrent() {
					return "暂停：" + title
				}
				return "播放：" + title
			}).
			Tooltip(func() string {
				if isPlayingCurrent() {
					return "暂停：" + title
				}
				return "播放：" + title
			}).
			Style(s.Width(44), s.Height(44), s.NoShrink(true), s.Radius(4), s.Overflow(s.Clip), s.Background(th.ActiveBg), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))

		cover.Children(func() {
			CoverImage(getImage, song.Artwork, ui.Cover, 0, icons.Album, 18, th.TextSub)
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill),
				s.Background(s.RGBA(0, 0, 0, 0.42)), s.Align(s.Center), s.Justify(s.Center),
				s.Opacity(0),
				s.GroupHover(s.Opacity(1)),
				s.GroupFocusWithin(s.Opacity(1)),
			).Children(func() {
				ui.Icon(func() *ui.SVG {
					if isPlayingCurrent() {
						return icons.Pause
					}
					return icons.Play
				}).Style(s.Width(16), s.Height(16), s.TextColor(theme.Stage().TextMain))
			})
		})
		cover.OnClick(func() {
			eng.ActivateQueueEntry(entry.ID)
		})

		ui.Column().Style(s.Basis(0), s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(5), s.Align(s.Center)).Children(func() {
				Tooltip(ui.Text(title).Style(
					s.Shrink(1), s.MinWidth(0), s.FontSize(14),
					s.TextColor(func() s.Color {
						if isCurrent.Get() {
							return th.PrimaryText()
						}
						return th.TextMain
					}),
					s.SingleLine(true), s.Ellipsis("…"),
				), title)
				ui.Show(isNext, func() {
					ui.Text("下一首").Style(s.NoShrink(true), s.FontSize(10), s.TextColor(th.PrimaryText()))
				})
			})
			Tooltip(ui.Text(artist).Style(
				s.Width(s.Fill), s.MinWidth(0), s.FontSize(12),
				s.TextColor(func() s.Color {
					if isCurrent.Get() {
						return th.PrimaryText()
					}
					return th.TextSub
				}),
				s.SingleLine(true), s.Ellipsis("…"),
			), artist)
		})

		// Reserve the same space at rest so revealing actions never moves the text.
		actions := ui.Row().Key("actions").Style(
			s.Width(112), s.NoShrink(true), s.Gap(8), s.Align(s.Center), s.Justify(s.End),
			s.Dynamic(func() s.Attr {
				if isCurrent.Get() {
					return s.Invisible(false)
				}
				return s.Invisible(true)
			}),
			s.GroupHover(s.Invisible(false)),
			s.GroupFocusWithin(s.Invisible(false)),
		)
		actions.Children(func() {
			isFav := func() bool {
				if sigs.DataVer != nil {
					_ = sigs.DataVer.Get()
				}
				return st != nil && st.IsFavorite(song.Key())
			}
			favBtn := ui.ButtonBase().Key("fav").
				Label(func() string {
					if isFav() {
						return "取消喜欢：" + title
					}
					return "喜欢：" + title
				}).
				Tooltip(func() string {
					if isFav() {
						return "取消喜欢：" + title
					}
					return "喜欢：" + title
				}).
				Disabled(st == nil).
				Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
			HoverLights(favBtn, th)
			favBtn.Children(func() {
				ui.Icon(func() *ui.SVG {
					if isFav() {
						return icons.Heart
					}
					return icons.HeartOutline
				}).Style(
					s.Width(15), s.Height(15),
					s.TextColor(func() s.Color {
						if isFav() {
							return th.PrimaryText()
						}
						return th.TextSub
					}),
				)
			})
			favBtn.OnClick(func() {
				if st != nil {
					st.ToggleFavoriteAsync(song.Clone(), redraw)
				}
			})

			IconButton(th, "移出队列："+title, icons.Close, th.TextSub).Key("remove").OnClick(func() {
				eng.RemoveQueueEntry(entry.ID)
			})

			more := Tooltip(ui.ButtonBase().Key("more").Label("歌曲更多操作"), "更多操作").
				Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
			HoverLights(more, th)
			more.Children(func() {
				ui.Box().Style(s.Width(19), s.Height(19), s.Radius(10), s.BorderWidth(1.3), s.BorderColor(th.TextSub), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text("···").Style(s.FontSize(13), s.TextColor(th.TextSub))
				})
			})
			more.Menu(buildMenu)
		})
	})
}

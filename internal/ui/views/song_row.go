package views

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/download"
	"musicgo/internal/player"
	"musicgo/internal/plugin"
	"musicgo/internal/store"
	"musicgo/internal/ui/anim"
	"musicgo/internal/ui/components"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

const songRowHeight float32 = 58

// A row only renders a snapshot and invokes callbacks; its caller owns data,
// playback queues, async work and any page-specific menu entries.
type songRowOptions struct {
	Index        int
	IndexFn      func() int
	Current      func() bool
	Playing      func() bool
	Width        float32
	Preview      bool
	Reason       string
	TrailingText string
	Play         func()
	Actions      func()
	Menu         func(*ui.Menu)
}

func renderSongRow(th *theme.Theme, song plugin.MusicItem, options songRowOptions, getImage func(string) *ui.Bitmap) {
	isCurrent := func() bool {
		return options.Current != nil && options.Current()
	}
	// Apple-style playing row: a calm selected plate, text stays in the
	// page palette, the pink equalizer carries the state.
	rowText := func() s.Color { return th.TextMain }
	rowSub := func() s.Color { return th.TextSub }
	rowMuted := func() s.Color { return th.TextMuted }

	row := ui.Row().Group().Label("歌曲："+song.Title).Focusable().Style(
		s.Width(s.Fill), s.Height(songRowHeight), s.NoShrink(true), s.Radius(10), s.Padding(2, 12),
		s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(th.HoverBg)),
		s.FocusVisible(s.Of(s.BorderWidth(1), s.BorderColor(th.Primary.Alpha(0.6)))),
		ui.Animate(&ui.Transition{Animation: anim.Quick, Colors: true}),
		s.Dynamic(func() s.Attr {
			if isCurrent() {
				return s.Of(s.Background(th.SelectedBg()), s.Hover(s.Background(th.SelectedBg())))
			}
			return s.Attr{}
		}),
	)

	details := song.Title + " / " + song.Artist
	if song.Album != "" {
		details += " / " + song.Album
	}
	if song.Duration > 0 {
		seconds := int(song.Duration)
		details += fmt.Sprintf(" / %02d:%02d", seconds/60, seconds%60)
	}
	if options.TrailingText != "" {
		details += " / " + options.TrailingText
	}
	components.Tooltip(row, details)

	if options.Menu != nil {
		row.ContextMenu(options.Menu)
	}

	rowWidth := func() float32 {
		if options.Width > 0 {
			return options.Width
		}
		return components.PageContentWidth()
	}

	row.Children(func() {
		if !options.Preview {
			idxFn := options.IndexFn
			if idxFn == nil {
				idx := options.Index
				idxFn = func() int { return idx }
			}
			ui.Show(func() bool { return rowWidth() >= 480 }, func() {
				songIndex(idxFn, th, isCurrent, options.Playing, options.Play)
			})
		}
		songIdentity(song, th, options, rowWidth, isCurrent, rowText, rowSub, rowMuted, getImage)
		if !options.Preview {
			ui.Show(func() bool { return rowWidth() >= 560 }, func() {
				text := options.TrailingText
				if text == "" {
					text = "--:--"
					if song.Duration > 0 {
						seconds := int(song.Duration)
						text = fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
					}
				}
				components.Tooltip(ui.Text(text).Style(s.Width(52), s.NoShrink(true), s.FontSize(12), s.TextColor(rowMuted), s.TextAlign(s.End), s.SingleLine(true), s.Ellipsis("…")), text)
			})
		}
		actionsWidth := float32(96)
		if options.Preview {
			actionsWidth = 64
		}
		ui.Row().Style(
			s.Width(actionsWidth), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End),
			s.Invisible(true),
			s.GroupHover(s.Invisible(false)),
			s.GroupFocusWithin(s.Invisible(false)),
		).Children(func() {
			if options.Actions != nil {
				options.Actions()
			}
		})
	})

	row.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && options.Play != nil {
			options.Play()
		}
	})
	row.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods == 0 && ev.Key == ui.KeyEnter && options.Play != nil {
			options.Play()
			return true
		}
		return false
	})
}

func songIdentity(song plugin.MusicItem, th *theme.Theme, options songRowOptions, rowWidth func() float32, isCurrent func() bool, rowText, rowSub, rowMuted func() s.Color, getImage func(string) *ui.Bitmap) {
	ui.Row().Style(s.Basis(0), s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(12)).Children(func() {
		cover := ui.ButtonBase().Key("cover").Group().Label("播放歌曲："+song.Title).
			Style(s.Width(44), s.Height(44), s.NoShrink(true), s.Radius(8), s.Overflow(s.Clip), s.Background(th.ActiveBg), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
			Disabled(options.Play == nil)
		cover.Children(func() {
			components.CoverImage(getImage, song.Artwork, ui.Cover, 0, icons.Album, 18, th.TextSub)
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(s.Fill), s.Height(s.Fill),
				s.Background(s.RGBA(0, 0, 0, .5)), s.Align(s.Center), s.Justify(s.Center),
				s.Opacity(0),
				s.GroupHover(s.Opacity(1)),
				s.Dynamic(func() s.Attr {
					if cover.FocusVisible() {
						return s.Opacity(1)
					}
					return s.Attr{}
				}),
			).Children(func() {
				ui.Icon(icons.Play).Style(s.Width(18), s.Height(18), s.TextColor(theme.Stage().TextMain))
			})
		})
		cover.OnClick(func() {
			if options.Play != nil {
				options.Play()
			}
		})

		ui.Column().Style(s.Basis(0), s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			components.Tooltip(ui.Text(song.Title).Style(
				s.Width(s.Fill), s.FontSize(14), s.LineHeight(1.3),
				s.FontWeight(func() s.Weight {
					if isCurrent() {
						return s.Bold
					}
					return s.Medium
				}),
				s.TextColor(rowText),
				s.SingleLine(true), s.Ellipsis("…"),
			), song.Title)

			artistBase := song.Artist
			if artistBase == "" {
				artistBase = "未知歌手"
			}
			if !options.Preview && song.Album != "" {
				artistBase += " / " + song.Album
			}
			artistText := func() string {
				if rowWidth() < 560 && options.TrailingText != "" {
					return artistBase + " / " + options.TrailingText
				}
				return artistBase
			}
			ui.Text(artistText).Tooltip(artistText).Style(s.Width(s.Fill), s.FontSize(12), s.LineHeight(1.3), s.TextColor(rowSub), s.SingleLine(true), s.Ellipsis("…"))
			if options.Reason != "" {
				components.Tooltip(ui.Text(options.Reason).Style(s.Width(s.Fill), s.FontSize(11), s.LineHeight(1.3), s.TextColor(rowMuted), s.SingleLine(true), s.Ellipsis("…")), options.Reason)
			}
		})
	})
}

// renderMusicRow connects shared drawing to the existing queue/library actions.
func renderMusicRow(
	th *theme.Theme,
	song plugin.MusicItem,
	options songRowOptions,
	eng *player.Engine,
	st *store.Store,
	dl *download.Manager,
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	redraw func(),
	notice func(string),
	extraMenu func(*ui.Menu),
) {
	if options.Playing == nil && eng != nil {
		options.Playing = func() bool {
			if sigs.PlayStateVer != nil {
				_ = sigs.PlayStateVer.Get()
			}
			if sigs.SongVer != nil {
				_ = sigs.SongVer.Get()
			}
			cur := eng.CurrentSong()
			return eng.IsPlaying() && cur != nil && cur.Key() == song.Key()
		}
	}
	if options.Current == nil && eng != nil {
		options.Current = func() bool {
			if sigs.SongVer != nil {
				_ = sigs.SongVer.Get()
			}
			cur := eng.CurrentSong()
			return cur != nil && cur.Key() == song.Key()
		}
	}
	menu := func(m *ui.Menu) {
		components.SongMenu(m, song, eng, st, redraw, notice)
		if options.Preview {
			m.Item("下载").Disabled(dl == nil || song.Platform == "local").OnClick(func() {
				if dl == nil {
					return
				}
				_, err := dl.AddTask(song, "")
				if err != nil && notice != nil {
					notice("下载失败：" + err.Error())
				}
			})
		}
		if extraMenu != nil {
			extraMenu(m)
		}
	}
	options.Menu = menu
	options.Actions = func() {
		isFav := func() bool {
			if sigs.DataVer != nil {
				_ = sigs.DataVer.Get()
			}
			return st != nil && st.IsFavorite(song.Key())
		}
		fav := ui.ButtonBase().Key("favorite").
			Label(func() string {
				if isFav() {
					return "取消收藏"
				}
				return "收藏"
			}).
			Tooltip(func() string {
				if isFav() {
					return "取消收藏"
				}
				return "收藏"
			}).
			Disabled(st == nil).
			Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(theme.RadiusPill), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
		components.HoverLights(fav, th)
		fav.Children(func() {
			ui.Icon(func() *ui.SVG {
				if isFav() {
					return icons.Heart
				}
				return icons.HeartOutline
			}).Style(s.Width(15), s.Height(15), s.TextColor(func() s.Color {
				if isFav() {
					if th.AccentPink.A != 0 {
						return th.AccentPink
					}
					return th.PrimaryText()
				}
				return th.TextSub
			}))
		})
		fav.OnClick(func() {
			if st != nil {
				st.ToggleFavoriteAsync(song, redraw)
			}
		})

		if !options.Preview {
			isDl := func() bool {
				if sigs.DataVer != nil {
					_ = sigs.DataVer.Get()
				}
				return dl != nil && (dl.IsDownloaded(song.Platform, song.ID) || dl.IsDownloading(song.Platform, song.ID))
			}
			dlBtn := ui.ButtonBase().Key("download").Label("下载").Tooltip("下载").
				Disabled(dl == nil || song.Platform == "local").
				Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(theme.RadiusPill), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
			components.HoverLights(dlBtn, th)
			dlBtn.Children(func() {
				ui.Icon(icons.Download).Style(s.Width(15), s.Height(15), s.TextColor(func() s.Color {
					if isDl() {
						return th.PrimaryText()
					}
					return th.TextSub
				}))
			})
			dlBtn.OnClick(func() {
				if dl != nil {
					_, err := dl.AddTask(song, "")
					if err != nil && notice != nil {
						notice("下载失败：" + err.Error())
					}
				}
			})
		}

		button := components.Tooltip(ui.ButtonBase().Key("more").Label("歌曲更多操作"), "更多操作").
			Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(theme.RadiusPill), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
		components.HoverLights(button, th)
		button.Children(func() {
			ui.Text("···").Style(s.FontSize(18), s.TextColor(th.TextSub))
		})
		button.Menu(menu)
	}
	renderSongRow(th, song, options, getImage)
}

func songIndex(idxFn func() int, th *theme.Theme, isCurrent, isPlaying func() bool, play func()) {
	ui.Box().Style(s.Width(36), s.Height(32), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(func() string { return fmt.Sprintf("%02d", idxFn()+1) }).Style(
			s.FontSize(12), s.TextColor(th.TextMuted),
			s.Dynamic(func() s.Attr {
				if isCurrent() {
					return s.Opacity(0)
				}
				return s.Opacity(1)
			}),
			s.GroupHover(s.Opacity(0)),
			s.GroupFocusWithin(s.Opacity(0)),
		)
		// Equalizer bars mark the playing row; they yield to the play
		// button on hover like the index number does.
		ui.Show(isCurrent, func() {
			ui.Row().Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(36), s.Height(32),
				s.Align(s.End), s.Justify(s.Center), s.Gap(2.5), s.Padding(0, 0, 9, 0),
				s.GroupHover(s.Opacity(0)), s.GroupFocusWithin(s.Opacity(0)),
			).PassThrough(true).Children(func() {
				heights := []float32{8, 14, 10}
				for i, h := range heights {
					bar := ui.Box().Key(i).Style(s.Width(3), s.Radius(1.5), s.Background(th.AccentPink))
					if isPlaying != nil && isPlaying() {
						phase := ui.Keyframes([]ui.Keyframe{
							{At: 0, Value: h * 0.45},
							{At: 240 * time.Millisecond, Value: h},
							{At: 480 * time.Millisecond, Value: h * 0.6},
							{At: 720 * time.Millisecond, Value: h * 0.9},
							{At: 960 * time.Millisecond, Value: h * 0.45},
						}, ui.KeyframeOptions{Repeat: ui.RepeatForever, Delay: time.Duration(i) * 130 * time.Millisecond})
						bar.Style(s.Height(func() s.Length { return s.Px(phase.Get()) }))
					} else {
						bar.Style(s.Height(h))
					}
				}
			})
		})
		btn := components.IconButton(th, "播放歌曲", icons.Play, th.TextMain).
			Disabled(play == nil).
			Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Width(36), s.Height(32),
				s.Dynamic(func() s.Attr {
					if isCurrent() {
						return s.Opacity(1)
					}
					return s.Opacity(0)
				}),
				s.GroupHover(s.Opacity(1)),
				s.GroupFocusWithin(s.Opacity(1)),
			)
		btn.OnClick(func() {
			if play != nil {
				play()
			}
		})
	})
}

func renderSongSkeleton(th *theme.Theme) {
	ui.Column().Label("正在加载推荐").Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
		for i := 0; i < 3; i++ {
			ui.Row().Style(s.Width(s.Fill), s.Height(songRowHeight), s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(44), s.Height(44), s.Radius(8), s.Background(th.ActiveBg))
				ui.Column().Style(s.Grow(1), s.Gap(9)).Children(func() {
					ui.Box().Style(s.Width(160), s.Height(12), s.Radius(4), s.Background(th.ActiveBg))
					ui.Box().Style(s.Width(100), s.Height(10), s.Radius(4), s.Background(th.HoverBg))
				})
			})
		}
	})
}

// renderSongColumnHeader is the Apple-style table head above a song
// list; its columns mirror the row geometry exactly.
func renderSongColumnHeader(th *theme.Theme) {
	label := func(text string, width float32, end bool) {
		st := s.Of(s.FontSize(11), s.FontWeight(s.Bold), s.LetterSpacing(1.2), s.TextColor(th.TextMuted), s.SingleLine(true))
		if width > 0 {
			st = s.Of(st, s.Width(width), s.NoShrink(true))
		} else {
			st = s.Of(st, s.Grow(1), s.MinWidth(0))
		}
		if end {
			st = s.Of(st, s.TextAlign(s.End))
		}
		ui.Text(text).Style(st)
	}
	ui.Row().Style(
		s.Width(s.Fill), s.NoShrink(true), s.Padding(4, 12, 8, 12), s.Align(s.Center),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(th.Border),
	).Children(func() {
		ui.Show(func() bool { return components.PageContentWidth() >= 480 }, func() {
			label("#", 36, false)
		})
		ui.Box().Style(s.Width(56), s.NoShrink(true))
		label("歌曲", 0, false)
		ui.Show(func() bool { return components.PageContentWidth() >= 560 }, func() {
			label("时长", 52, true)
		})
		ui.Box().Style(s.Width(96), s.NoShrink(true))
	})
}

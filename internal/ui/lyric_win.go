package ui

import (
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/lyric"
	"musicgo/internal/player"
	"musicgo/internal/store"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

// DesktopLyricWindow manages the independent floating GPU desktop lyric window.
type DesktopLyricWindow struct {
	mu            sync.RWMutex
	win           *mygo.Window
	eng           *player.Engine
	th            *theme.Theme
	configMgr     *store.ConfigManager
	parsed        *lyric.ParsedLyric
	locked        bool
	fontSize      float32
	opacity       float32
	color         string
	inactiveColor string
	redraw        func()

	ver         *ui.Signal[uint64]
	bumpPending atomic.Bool
}

// NewDesktopLyricWindow creates the desktop lyric window manager.
func NewDesktopLyricWindow(eng *player.Engine, th *theme.Theme, cm *store.ConfigManager) *DesktopLyricWindow {
	d := &DesktopLyricWindow{
		eng:           eng,
		th:            th,
		configMgr:     cm,
		fontSize:      22,
		opacity:       0.9,
		color:         "#FA586A",
		inactiveColor: "#CBD1DC",
		ver:           ui.NewSignal[uint64](0),
	}
	if cm != nil {
		cfg := cm.Get().DesktopLyric
		if cfg.FontSize > 0 {
			d.fontSize = float32(cfg.FontSize)
		}
		if cfg.Opacity > 0 {
			d.opacity = float32(cfg.Opacity)
		}
		d.fontSize = max(16, min(d.fontSize, 32))
		if validLyricColor(cfg.ColorPrimary) {
			d.color = cfg.ColorPrimary
		}
		if validLyricColor(cfg.ColorInactive) {
			d.inactiveColor = cfg.ColorInactive
		}
		d.locked = cfg.Lock
	}
	eng.AddStateChangeListener(func(player.State) { d.requestRedraw() })
	eng.AddPlaybackListener(d.requestRedraw)
	return d
}

func validLyricColor(value string) bool {
	if len(value) != 7 || value[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(value[1:], 16, 24)
	return err == nil
}

func (d *DesktopLyricWindow) changeFont(delta float32) {
	d.mu.Lock()
	d.fontSize = max(16, min(32, d.fontSize+delta))
	size, win := d.fontSize, d.win
	d.mu.Unlock()
	if d.configMgr != nil {
		_ = d.configMgr.UpdateAsync(func(cfg *store.AppConfig) { cfg.DesktopLyric.FontSize = float64(size) })
	}
	if win != nil {
		w, h := win.Size()
		minHeight := max(136, int(size*2)+76)
		if h < minHeight {
			win.SetSize(w, minHeight)
		}
	}
	d.requestRedraw()
}

func (d *DesktopLyricWindow) changeColor(inactive bool) {
	colors := []string{"#FA586A", "#5B8DFF", "#52C9A1", "#F5CA70", "#FFFFFF"}
	d.mu.Lock()
	current := d.color
	if inactive {
		current = d.inactiveColor
	}
	next := 0
	for i, color := range colors {
		if strings.EqualFold(current, color) {
			next = (i + 1) % len(colors)
			break
		}
	}
	color := colors[next]
	if inactive {
		d.inactiveColor = color
	} else {
		d.color = color
	}
	d.mu.Unlock()
	if d.configMgr != nil {
		_ = d.configMgr.UpdateAsync(func(cfg *store.AppConfig) {
			if inactive {
				cfg.DesktopLyric.ColorInactive = color
			} else {
				cfg.DesktopLyric.ColorPrimary = color
			}
		})
	}
	d.requestRedraw()
}

// SetTheme changes the colors the window draws with.
func (d *DesktopLyricWindow) SetTheme(th *theme.Theme) {
	if th == nil {
		return
	}
	d.mu.Lock()
	d.th = th
	d.mu.Unlock()
	d.requestRedraw()
}

// SetLyric updates the active lyric for rendering.
func (d *DesktopLyricWindow) SetLyric(parsed *lyric.ParsedLyric) {
	d.mu.Lock()
	d.parsed = parsed
	d.mu.Unlock()
	d.requestRedraw()
}

// IsVisible reports whether the desktop lyric window is shown.
func (d *DesktopLyricWindow) IsVisible() bool {
	d.mu.RLock()
	win := d.win
	d.mu.RUnlock()
	return win != nil && win.IsVisible()
}

// Show creates and displays the floating desktop lyric window.
func (d *DesktopLyricWindow) Show() {
	mygo.RunOnMain(func() {
		d.mu.RLock()
		win := d.win
		d.mu.RUnlock()
		if win == nil || win.IsDestroyed() {
			cfg := store.DesktopLyricCfg{}
			if d.configMgr != nil {
				cfg = d.configMgr.Get().DesktopLyric
			}
			w := cfg.Width
			if w <= 0 {
				w = 760
			}
			d.mu.RLock()
			fontSize := d.fontSize
			d.mu.RUnlock()
			minHeight := max(136, int(fontSize*2)+76)
			w = max(w, 360)
			h := max(cfg.Height, minHeight)

			win = mygo.NewWindow(mygo.WindowOptions{
				Title:         "Desktop Lyric",
				Width:         w,
				Height:        h,
				MinWidth:      360,
				MinHeight:     minHeight,
				Frameless:     true,
				AlwaysOnTop:   true,
				Transparent:   true,
				Panel:         true,
				DisableShadow: true,
				Hidden:        true,
				Content:       ui.View(d.view),
			})
			d.mu.Lock()
			d.win = win
			d.mu.Unlock()
			win.OnClosed(func() {
				d.mu.Lock()
				d.win = nil
				d.mu.Unlock()
				d.visibilityChanged()
			})
		}
		win.ShowInactive()
		d.visibilityChanged()
	})
}

// Hide hides the desktop lyric window.
func (d *DesktopLyricWindow) Hide() {
	mygo.RunOnMain(func() {
		d.mu.RLock()
		win := d.win
		d.mu.RUnlock()
		if win != nil {
			win.Hide()
		}
		d.visibilityChanged()
	})
}

// Toggle toggles the desktop lyric window.
func (d *DesktopLyricWindow) Toggle() {
	mygo.RunOnMain(func() {
		if d.IsVisible() {
			d.Hide()
		} else {
			d.Show()
		}
	})
}

func (d *DesktopLyricWindow) visibilityChanged() {
	visible := d.IsVisible()
	if d.configMgr != nil {
		_ = d.configMgr.UpdateAsync(func(cfg *store.AppConfig) { cfg.DesktopLyric.Enabled = visible })
	}
	if d.redraw != nil {
		d.redraw()
	}
	d.requestRedraw()
}

type desktopLyricSnap struct {
	parsed        *lyric.ParsedLyric
	fontSize      float32
	opacity       float32
	lyricColor    s.Color
	inactiveColor s.Color
	locked        bool
	th            *theme.Theme
	title         string
	line1         string
	line2         string
	current       lyric.Line
	pos           float64
	playing       bool
}

func (d *DesktopLyricWindow) snapshot() desktopLyricSnap {
	pos := d.eng.Position()
	d.mu.RLock()
	snap := desktopLyricSnap{
		parsed:        d.parsed,
		fontSize:      d.fontSize,
		opacity:       d.opacity,
		lyricColor:    s.Hex(d.color),
		inactiveColor: s.Hex(d.inactiveColor),
		locked:        d.locked,
		th:            d.th,
		pos:           pos,
		playing:       d.eng.State() == player.StatePlaying,
		title:         "MusicGo",
		line1:         "MusicGo 原生桌面歌词",
		line2:         "等待播放",
	}
	d.mu.RUnlock()

	if song := d.eng.CurrentSong(); song != nil {
		snap.title = song.Title
		if song.Artist != "" {
			snap.title += " · " + song.Artist
		}
		snap.line1, snap.line2 = song.Title, "暂无歌词"
	}
	if snap.parsed != nil && len(snap.parsed.Lines) > 0 {
		snap.line2 = ""
		idx := snap.parsed.FindCurrentIndex(pos)
		if idx >= 0 && idx < len(snap.parsed.Lines) {
			snap.current = snap.parsed.Lines[idx]
			snap.line1 = snap.current.Text
			if idx+1 < len(snap.parsed.Lines) {
				snap.line2 = snap.parsed.Lines[idx+1].Text
			}
		}
	}
	return snap
}

// view builds the GPU desktop lyric UI once when the window opens.
func (d *DesktopLyricWindow) view() {
	c := ui.Current()
	tick := ui.NewSignal[uint64](0)

	snapMemo := ui.NewMemoFunc(func() desktopLyricSnap {
		_ = d.ver.Get()
		_ = tick.Get()
		return d.snapshot()
	}, nil)

	// Schedule next word/line tick while playing.
	ui.Watch(func() uint64 {
		return d.ver.Get() + tick.Get()*31
	}, func(_, _ uint64) {
		snap := d.snapshot()
		if !snap.playing || snap.parsed == nil || len(snap.parsed.Lines) == 0 {
			return
		}
		pos := snap.pos
		idx := snap.parsed.FindCurrentIndex(pos)
		if idx < 0 || idx >= len(snap.parsed.Lines) {
			return
		}
		next := math.Inf(1)
		cur := snap.parsed.Lines[idx]
		for _, word := range cur.Words {
			start := float64(word.TimeMs) / 1000
			if start > pos {
				next = min(next, start-pos)
			} else if pos < start+float64(word.DurationMs)/1000 {
				next = min(next, 1.0/60)
			}
		}
		if idx+1 < len(snap.parsed.Lines) {
			until := float64(snap.parsed.Lines[idx+1].TimeMs)/1000 - pos
			if until > 0 {
				next = min(next, until)
			}
		}
		if !math.IsInf(next, 1) {
			delay := max(time.Millisecond, time.Duration(next/max(d.eng.Speed(), 0.5)*float64(time.Second)))
			cancel := c.After(delay, func() {
				tick.Set(tick.Peek() + 1)
			})
			ui.OnCleanup(cancel)
		}
	})

	// Apply fixed dark theme for the floating plate.
	ui.Effect(func() {
		snap := snapMemo.Get()
		palette := theme.DarkTheme().ToMyGoTheme()
		if snap.th != nil {
			palette.Font = snap.th.ToMyGoTheme().Font
		}
		c.SetTheme(palette)
	})
	c.Root().Style(s.Background(s.Transparent), s.Radius(12), s.Overflow(s.Clip))

	primary, inactive := s.Hex("#ffffff"), s.Hex("#cbd1dc")

	iconButton := func(key string, labelFn func() string, iconFn func() *ui.SVG, action func()) {
		b := ui.ButtonBase().Key(key).Label(labelFn).Tooltip(labelFn).Style(
			s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(7),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.RGBA(255, 255, 255, 0.14))),
		)
		b.Children(func() { ui.Icon(iconFn).Style(s.Width(15), s.Height(15), s.TextColor(primary)) })
		b.OnClick(action)
	}
	staticIconButton := func(label string, icon *ui.SVG, action func()) {
		iconButton(label, func() string { return label }, func() *ui.SVG { return icon }, action)
	}
	textButton := func(label, text string, action func()) {
		b := ui.ButtonBase().Key(label).Label(label).Tooltip(label).Style(
			s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(7),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.RGBA(255, 255, 255, 0.14))),
		)
		b.Children(func() { ui.Text(text).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(primary)) })
		b.OnClick(action)
	}

	ui.Column().Label("桌面歌词面板").Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Background(func() s.Color {
			op := snapMemo.Get().opacity
			return s.RGBA(20, 23, 29, max(float32(0.86), min(op, 1)))
		}),
		s.Radius(12), s.BorderWidth(1), s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
		s.Gap(6), s.Padding(8, 14, 12),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(28), s.NoShrink(true), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.DynamicOn(func() bool { return snapMemo.Get().locked }, func(locked bool) {
				handle := ui.Row().Label("拖动桌面歌词").Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Align(s.Center))
				if !locked {
					handle.DragWindow().Style(s.Cursor(s.CursorGrab))
				}
				handle.Children(func() {
					ui.Text(func() string { return snapMemo.Get().title }).
						Style(s.FontSize(12), s.TextColor(inactive), s.SingleLine(true), s.Ellipsis("…"))
				})
			})
			staticIconButton("桌面歌词上一曲", icons.SkipLeft, d.eng.Prev)
			iconButton("desktop_play_toggle",
				func() string {
					if snapMemo.Get().playing {
						return "桌面歌词暂停"
					}
					return "桌面歌词播放"
				},
				func() *ui.SVG {
					if snapMemo.Get().playing {
						return icons.Pause
					}
					return icons.Play
				},
				d.eng.TogglePlay,
			)
			staticIconButton("桌面歌词下一曲", icons.SkipRight, d.eng.Next)
			textButton("缩小歌词字号", "A−", func() { d.changeFont(-2) })
			textButton("放大歌词字号", "A+", func() { d.changeFont(2) })
			textButton("切换歌词默认颜色", "未", func() { d.changeColor(true) })
			textButton("切换歌词高亮颜色", "高", func() { d.changeColor(false) })
			iconButton("desktop_lock_toggle",
				func() string {
					if snapMemo.Get().locked {
						return "解锁桌面歌词位置"
					}
					return "锁定桌面歌词位置"
				},
				func() *ui.SVG {
					if snapMemo.Get().locked {
						return icons.LockClosed
					}
					return icons.LockOpen
				},
				func() {
					d.mu.Lock()
					d.locked = !d.locked
					locked := d.locked
					d.mu.Unlock()
					if d.configMgr != nil {
						_ = d.configMgr.UpdateAsync(func(cfg *store.AppConfig) { cfg.DesktopLyric.Lock = locked })
					}
					d.requestRedraw()
				},
			)
			staticIconButton("关闭桌面歌词", icons.Close, d.Hide)
		})

		ui.DynamicOn(func() bool { return snapMemo.Get().locked }, func(locked bool) {
			body := ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(5))
			if !locked {
				body.DragWindow()
			}
			body.Children(func() {
				ui.Box().Label("桌面歌词当前行").Style(s.Width(s.Fill)).Children(func() {
					ui.Show(func() bool { return len(snapMemo.Get().current.Words) > 0 }, func() {
						ui.Spans(func() []ui.Span {
							snap := snapMemo.Get()
							spans := make([]ui.Span, 0, len(snap.current.Words))
							for _, word := range snap.current.Words {
								spans = append(spans, ui.Span{
									Text:  word.Text,
									Style: s.TextColor(snap.inactiveColor.Mix(snap.lyricColor, word.Progress(snap.pos))),
								})
							}
							return spans
						}).Label(func() string { return snapMemo.Get().line1 }).Style(
							s.Width(s.Fill), s.TextAlign(s.Center),
							s.FontSize(func() float32 { return snapMemo.Get().fontSize }),
							s.FontWeight(s.Bold), s.SingleLine(true), s.Ellipsis("…"),
						)
					}, func() {
						ui.Text(func() string { return snapMemo.Get().line1 }).Style(
							s.Width(s.Fill), s.TextAlign(s.Center),
							s.FontSize(func() float32 { return snapMemo.Get().fontSize }),
							s.FontWeight(s.Bold),
							s.TextColor(func() s.Color { return snapMemo.Get().lyricColor }),
							s.SingleLine(true), s.Ellipsis("…"),
						)
					})
				})

				ui.Show(func() bool { return snapMemo.Get().line2 != "" }, func() {
					ui.Box().Label("桌面歌词下一行").Style(s.Width(s.Fill)).Children(func() {
						ui.Text(func() string { return snapMemo.Get().line2 }).Style(
							s.Width(s.Fill), s.TextAlign(s.Center),
							s.FontSize(func() float32 { return snapMemo.Get().fontSize * 0.7 }),
							s.TextColor(func() s.Color { return snapMemo.Get().inactiveColor }),
							s.SingleLine(true), s.Ellipsis("…"),
						)
					})
				})
			})
		})
	})
}

func (d *DesktopLyricWindow) requestRedraw() {
	d.mu.RLock()
	win := d.win
	d.mu.RUnlock()
	if win == nil {
		return
	}
	if d.bumpPending.CompareAndSwap(false, true) {
		win.Update(func() {
			d.bumpPending.Store(false)
			d.ver.Set(d.ver.Peek() + 1)
		})
	}
}

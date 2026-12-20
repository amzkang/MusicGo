package ui

import (
	"context"
	"log"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/download"
	"musicgo/internal/lyric"
	"musicgo/internal/player"
	"musicgo/internal/plugin"
	"musicgo/internal/store"
	"musicgo/internal/ui/anim"
	"musicgo/internal/ui/components"
	"musicgo/internal/ui/theme"
	"musicgo/internal/ui/views"
)

const (
	bitData uint32 = 1 << iota
	bitSong
	bitPlayState
	bitPlayback
	bitLyric
	bitTheme
	bitWindowState
)

// App is the root application state and controller for MusicGo.
type App struct {
	Theme        *theme.Theme
	Player       *player.Engine
	PluginMgr    *plugin.Manager
	Store        *store.Store
	ConfigMgr    *store.ConfigManager
	DesktopLyric *DesktopLyricWindow
	Images       *ImageCache

	// Invalidate / updater schedule main-thread signal flushes.
	Invalidate func()

	mu          sync.RWMutex
	updater     func(func())
	pendingMask atomic.Uint32
	flushQueued atomic.Bool

	// Reactive UI signals
	SelectedNav         *ui.Signal[string]
	SelectedPlaylistID  *ui.Signal[string]
	ShowFullScreenLyric *ui.Signal[bool]
	largeLyric          *ui.Signal[bool]
	ShowAccountMenu     *ui.Signal[bool]
	zoom                *ui.Signal[int]
	maximizedSig        *ui.Signal[bool]
	fullScreenSig       *ui.Signal[bool]
	desktopLyricVisible *ui.Signal[bool]
	themeSeq            *ui.Signal[uint64]
	songVer             *ui.Signal[uint64]
	playStateVer        *ui.Signal[uint64]
	playbackVer         *ui.Signal[uint64]
	lyricVer            *ui.Signal[uint64]
	dataVer             *ui.Signal[uint64]
	lyricMoving         *ui.Signal[bool]
	// lyricExpand is the container-transform progress: 0 = player
	// capsule, 1 = full lyric page. Created in View.
	lyricExpand *ui.Animated

	lastNav     string
	lastPageKey string
	pageDir     int

	// View states
	HeaderState       components.HeaderState
	SearchState       *views.SearchViewState
	PlaylistState     *views.PlaylistViewState
	RecommendState    *views.RecommendViewState
	PersonalizedState *views.PersonalizedPageState
	PluginState       *views.PluginManagerViewState
	SettingsState     *views.SettingsViewState
	DownloadState     *views.DownloadViewState
	DownloadMgr       *download.Manager
	BarState          components.PlayerBarState
	AccountState      *views.AccountViewState

	// Full-screen Lyric Mode
	largeLyricState components.LargeLyricState
	lyricBackdrop   components.LyricBackdropState
	artworkSwipe    artworkSwipeState

	// Active lyrics
	lyricMu     sync.RWMutex
	activeLyric *lyric.ParsedLyric
	lastSongID  string
	lyricSeq    uint64
	lyricCancel context.CancelFunc
	closing     bool
	closeOnce   sync.Once
	sessionStop chan struct{}
	sessionDone chan struct{}

	// Window management callbacks
	OnMin        func()
	OnMax        func()
	OnClose      func()
	IsMaximized  func() bool
	IsFullScreen func() bool

	// Global shortcut callbacks
	HotkeyStatus          func() (string, string)
	ToggleGlobalShortcuts func(enabled bool)
}

// NewApp creates the main UI application state.
func NewApp(
	eng *player.Engine,
	pm *plugin.Manager,
	st *store.Store,
	cm *store.ConfigManager,
	dl *download.Manager,
) *App {
	_ = cm.UpdateAsync(func(cfg *store.AppConfig) { cfg.DesktopLyric.Enabled = false })
	cfg := cm.Get()
	th := theme.FromConfig(cfg)
	platform := activePlatform(cfg)
	th.SetPlatformAccent(platform)
	if pm != nil {
		pm.SetDiscoveryPlatform(platform)
	}

	deskLyric := NewDesktopLyricWindow(eng, th, cm)

	desktopVisibleSig := ui.NewSignal(false)
	barState := components.NewPlayerBarState(eng.Volume())
	barState.DesktopLyricsVisible = desktopVisibleSig

	app := &App{
		Theme:               th,
		Player:              eng,
		PluginMgr:           pm,
		Store:               st,
		ConfigMgr:           cm,
		DesktopLyric:        deskLyric,
		SelectedNav:         ui.NewSignal("recommend"),
		SelectedPlaylistID:  ui.NewSignal("favorites"),
		ShowFullScreenLyric: ui.NewSignal(false),
		largeLyric:          ui.NewSignal(false),
		ShowAccountMenu:     ui.NewSignal(false),
		zoom:                ui.NewSignal(0),
		maximizedSig:        ui.NewSignal(false),
		fullScreenSig:       ui.NewSignal(false),
		desktopLyricVisible: desktopVisibleSig,
		themeSeq:            ui.NewSignal[uint64](0),
		songVer:             ui.NewSignal[uint64](0),
		playStateVer:        ui.NewSignal[uint64](0),
		playbackVer:         ui.NewSignal[uint64](0),
		lyricVer:            ui.NewSignal[uint64](0),
		dataVer:             ui.NewSignal[uint64](0),
		lyricMoving:         ui.NewSignal(false),
		HeaderState: components.HeaderState{
			SearchQuery: ui.NewSignal(""),
		},
		SearchState:       views.NewSearchViewState(),
		PlaylistState:     views.NewPlaylistViewState(),
		RecommendState:    views.NewRecommendViewState(),
		PersonalizedState: views.NewPersonalizedPageState(cm),
		PluginState:       views.NewPluginManagerViewState(),
		SettingsState:     views.NewSettingsViewState(),
		DownloadState:     views.NewDownloadViewState(),
		AccountState:      views.NewAccountViewState(),
		BarState:          barState,
	}
	app.HeaderState.Maximized = app.maximizedSig
	app.HeaderState.DataVer = app.dataVer

	deskLyric.redraw = func() {
		app.schedule(bitWindowState | bitData)
	}
	app.Images = NewImageCache(func() {
		app.requestRedraw()
	})

	// Listen to song change to auto-fetch lyric and save history
	eng.AddSongChangeListener(func(song *plugin.MusicItem) {
		if song == nil {
			app.Images.Pin("")
			app.lyricMu.Lock()
			app.lyricSeq++
			if app.lyricCancel != nil {
				app.lyricCancel()
				app.lyricCancel = nil
			}
			app.activeLyric = nil
			app.lastSongID = ""
			app.lyricMu.Unlock()
			if app.DesktopLyric != nil {
				app.DesktopLyric.SetLyric(nil)
			}
			app.schedule(bitSong | bitLyric | bitPlayState)
			return
		}
		app.Images.Pin(song.Artwork)
		state := eng.State()
		if st != nil && (state == player.StateLoading || state == player.StatePlaying) {
			s := song.Clone()
			st.RunAsync(func() error { return st.AddHistory(s) }, app.requestRedraw)
		}
		app.startLyricForSong(*song)
		app.schedule(bitSong | bitLyric | bitPlayState)
	})

	eng.AddStateChangeListener(func(player.State) {
		app.schedule(bitPlayState)
	})

	eng.AddPlaybackListener(func() {
		app.schedule(bitPlayback)
	})

	if mode := player.Mode(cfg.PlaybackMode); mode >= player.ModeSequence && mode <= player.ModeShuffle {
		eng.SetMode(mode)
	}
	if cfg.PlaybackQueue != nil {
		q := cfg.PlaybackQueue
		eng.RestoreSession(player.PlaybackSession{Songs: q.Songs, Index: q.Index, Mode: player.Mode(cfg.PlaybackMode), PositionMs: q.PositionMs, ShuffleHistory: q.ShuffleHistory, ShuffleCursor: q.ShuffleCursor, ShuffleCandidate: q.ShuffleCandidate, NextIndices: q.NextIndices})
	} else if st != nil {
		favs, _ := st.ListFavorites()
		if len(favs) > 0 {
			eng.LoadQueue(favs, 0)
		} else {
			hist, _ := st.ListHistory()
			if len(hist) > 0 {
				eng.LoadQueue(hist, 0)
			}
		}
	}
	if song := eng.CurrentSong(); song != nil {
		app.Images.Pin(song.Artwork)
		app.startLyricForSong(*song)
	}

	if dl == nil {
		dl = download.NewManager(pm, st, cm)
	}
	app.DownloadMgr = dl
	dl.OnUpdate(func() {
		app.requestRedraw()
	})

	app.RecommendState.Load(pm, app.requestRedraw)
	app.startSessionPersistence()
	return app
}

func (app *App) signals() components.PlaybackSignals {
	return components.PlaybackSignals{
		SongVer:      app.songVer,
		PlayStateVer: app.playStateVer,
		PlaybackVer:  app.playbackVer,
		LyricVer:     app.lyricVer,
		DataVer:      app.dataVer,
	}
}

// SetUpdater wires main-thread batched updates (typically mainWindow.Update).
func (app *App) SetUpdater(fn func(func())) {
	app.mu.Lock()
	app.updater = fn
	app.mu.Unlock()
	if app.Images != nil {
		app.Images.SetUpdater(fn)
	}
	if fn != nil && app.pendingMask.Load() != 0 {
		app.triggerFlush()
	}
}

// SetInvalidate retains compatibility with callers that pass a simple redraw func.
func (app *App) SetInvalidate(fn func()) {
	app.mu.Lock()
	app.Invalidate = fn
	app.mu.Unlock()
}

func (app *App) schedule(bits uint32) {
	app.pendingMask.Or(bits)
	app.triggerFlush()
}

func (app *App) triggerFlush() {
	app.mu.RLock()
	updater := app.updater
	inv := app.Invalidate
	app.mu.RUnlock()

	if updater != nil {
		if app.flushQueued.CompareAndSwap(false, true) {
			updater(func() {
				app.flushQueued.Store(false)
				app.flushSignals()
			})
		}
		return
	}
	if inv != nil {
		inv()
	}
}

func (app *App) flushSignals() {
	mask := app.pendingMask.Swap(0)
	if mask == 0 {
		return
	}
	if mask&bitTheme != 0 {
		app.themeSeq.Set(app.themeSeq.Peek() + 1)
	}
	if mask&bitSong != 0 {
		app.songVer.Set(app.songVer.Peek() + 1)
	}
	if mask&bitPlayState != 0 {
		app.playStateVer.Set(app.playStateVer.Peek() + 1)
	}
	if mask&bitPlayback != 0 {
		app.playbackVer.Set(app.playbackVer.Peek() + 1)
	}
	if mask&bitLyric != 0 {
		app.lyricVer.Set(app.lyricVer.Peek() + 1)
	}
	if mask&bitData != 0 {
		app.dataVer.Set(app.dataVer.Peek() + 1)
	}
	if mask&bitWindowState != 0 {
		if app.IsMaximized != nil {
			app.maximizedSig.Set(app.IsMaximized())
		}
		if app.IsFullScreen != nil {
			app.fullScreenSig.Set(app.IsFullScreen())
		}
		if app.DesktopLyric != nil {
			app.desktopLyricVisible.Set(app.DesktopLyric.IsVisible())
		}
	}
}

// NotifyWindowState updates window maximize / fullscreen / desktop-lyric signals.
func (app *App) NotifyWindowState() {
	app.schedule(bitWindowState)
}

func (app *App) requestRedraw() {
	app.schedule(bitData)
}

// ActiveLyric returns the lyric of the song that plays, if it has one.
func (app *App) ActiveLyric() *lyric.ParsedLyric {
	app.lyricMu.RLock()
	defer app.lyricMu.RUnlock()
	return app.activeLyric
}

func (app *App) setActiveLyric(parsed *lyric.ParsedLyric) {
	app.lyricMu.Lock()
	app.activeLyric = parsed
	app.lyricMu.Unlock()
}

func activePlatform(cfg store.AppConfig) string {
	if cfg.LibraryMode == "local" {
		return ""
	}
	return cfg.AccountPlatform
}

// ApplyTheme switches the interface to the theme the configuration names.
func (app *App) ApplyTheme() {
	cfg := app.ConfigMgr.SettingsSnapshot()
	th := theme.FromConfig(cfg)
	th.SetPlatformAccent(activePlatform(cfg))
	app.mu.Lock()
	app.Theme = th
	app.mu.Unlock()
	if app.DesktopLyric != nil {
		app.DesktopLyric.SetTheme(th)
	}
	app.schedule(bitTheme | bitData)
}

func (app *App) currentTheme() *theme.Theme {
	app.mu.RLock()
	defer app.mu.RUnlock()
	return app.Theme
}

// ToggleTheme switches between the light and the dark theme, and keeps the
// choice in the configuration.
func (app *App) ToggleTheme() {
	if app.currentTheme().IsDark() {
		_ = app.ConfigMgr.UpdateAsync(func(c *store.AppConfig) { c.SelectTheme("light") })
	} else {
		_ = app.ConfigMgr.UpdateAsync(func(c *store.AppConfig) { c.SelectTheme("dark") })
	}
	app.ApplyTheme()
}

func (app *App) beginLyric(song plugin.MusicItem) (context.Context, uint64) {
	app.lyricMu.Lock()
	defer app.lyricMu.Unlock()
	if app.lyricCancel != nil {
		app.lyricCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	app.lyricCancel = cancel
	app.lyricSeq++
	app.lastSongID = string(song.Key())
	app.activeLyric = nil
	if app.closing {
		cancel()
	}
	if app.DesktopLyric != nil {
		app.DesktopLyric.SetLyric(nil)
	}
	return ctx, app.lyricSeq
}

func (app *App) startLyricForSong(song plugin.MusicItem) {
	ctx, seq := app.beginLyric(song)
	go app.fetchLyric(ctx, seq, song.Clone())
}

func (app *App) fetchLyricForSong(song plugin.MusicItem) {
	ctx, seq := app.beginLyric(song)
	app.fetchLyric(ctx, seq, song.Clone())
}

func (app *App) fetchLyric(ctx context.Context, seq uint64, song plugin.MusicItem) {
	raw := song.RawLrc
	if raw == "" {
		raw = song.Lyric
	}
	parsed := lyric.ParseSources(raw, "", song.LxLrc)
	if len(parsed.Lines) > 0 && !app.publishLyric(ctx, seq, song, parsed) {
		return
	}
	if !parsed.HasWordTiming() && app.PluginMgr != nil && song.Platform != "" && song.Platform != "local" {
		if result, err := app.PluginMgr.GetLyric(ctx, song); err == nil && result != nil {
			if result.RawLrc != "" {
				raw = result.RawLrc
			}
			if raw != "" || result.LxLrc != "" {
				parsed = lyric.ParseSources(raw, result.Translation, result.LxLrc)
			}
		}
	}
	if len(parsed.Lines) == 0 {
		parsed = nil
	}
	app.publishLyric(ctx, seq, song, parsed)
	app.lyricMu.Lock()
	if seq == app.lyricSeq && app.lyricCancel != nil {
		app.lyricCancel()
		app.lyricCancel = nil
	}
	app.lyricMu.Unlock()
}

func (app *App) publishLyric(ctx context.Context, seq uint64, song plugin.MusicItem, parsed *lyric.ParsedLyric) bool {
	app.lyricMu.Lock()
	if app.closing || ctx.Err() != nil || seq != app.lyricSeq || app.lastSongID != string(song.Key()) {
		app.lyricMu.Unlock()
		return false
	}
	app.activeLyric = parsed
	if app.DesktopLyric != nil {
		app.DesktopLyric.SetLyric(parsed)
	}
	app.lyricMu.Unlock()
	app.schedule(bitLyric)
	return true
}

func (app *App) Close() {
	app.closeOnce.Do(func() {
		app.SetUpdater(nil)
		app.SetInvalidate(nil)
		if app.SearchState != nil {
			app.SearchState.Close()
		}
		if app.Images != nil {
			app.Images.Close()
		}
		if app.sessionStop != nil {
			close(app.sessionStop)
			<-app.sessionDone
		}
		app.saveSession()
		if app.PersonalizedState != nil {
			app.PersonalizedState.Data.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = app.PersonalizedState.Data.Wait(ctx)
			cancel()
		}
		app.lyricMu.Lock()
		app.closing = true
		app.lyricSeq++
		if app.lyricCancel != nil {
			app.lyricCancel()
		}
		app.lyricMu.Unlock()
		if app.DownloadMgr != nil {
			app.DownloadMgr.Close()
			if message := app.DownloadMgr.PersistenceError(); message != "" {
				log.Printf("MusicGo download records save: %s", message)
			}
		}
		if app.ConfigMgr != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := app.ConfigMgr.Flush(ctx); err != nil {
				log.Printf("MusicGo config save: %v", err)
			}
		}
	})
}

// View builds the retained MyGo 1.0 native GPU UI tree once when the window opens.
func (app *App) View() {
	c := ui.Current()
	sizeReader := c.Size()

	// Sync discovery platform / theme when config or plugins change.
	ui.Watch(app.dataVer.Get, func(_, _ uint64) {
		if app.PluginMgr != nil && app.PluginMgr.SetDiscoveryPlatform(activePlatform(app.ConfigMgr.SettingsSnapshot())) {
			app.ApplyTheme()
			if snap := app.SearchState.Snapshot(); snap.Query != "" {
				app.SearchState.PerformSearch(app.PluginMgr, snap.Query, snap.Tab, app.requestRedraw)
			}
		}
		app.AccountState.MaybeRefresh(app.PluginMgr, app.ConfigMgr, app.requestRedraw)
	})

	// Zoom shortcuts
	zoomLevels := [...]float32{0.8, 0.9, 1, 1.1, 1.25, 1.5}
	zoomIn := func() { app.zoom.Set(min(app.zoom.Peek()+1, len(zoomLevels)-3)) }
	ui.Shortcut(ui.Cmd, ui.KeyEqual, zoomIn)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual, zoomIn)
	ui.Shortcut(ui.Cmd, ui.KeyMinus, func() { app.zoom.Set(max(app.zoom.Peek()-1, -2)) })
	ui.Shortcut(ui.Cmd, ui.Key0, func() { app.zoom.Set(0) })
	ui.Effect(func() {
		c.SetZoom(zoomLevels[app.zoom.Get()+2])
	})

	// Escape closes full-screen lyrics
	ui.Show(app.ShowFullScreenLyric, func() {
		ui.Shortcut(0, ui.KeyEscape, func() { app.ShowFullScreenLyric.Set(false) })
	})

	// Track window corner radius
	radiusMemo := ui.NewMemo(func() float32 {
		if runtime.GOOS == "windows" || app.maximizedSig.Get() || app.fullScreenSig.Get() {
			return 0
		}
		return 16
	})

	c.Root().Style(
		style.Background(style.Transparent),
		style.Overflow(style.Clip),
		style.Dynamic(func() style.Attr { return style.Radius(radiusMemo.Get()) }),
	)

	// Container transform progress, shared by the expanding lyric
	// container, the travelling artwork and the staged fades.
	app.lyricExpand = ui.NewAnimated(0, anim.Immersive)
	if app.ShowFullScreenLyric.Peek() {
		app.lyricExpand.Jump(1)
	}
	ui.Watch(app.ShowFullScreenLyric.Get, func(open, prev bool) {
		if open == prev || c.Preferences().ReduceMotion {
			if c.Preferences().ReduceMotion {
				if open {
					app.lyricExpand.Jump(1)
				} else {
					app.lyricExpand.Jump(0)
				}
			}
			return
		}
		if open {
			app.lyricExpand.Animate(1, anim.Immersive)
		} else {
			app.lyricExpand.Animate(0, anim.ImmersiveClose)
		}
	})

	// Track immersive lyric sheet slide animation
	ui.Watch(app.ShowFullScreenLyric.Get, func(open, prev bool) {
		if open == prev {
			return
		}
		if open && app.largeLyric.Peek() {
			app.largeLyricState = components.LargeLyricState{}
		}
		if c.Preferences().ReduceMotion {
			app.lyricMoving.Set(false)
			return
		}
		app.lyricMoving.Set(true)
		// A spring's Duration is its period, not its settle time; give
		// the container room to finish expanding before unmounting
		// the library (and to shrink home before hiding the sheet).
		settle := 900 * time.Millisecond
		if !open {
			settle = 780 * time.Millisecond
		}
		cancel := c.After(settle, func() {
			app.lyricMoving.Set(false)
		})
		ui.OnCleanup(cancel)
	})

	// Resizing settles the sheet and artwork into the new layout immediately.
	ui.Watch(sizeReader.Get, func(sz, prev ui.Size) {
		if prev.Width > 0 && sz != prev {
			c.DisableAnimations()
			app.lyricMoving.Set(false)
			if app.ShowFullScreenLyric.Peek() {
				app.lyricExpand.Jump(1)
			} else {
				app.lyricExpand.Jump(0)
			}
		}
	})

	// Remount the shell only on rare theme changes so static hover/glass colors stay exact.
	ui.DynamicOn(app.themeSeq.Get, func(_ uint64) {
		th := app.currentTheme()
		c.SetTheme(th.ToMyGoTheme())
		root := ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(th.Background), style.Overflow(style.Clip))
		root.Children(func() {
			// Library layer stays mounted while hidden only during the sheet slide transition.
			ui.Show(func() bool {
				return app.lyricMoving.Get() || !app.ShowFullScreenLyric.Get()
			}, func() {
				ui.Column().Key("library_layer").Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					app.renderLibrary(th)
					ui.Box().Style(
						style.Position(style.Absolute), style.Bottom(0), style.Left(0), style.Width(style.Fill),
						style.Height(func() style.Length { return style.Px(components.PlayerBarHeight()) }),
					).Children(func() {
						app.renderPlayerBar(th, false)
					})
					ui.Show(app.largeLyric, func() {
						app.renderTravellingArtwork(th, true)
					})
				})
			})

			// Input shield during lyric sheet slide/open
			ui.Show(func() bool {
				return app.lyricMoving.Get() || app.ShowFullScreenLyric.Get()
			}, func() {
				ui.Box().Key("lyric_input_shield").
					Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(style.Fill)).
					Focusable().AutoFocus().OnClick(func() {})
			})

			// Container transform: the lyric page is the player card
			// grown up. The container rect interpolates from the capsule
			// (bottom-center card) to the full window — position, size
			// and corner radius together — while the page content inside
			// stays at its final layout, revealed by the clip and faded
			// in during the second half. Closing runs it in reverse:
			// the page shrinks back into the capsule.
			expandRect := func() (ui.Rect, float32) {
				sz := sizeReader.Get()
				t := app.lyricExpand.Get()
				lerp := func(a, b float32) float32 { return a + (b-a)*t }
				cap := ui.Rect{
					X: components.PlayerCapsuleLeft(),
					Y: sz.Height - components.PlayerCapsuleBottom - components.PlayerCapsuleHeight,
					W: components.PlayerCapsuleWidth(),
					H: components.PlayerCapsuleHeight,
				}
				return ui.Rect{
					X: lerp(cap.X, 0), Y: lerp(cap.Y, 0),
					W: lerp(cap.W, sz.Width), H: lerp(cap.H, sz.Height),
				}, lerp(components.PlayerCardRadius, radiusMemo.Get())
			}
			stage := func(a, b float32) float32 {
				t := (app.lyricExpand.Get() - a) / (b - a)
				t = max(0, min(1, t))
				return t * t * (3 - 2*t)
			}
			sheet := ui.Box().Key("lyric_layer").PassThrough(func() bool {
				// At rest closed the container sits exactly over the
				// capsule; let clicks fall through to its controls.
				return !app.lyricMoving.Get() && !app.ShowFullScreenLyric.Get()
			}).Style(
				style.Position(style.Absolute), style.Overflow(style.Clip),
				style.Left(func() float32 { r, _ := expandRect(); return r.X }),
				style.Top(func() float32 { r, _ := expandRect(); return r.Y }),
				style.Width(func() float32 { r, _ := expandRect(); return r.W }),
				style.Height(func() float32 { r, _ := expandRect(); return r.H }),
				style.Radius(func() float32 { _, rad := expandRect(); return rad }),
				// Card-dark base, crossfading in over the capsule's
				// own controls in the first moments; the blurred-cover
				// backdrop then fades in over it as it grows.
				style.Background(func() style.Color {
					return style.Hex("#26211D").Alpha(stage(0, 0.18))
				}),
				style.Dynamic(func() style.Attr {
					if app.lyricMoving.Get() {
						return style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 48, Color: style.RGBA(0, 0, 0, 0.32)})
					}
					return style.Attr{}
				}),
			)
			sheet.Children(func() {
				ui.Show(func() bool {
					return app.lyricMoving.Get() || app.ShowFullScreenLyric.Get()
				}, func() {
					sigs := app.signals()
					// Content pinned to the final full-window layout,
					// counter-offset against the container so it does
					// not relayout while the container grows.
					ui.Box().Label("歌词整页").Style(
						style.Position(style.Absolute),
						style.Left(func() float32 { r, _ := expandRect(); return -r.X }),
						style.Top(func() float32 { r, _ := expandRect(); return -r.Y }),
						style.Width(func() float32 { return sizeReader.Get().Width }),
						style.Height(func() float32 { return sizeReader.Get().Height }),
					).Children(func() {
						ui.Box().Style(
							style.Position(style.Absolute), style.Top(0), style.Left(0),
							style.Width(style.Fill), style.Height(style.Fill),
							ui.LiveOpacity(func() float32 { return stage(0.25, 0.75) }),
						).Children(func() {
							components.RenderLyricBackdrop(th, app.Player.CurrentSong, app.Images.GetBackdrop, &app.lyricBackdrop, sigs)
						})
						ui.Column().Style(
							style.Position(style.Absolute), style.Top(0), style.Left(0),
							style.Width(style.Fill), style.Height(style.Fill),
							ui.LiveOpacity(func() float32 { return stage(0.45, 0.9) }),
							style.Y(func() float32 { return 24 * (1 - stage(0.45, 0.9)) }),
						).Children(func() {
							app.renderHeader(th, true)
							ui.Box().Key("screen_lyrics").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
								ui.Show(app.largeLyric, func() {
									components.RenderLargeLyric(th, app.Player, app.ActiveLyric, &app.BarState, &app.largeLyricState, sigs)
								}, func() {
									components.RenderFullScreenLyric(th, app.Player, app.ActiveLyric, app.Images.Get, 0, &app.BarState, sigs)
								})
							})
							app.renderPlayerBar(th, true)
						})
					})
				})
			})

			ui.Show(func() bool { return !app.largeLyric.Get() }, func() {
				app.renderTravellingArtwork(th, false)
			})
		})
	})
}

func (app *App) renderLibrary(th *theme.Theme) {
	ui.Row().Key("main_shell").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
		components.RenderSidebar(
			th,
			app.SelectedNav,
			app.SelectedPlaylistID,
			app.Store,
			app.PluginMgr,
			func() int {
				if app.DownloadMgr == nil {
					return 0
				}
				return app.DownloadMgr.ActiveCount()
			},
			app.dataVer,
			func() {
				if app.Store != nil {
					app.Store.RunAsync(func() error { _, err := app.Store.CreatePlaylist("新建歌单", ""); return err }, app.requestRedraw)
				}
			},
			app.sidebarChrome(th),
		)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
			ui.Box().Key("content_stack").Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
				ui.Box().Key("screen_main").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(components.ContentSurface(th)), style.Overflow(style.Clip)).Children(func() {
					ui.DynamicOn(app.pageKeyReactive, func(page string) {
						dir := app.computePageDir(page)
						ui.Box().Key("page:"+page).Style(style.Width(style.Fill), style.Height(style.Fill), anim.Page(dir)).Children(func() {
							app.renderActiveView(th, page)
						})
					})
				})
				ui.Box().Style(style.Position(style.Absolute), style.Top(0), style.Left(0), style.Width(style.Fill), style.Height(components.HeaderHeight)).Children(func() {
					app.renderHeader(th, false)
				})
			})
		})
	})
}

func (app *App) renderPlayerBar(th *theme.Theme, immersive bool) {
	app.BarState.ExpandProgress = app.lyricExpand
	state := &app.BarState
	if immersive {
		immState := app.BarState
		immState.ShowLyrics = true
		immState.ArtworkHidden = true
		immState.ActiveBar = func() bool { return app.ShowFullScreenLyric.Get() }
		state = &immState
	} else {
		state.ShowLyrics = false
		state.ArtworkHidden = true
		state.ActiveBar = func() bool { return !app.ShowFullScreenLyric.Get() }
	}
	barTheme := th
	if immersive {
		barTheme = th.ForLyrics()
	}
	components.RenderPlayerBar(
		barTheme,
		app.Player,
		state,
		app.signals(),
		app.Images.Get,
		app.ConfigMgr,
		app.Store,
		app.requestRedraw,
		func() { app.ShowFullScreenLyric.Set(!app.ShowFullScreenLyric.Peek()) },
		app.toggleDesktopLyric,
	)
}

func (app *App) toggleDesktopLyric() {
	if app.DesktopLyric == nil {
		return
	}
	app.DesktopLyric.Toggle()
}

// backAction uses the same parent destinations as the page's own back button.
func (app *App) backAction() func() {
	if app.ShowFullScreenLyric.Peek() {
		return func() { app.ShowFullScreenLyric.Set(false) }
	}
	switch app.SelectedNav.Peek() {
	case "recommend", "":
		return nil
	case "search":
		if app.SearchState.HasCollection() {
			return func() { app.SearchState.BackToResults(); app.requestRedraw() }
		}
	case "personalized":
		if app.PersonalizedState.CanGoBack() {
			return func() { app.PersonalizedState.Back(app.requestRedraw) }
		}
	case "playlist":
		mode := app.ConfigMgr.LibraryModeValue()
		if (mode == "account" || mode == "") && app.AccountState.LoggedIn() && app.AccountState.HasOpenSheet() {
			return func() { app.AccountState.BackToSheets(app.requestRedraw) }
		}
	}
	return func() { app.SelectedNav.Set("recommend") }
}

func (app *App) canGoBackReactive() bool {
	if app.ShowFullScreenLyric.Get() {
		return true
	}
	switch app.SelectedNav.Get() {
	case "recommend", "":
		return false
	case "search":
		_ = app.dataVer.Get()
		return true
	case "personalized":
		_ = app.PersonalizedState.CanGoBackReactive()
		return true
	}
	return true
}

func (app *App) renderHeader(th *theme.Theme, immersive bool) {
	headerState := &components.HeaderState{
		Immersive:          immersive,
		SearchQuery:        app.HeaderState.SearchQuery,
		SearchHistory:      app.ConfigMgr.SearchHistorySnapshot,
		ClearSearchHistory: app.ConfigMgr.ClearSearchHistory,
		OnClearHistory:     app.requestRedraw,
		CanGoBack:          app.canGoBackReactive,
		SettingsActive:     func() bool { return app.SelectedNav.Get() == "settings" },
		Maximized:          app.maximizedSig,
		DataVer:            app.dataVer,
	}
	hdrTheme := th
	if immersive {
		hdrTheme = th.ForLyrics()
		headerState.ImmersiveExtra = func() {
			button := ui.ButtonBase().Key("lyric_size_toggle").Group().
				Label(func() string {
					if app.largeLyric.Get() {
						return "标准歌词"
					}
					return "大字模式"
				}).
				Tooltip(func() string {
					if app.largeLyric.Get() {
						return "切换标准歌词"
					}
					return "切换大字模式"
				}).
				Style(
					style.Height(30), style.Padding(0, 12), style.Radius(theme.RadiusPill),
					style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
					style.Hover(style.Background(hdrTheme.HoverBg)),
					style.Pressed(style.Background(hdrTheme.ActiveBg)),
					style.Dynamic(func() style.Attr {
						if app.largeLyric.Get() {
							return style.Background(hdrTheme.HoverBg)
						}
						return style.Background(style.Transparent)
					}),
				)
			button.Children(func() {
				ui.Text("大字模式").Style(
					style.FontSize(12.5),
					style.Dynamic(func() style.Attr {
						if app.largeLyric.Get() {
							return style.Of(style.FontWeight(style.Semibold), style.TextColor(hdrTheme.TextMain))
						}
						return style.Of(style.FontWeight(style.Medium), style.TextColor(hdrTheme.TextSub), style.GroupHover(style.TextColor(hdrTheme.TextMain)))
					}),
				)
			})
			button.OnClick(func() {
				next := !app.largeLyric.Peek()
				if next {
					app.largeLyricState = components.LargeLyricState{}
				}
				app.largeLyric.Set(next)
			})
		}
	}

	components.RenderHeader(
		hdrTheme,
		headerState,
		func() {
			if fn := app.backAction(); fn != nil {
				fn()
			}
		},
		nil,
		func() {
			if app.OnMin != nil {
				app.OnMin()
			}
		},
		func() {
			if app.OnMax != nil {
				app.OnMax()
			}
		},
		func() {
			if app.OnClose != nil {
				app.OnClose()
			}
		},
	)
}

func (app *App) sidebarChrome(th *theme.Theme) components.SidebarChrome {
	return components.SidebarChrome{
		HeaderState: &components.HeaderState{
			SearchQuery:        app.HeaderState.SearchQuery,
			SearchHistory:      app.ConfigMgr.SearchHistorySnapshot,
			ClearSearchHistory: app.ConfigMgr.ClearSearchHistory,
			OnClearHistory:     app.requestRedraw,
			DataVer:            app.dataVer,
		},
		Account: func() *components.AccountChip {
			if data := app.AccountState.Chip(); data != nil {
				return &components.AccountChip{
					Platform: data.Platform,
					Nickname: data.Nickname,
					Avatar:   data.Avatar,
					Logo:     data.Logo,
					VipLabel: data.VipLabel,
				}
			}
			return nil
		},
		AccountMenuOpen: app.ShowAccountMenu,
		AccountMode: func() bool {
			mode := app.ConfigMgr.LibraryModeValue()
			return mode == "account" || (mode == "" && app.AccountState.LoggedIn())
		},
		GetImage: app.Images.Get,
		OnAccountMode: func(useAccount bool) {
			mode := "local"
			if useAccount {
				mode = "account"
			}
			_ = app.ConfigMgr.UpdateAsync(func(cfg *store.AppConfig) { cfg.LibraryMode = mode })
			app.requestRedraw()
		},
		OnAccountLogout: func() {
			if data := app.AccountState.Chip(); data != nil {
				app.ShowAccountMenu.Set(false)
				go views.LogoutAccount(app.PluginState, app.PluginMgr, app.ConfigMgr, data.Platform, app.requestRedraw)
			}
		},
		OnSearch:       app.submitSearch,
		OnSettings:     func() { app.SelectedNav.Set("settings") },
		SettingsActive: func() bool { return app.SelectedNav.Get() == "settings" },
	}
}

func (app *App) pageKeyReactive() string {
	nav := app.SelectedNav.Get()
	switch nav {
	case "playlist":
		return "playlist:" + app.SelectedPlaylistID.Get()
	case "history":
		return "history"
	case "download":
		return "download"
	case "":
		return "recommend"
	}
	return nav
}

func (app *App) computePageDir(key string) int {
	if key != app.lastPageKey {
		app.pageDir = 0
		if app.lastPageKey != "" {
			switch rank, last := navRank(key), navRank(app.lastPageKey); {
			case rank > last:
				app.pageDir = 1
			case rank < last:
				app.pageDir = -1
			}
		}
		app.lastPageKey = key
	}
	return app.pageDir
}

func navRank(key string) int {
	if i := strings.IndexByte(key, ':'); i >= 0 {
		key = key[:i]
	}
	switch key {
	case "recommend":
		return 0
	case "personalized":
		return 1
	case "playlist":
		return 2
	case "history":
		return 3
	case "download":
		return 4
	case "search":
		return 5
	case "plugins":
		return 6
	case "settings":
		return 7
	}
	return 2
}

func (app *App) renderActiveView(th *theme.Theme, page string) {
	nav := page
	playlistID := "favorites"
	if strings.HasPrefix(page, "playlist:") {
		nav = "playlist"
		playlistID = strings.TrimPrefix(page, "playlist:")
	}

	if app.lastNav != nav {
		app.lastNav = nav
		switch nav {
		case "recommend":
			app.RecommendState.SelectCategory(0, app.PluginMgr, app.requestRedraw)
		case "personalized":
			app.PersonalizedState.Data.Ensure(app.PluginMgr, app.Store, app.requestRedraw)
		}
	}

	sigs := app.signals()
	navigate := func(target string) {
		app.SelectedNav.Set(target)
	}

	switch nav {
	case "personalized":
		views.RenderPersonalized(th, app.PersonalizedState, app.Player, app.PluginMgr, app.Store, app.DownloadMgr, sigs, app.Images.Get, app.Images.GetBackdrop, app.requestRedraw, navigate)
	case "recommend":
		views.RenderRecommend(th, app.RecommendState, app.Player, app.PluginMgr, app.Store, app.DownloadMgr, sigs, app.Images.Get, app.Images.GetBackdrop, app.requestRedraw, app.submitSearch, navigate)
	case "playlist":
		ui.DynamicOn(func() bool {
			_ = app.dataVer.Get()
			mode := app.ConfigMgr.LibraryModeValue()
			return (mode == "account" || mode == "") && app.AccountState.LoggedIn()
		}, func(useAccount bool) {
			if useAccount {
				views.RenderAccountLibrary(th, app.AccountState, app.Player, app.PluginMgr, app.ConfigMgr, app.Store, app.DownloadMgr, sigs, app.Images.Get, app.requestRedraw)
				return
			}
			views.RenderPlaylist(th, app.PlaylistState, playlistID, app.Player, app.Store, app.DownloadMgr, sigs, app.Images.Get, app.requestRedraw)
		})
	case "history":
		views.RenderPlaylist(th, app.PlaylistState, "history", app.Player, app.Store, app.DownloadMgr, sigs, app.Images.Get, app.requestRedraw)
	case "download":
		views.RenderDownload(th, app.DownloadState, app.DownloadMgr, app.Player, sigs, app.Images.Get, app.requestRedraw)
	case "search":
		views.RenderSearch(th, app.SearchState, app.PluginMgr, app.Player, app.Store, app.DownloadMgr, sigs, app.Images.Get, app.requestRedraw)
	case "plugins":
		views.RenderPluginManager(th, app.PluginState, app.PluginMgr, app.ConfigMgr, sigs, app.Images.Get, app.requestRedraw)
	case "settings":
		views.RenderSettings(th, app.SettingsState, app.Player, app.ConfigMgr, app.Store, sigs, app.ApplyTheme, app.HotkeyStatus, app.ToggleGlobalShortcuts, app.requestRedraw)
	default:
		views.RenderRecommend(th, app.RecommendState, app.Player, app.PluginMgr, app.Store, app.DownloadMgr, sigs, app.Images.Get, app.Images.GetBackdrop, app.requestRedraw, nil, navigate)
	}
}

func (app *App) RequestRedraw() { app.requestRedraw() }

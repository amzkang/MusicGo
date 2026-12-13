package main

import (
	_ "embed"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/download"
	"musicgo/internal/player"
	"musicgo/internal/plugin"
	"musicgo/internal/plugin/builtin"
	"musicgo/internal/store"
	"musicgo/internal/sys"
	musicui "musicgo/internal/ui"
)

//go:embed icon.png
var defaultIcon []byte

//go:embed tray_icon.png
var trayIcon []byte

func main() {
	mygo.App.SetName("MusicGo")
	audio.SetLatency(audio.LatencyPlayback)
	// Register PingFang font if present on system
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		for _, fName := range []string{"PingFangSC-Regular.ttf", "PingFangSC-Medium.ttf", "PingFangSC-Semibold.ttf"} {
			fp := filepath.Join(home, ".local", "share", "fonts", "pingfang", fName)
			if data, err := os.ReadFile(fp); err == nil && len(data) > 0 {
				_ = ui.RegisterFont(data, "PingFang SC")
			}
		}
	}
	// 1. Resolve user data directory
	var appDataDir string
	if custom := os.Getenv("MUSICGO_DATA_DIR"); custom != "" {
		appDataDir = custom
	} else if userConfigDir, err := os.UserConfigDir(); err == nil && os.MkdirAll(filepath.Join(userConfigDir, "MusicGo"), 0700) == nil {
		appDataDir = filepath.Join(userConfigDir, "MusicGo")
	} else {
		appDataDir = ".data"
	}
	_ = os.MkdirAll(appDataDir, 0700)

	if logFile := setupStartupLog(appDataDir); logFile != nil {
		defer logFile.Close()
	}

	dbPath := filepath.Join(appDataDir, "musicgo.db")
	cfgPath := filepath.Join(appDataDir, "config.json")
	pluginsDir := filepath.Join(appDataDir, "plugins")

	// 2. Initialize Store
	st, err := store.NewStore(dbPath)
	if err != nil {
		log.Fatalf("failed to initialize sqlite store: %v", err)
	}
	defer st.Close()

	// 3. Initialize ConfigManager
	configMgr := store.NewConfigManager(cfgPath)
	if warning := configMgr.LoadWarning(); warning != "" {
		log.Printf("MusicGo config: %s", warning)
	}
	cfg := configMgr.Get()

	// 4. Initialize plugins and import MusicFree plugins on first launch.
	pluginMgr := loadStartupPlugins(pluginsDir, musicFreePluginDirs(), configMgr, st)
	defer pluginMgr.CloseAll()

	// 6. Initialize Audio Player Engine
	audioEngine := player.NewEngine(pluginMgr)
	audioEngine.SetQuality(cfg.PlaybackQuality)
	audioEngine.SetAudioCache(player.NewAudioCache(filepath.Join(appDataDir, "cache", "audio"), cfg.AudioCacheMB))
	defer audioEngine.Close()
	audioEngine.SetVolume(cfg.Volume)
	if cfg.Speed > 0 {
		audioEngine.SetSpeed(cfg.Speed)
	}
	for band, gain := range cfg.Equalizer {
		audioEngine.Equalizer().SetGain(band, gain)
	}

	// 7. Initialize Media Controller
	mediaController := sys.NewMediaController(audioEngine)
	defer mediaController.Close()
	mediaController.SetEnabled(func() bool { return configMgr.SettingsSnapshot().EnableTrackNotifications })
	mediaController.SetNotifier(func(title, body string) {
		go func() {
			notification := mygo.NewNotification(mygo.NotificationOptions{ID: "musicgo-now-playing", Title: title, Body: body, Silent: true})
			if err := notification.Show(); err != nil {
				log.Printf("MusicGo notification: %v", err)
			}
		}()
	})

	// 7.5 Initialize Download Manager
	downloadMgr := download.NewManager(pluginMgr, st, configMgr)
	defer downloadMgr.Close()

	// 8. Initialize Main UI Application
	app := musicui.NewApp(audioEngine, pluginMgr, st, configMgr, downloadMgr)
	defer app.Close()
	app.Images.SetDiskCacheDir(filepath.Join(appDataDir, "cache", "artwork"))

	var mainWindow *mygo.Window

	// 9. Hotkeys & System Tray
	hotkeyMgr := sys.NewHotkeyManager(audioEngine,
		func() {
			if mainWindow != nil {
				if mainWindow.IsVisible() {
					mainWindow.Hide()
				} else {
					mainWindow.Show()
					mainWindow.Focus()
				}
			}
		},
		func() {
			if app.DesktopLyric != nil {
				app.DesktopLyric.Toggle()
			}
		},
	)

	// The interface tells whether the global shortcuts are bound.
	app.HotkeyStatus = hotkeyMgr.Status

	startupHotkeyStop := make(chan struct{})
	var stopStartupHotkeyOnce sync.Once
	stopStartupHotkey := func() {
		stopStartupHotkeyOnce.Do(func() { close(startupHotkeyStop) })
	}

	// The user turns the global shortcuts on and off in the settings.
	app.ToggleGlobalShortcuts = func(enabled bool) {
		stopStartupHotkey()
		go func() {
			if enabled {
				if err := hotkeyMgr.Enable(configMgr.Get().Hotkeys); err != nil {
					log.Printf("MusicGo shortcuts: %v", err)
				}
			} else {
				hotkeyMgr.Disable()
			}
			app.RequestRedraw()
		}()
	}

	mygo.App.WhenReady(func() {
		// Set application / dock / taskbar icon
		_ = mygo.App.Dock.SetIcon(defaultIcon)

		// Keep the UI opaque, with a transparent outer edge for rounded corners.
		mainWindow = mygo.NewWindow(mygo.WindowOptions{
			Title:           "MusicGo",
			Width:           1150,
			Height:          740,
			MinWidth:        900,
			MinHeight:       600,
			Frameless:       true,
			Transparent:     mainWindowTransparent,
			AutoHideMenuBar: true,
			Content:         ui.View(app.View),
		})
		configureWindowCorners(mainWindow)

		_ = mainWindow.SetIcon(defaultIcon)

		// Initialize System Tray (status bar logo)
		trayErr := hotkeyMgr.SetupTray(trayIcon)
		if trayErr != nil {
			log.Printf("MusicGo tray unavailable: %v", trayErr)
		}

		// Closing the window keeps playback alive. Without a tray, leave a
		// taskbar entry so that the background player can still be reopened.
		closeMain := mainWindow.Hide
		if trayErr != nil {
			closeMain = mainWindow.Minimize
		}
		app.OnClose = func() {
			// A header click runs inside a GtkGLArea render callback. Hiding
			// there removes its GL context before the frame is presented.
			// Post from a goroutine so the current GPU frame can finish first.
			go mygo.RunOnMain(closeMain)
		}
		var offBeforeQuit, offWindowClose func()
		offWindowClose = mainWindow.OnClose(func(e *mygo.CloseEvent) {
			e.PreventDefault()
			app.OnClose()
		})

		// Keep the native loop alive while background persistence completes,
		// then let MyGo close its windows and release their renderers.
		var exitOnce sync.Once
		cleanExit := func() {
			exitOnce.Do(func() {
				stopStartupHotkey()
				app.SetUpdater(nil)
				app.SetInvalidate(nil)
				if app.Images != nil {
					app.Images.SetInvalidate(nil)
				}
				if mainWindow != nil {
					mainWindow.Hide()
				}
				if app.DesktopLyric != nil {
					app.DesktopLyric.Hide()
				}
				go func() {
					hotkeyMgr.Disable()
					mediaController.Close()
					saveSettings(configMgr, audioEngine)
					app.Close()
					audioEngine.Close()
					pluginMgr.CloseAll()
					if err := st.Close(); err != nil {
						log.Printf("MusicGo store close: %v", err)
					}
					mygo.RunOnMain(func() {
						if offWindowClose != nil {
							offWindowClose()
						}
						if offBeforeQuit != nil {
							offBeforeQuit()
						}
						mygo.App.Quit()
					})
				}()
			})
		}

		// What the user changed is kept when the application leaves.
		offBeforeQuit = mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			// Keep the event loop alive until background persistence completes.
			e.PreventDefault()
			cleanExit()
		})

		var visible atomic.Bool
		visible.Store(mainWindow.IsVisible())
		mainWindow.OnShow(func() {
			visible.Store(true)
			app.NotifyWindowState()
			mainWindow.Invalidate()
		})
		mainWindow.OnHide(func() { visible.Store(false) })
		updater := func(fn func()) {
			mainWindow.Update(fn)
		}
		app.SetUpdater(updater)
		app.SetInvalidate(func() {
			if visible.Load() {
				mainWindow.Invalidate()
			}
		})

		app.OnMin = func() {
			mainWindow.Minimize()
		}
		app.OnMax = func() {
			mainWindow.ToggleMaximize()
		}
		mygo.App.OnActivate(func(visible bool) {
			if !visible {
				mainWindow.Show()
				mainWindow.Focus()
			}
		})

		// The header shows the glyph of what the maximize button will do, so
		// it asks the window whether it fills the screen, and is told when
		// that changes.
		app.IsMaximized = mainWindow.IsMaximized
		app.IsFullScreen = mainWindow.IsFullScreen
		mainWindow.OnMaximize(app.NotifyWindowState)
		mainWindow.OnUnmaximize(app.NotifyWindowState)
		mainWindow.OnEnterFullScreen(app.NotifyWindowState)
		mainWindow.OnLeaveFullScreen(app.NotifyWindowState)

		// The global shortcuts work while the window is in the background.
		// The desktop binds them, which may ask the user to confirm them
		// and takes its time: it happens after the window is up, and never
		// holds the interface.
		//
		// They are only bound when the user asked for them: on Wayland the
		// desktop asks for a confirmation on every start, which is a poor
		// welcome for an application the user just opened.
		go func() {
			timer := time.NewTimer(2 * time.Second)
			defer timer.Stop()
			select {
			case <-startupHotkeyStop:
				return
			case <-timer.C:
			}
			if configMgr.Get().EnableGlobalShortcuts {
				if err := hotkeyMgr.SetupHotkeys(configMgr.Get().Hotkeys); err != nil {
					log.Printf("MusicGo: 全局快捷键不可用: %v", err)
				}
			}
			app.RequestRedraw()
		}()

	})

	if err := mygo.App.Run(); err != nil {
		log.Printf("MusicGo exited: %v", err)
	}
}

const maxLogFileSize = 1 << 20

type logTeeWriter struct {
	primary   io.Writer
	secondary io.Writer
}

// Write always writes to primary first and treats secondary (e.g. os.Stderr
// on a Windows GUI process without an attached console) as best-effort so an
// invalid console handle never prevents log entries from reaching musicgo.log.
func (w logTeeWriter) Write(p []byte) (int, error) {
	n, err := w.primary.Write(p)
	if w.secondary != nil {
		_, _ = w.secondary.Write(p)
	}
	return n, err
}

// setupStartupLog mirrors standard log output into musicgo.log under appDataDir
// so startup failures remain diagnosable when launched as a GUI app without a
// console attached (e.g. from a Windows shortcut).
func setupStartupLog(appDataDir string) *os.File {
	logPath := filepath.Join(appDataDir, "musicgo.log")
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if info, err := os.Stat(logPath); err == nil && info.Size() >= maxLogFileSize {
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	f, err := os.OpenFile(logPath, flags, 0600)
	if err != nil {
		return nil
	}
	log.SetOutput(logTeeWriter{primary: f, secondary: os.Stderr})
	return f
}

// saveSettings keeps what the user changed in the configuration.
func saveSettings(configMgr *store.ConfigManager, eng *player.Engine) {
	_ = configMgr.UpdateAsync(func(c *store.AppConfig) {
		c.Volume = eng.Volume()
		c.Speed = eng.Speed()
	})
}

// musicFreePluginDirs are the folders MusicFreeDesktop keeps its plugins
// in, so they can be taken over by MusicGo.
func musicFreePluginDirs() []string {
	var dirs []string
	seen := make(map[string]bool)
	add := func(dir string) {
		if dir == "" {
			return
		}
		clean := filepath.Clean(dir)
		if !seen[clean] {
			seen[clean] = true
			dirs = append(dirs, clean)
		}
	}
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		add(filepath.Join(cfgDir, "MusicFree", "musicfree-plugins"))
		add(filepath.Join(cfgDir, "MusicFreeDesktop", "plugins"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		add(filepath.Join(home, ".config", "MusicFree", "musicfree-plugins"))
		add(filepath.Join(home, ".config", "MusicFreeDesktop", "plugins"))
		add(filepath.Join(home, "MusicFree", "plugins"))
	}
	return dirs
}

func loadStartupPlugins(pluginsDir string, importDirs []string, configMgr *store.ConfigManager, st *store.Store) *plugin.Manager {
	_, err := os.Stat(pluginsDir)
	firstInstall := os.IsNotExist(err)
	pluginMgr := plugin.NewManager(pluginsDir)
	pluginMgr.SetUserVarsProvider(func(platform string) map[string]string {
		return configMgr.Get().PluginVars[platform]
	})
	pluginMgr.SetStorageProvider(func(platform string) plugin.Storage {
		return st.PluginStorageScope(platform)
	})
	_ = pluginMgr.LoadFromDir()
	if !firstInstall {
		loadBuiltinPlugins(pluginMgr)
		return pluginMgr
	}

	// Import only when creating MusicGo's plugin directory. Repeating this
	// on later starts would reinstall plugins the user explicitly removed.
	for _, dir := range importDirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".js" {
				continue
			}
			targetFile := filepath.Join(pluginsDir, entry.Name())
			if _, statErr := os.Stat(targetFile); os.IsNotExist(statErr) {
				_, _ = pluginMgr.LoadPluginFile(filepath.Join(dir, entry.Name()))
			}
		}
	}
	loadBuiltinPlugins(pluginMgr)
	return pluginMgr
}

// loadBuiltinPlugins loads the plugins shipped in the binary. It runs last,
// so a built-in replaces any stale copy of the same platform in the data
// directory; the platform is known, so its stored variables are injected in
// a single load.
func loadBuiltinPlugins(pluginMgr *plugin.Manager) {
	for _, entry := range []struct {
		platform string
		source   []byte
	}{
		{builtin.Platform, builtin.KugouConcept},
		{"QQ音乐", builtin.QQMusic},
		{"汽水音乐", builtin.QishuiMusic},
	} {
		if _, err := pluginMgr.LoadPluginSource(string(entry.source), pluginMgr.StoredUserVars(entry.platform)); err != nil {
			log.Printf("MusicGo 内置插件 %s 加载失败: %v", entry.platform, err)
		}
	}
}

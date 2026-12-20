package views

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/player"
	"musicgo/internal/store"
	"musicgo/internal/ui/anim"
	"musicgo/internal/ui/components"
	"musicgo/internal/ui/theme"
)

// SettingsViewState holds settings view state.
type SettingsViewState struct {
	mu sync.RWMutex

	ActiveTab         *ui.Signal[int] // 0: 主题与外观, 1: 音频, 2: 快捷键设置, 3: 下载设置, 4: 备份与数据
	BackupPath        *ui.Signal[string]
	DownloadPathInput *ui.Signal[string]
	uiVer             *ui.Signal[uint64]
	StatusMsg         string
	IsError           bool
	IsBusy            bool
}

// NewSettingsViewState creates state for settings view.
func NewSettingsViewState() *SettingsViewState {
	return &SettingsViewState{
		ActiveTab:         ui.NewSignal(0),
		BackupPath:        ui.NewSignal("musicfree_backup.json"),
		DownloadPathInput: ui.NewSignal(""),
		uiVer:             ui.NewSignal[uint64](0),
	}
}

func (s *SettingsViewState) ensure() {
	if s.ActiveTab == nil {
		s.ActiveTab = ui.NewSignal(0)
	}
	if s.BackupPath == nil {
		s.BackupPath = ui.NewSignal("musicfree_backup.json")
	}
	if s.DownloadPathInput == nil {
		s.DownloadPathInput = ui.NewSignal("")
	}
	if s.uiVer == nil {
		s.uiVer = ui.NewSignal[uint64](0)
	}
}

// SetStatus records a message to show under the tabs.
func (s *SettingsViewState) SetStatus(msg string, isError bool) {
	s.mu.Lock()
	s.StatusMsg = msg
	s.IsError = isError
	s.mu.Unlock()
}

// Status returns the message to show under the tabs.
func (s *SettingsViewState) Status() (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.StatusMsg, s.IsError
}

// Busy reports whether a long operation is running.
func (s *SettingsViewState) Busy() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.IsBusy
}

// SetBusy records whether a long operation is running.
func (s *SettingsViewState) SetBusy(busy bool) {
	s.mu.Lock()
	s.IsBusy = busy
	s.mu.Unlock()
}

func (s *SettingsViewState) bumpUI() {
	if s.uiVer != nil {
		s.uiVer.Set(s.uiVer.Peek() + 1)
	}
}

// eqBandNames are the bands of the equalizer, with the name they are known
// by and the label that shows them.
var eqBandNames = []struct {
	key   string
	label string
}{
	{"bass", "低音 60Hz"},
	{"lowMid", "中低 250Hz"},
	{"mid", "中音 1KHz"},
	{"treble", "高音 4KHz"},
}

// RenderSettings renders the settings view.
func RenderSettings(
	th *theme.Theme,
	state *SettingsViewState,
	eng *player.Engine,
	configMgr *store.ConfigManager,
	st *store.Store,
	sigs components.PlaybackSignals,
	onThemeChange func(),
	hotkeyStatus func() (string, string),
	onGlobalShortcutsToggle func(bool),
	redraw func(),
) {
	c := ui.Current()
	state.ensure()
	cfgInit := configMgr.SettingsSnapshot()
	if state.DownloadPathInput.Peek() == "" && cfgInit.Download.DownloadPath != "" {
		// Initialize download path once via signal when empty before mount.
		state.DownloadPathInput = ui.NewSignal(cfgInit.Download.DownloadPath)
	}

	statusInfo := func() (string, bool) {
		_ = state.uiVer.Get()
		if sigs.DataVer != nil {
			_ = sigs.DataVer.Get()
		}
		statusMsg, isError := state.Status()
		if warning := configMgr.LoadWarning(); warning != "" {
			statusMsg, isError = warning, true
		}
		if err := configMgr.LastSaveError(); err != nil {
			statusMsg = "保存设置失败: " + err.Error()
			isError = true
		}
		return statusMsg, isError
	}

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), components.PagePaddingAttr(), style.Gap(16)).Children(func() {
		// Navigation tabs
		renderTabs(state.ActiveTab, "主题外观", "音频效果", "快捷键设置", "下载设置", "数据备份").Key("settings_tabs")

		ui.Show(func() bool {
			msg, _ := statusInfo()
			return msg != ""
		}, func() {
			ui.Text(func() string {
				msg, _ := statusInfo()
				return msg
			}).Style(
				style.FontSize(13),
				style.TextColor(func() style.Color {
					_, isErr := statusInfo()
					if isErr {
						return th.Danger
					}
					return th.TextSub
				}),
			)
		})

		ui.DynamicOn(state.ActiveTab.Get, func(tab int) {
			ui.Box().Key(fmt.Sprintf("settings_panel_%d", tab)).
				Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), anim.Tab()).
				Children(func() {
					cfg := configMgr.SettingsSnapshot()
					switch tab {
					case 0:
						// Tab 0: Theme
						ui.ScrollView().Scrollbars(false).Key("settings_scroll_0").Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Gap(16)).Children(func() {
							components.SectionHeader(th, "主题外观")
							modeSig := ui.NewSignal(currentThemeMode(cfg))
							type themeOption struct {
								mode, title, desc string
								swatches          []style.Color
							}
							options := []themeOption{
								{
									mode:  "dark",
									title: "暗夜听音室",
									desc:  "柔和暖黑画布与象牙白文字，夜晚长时间听歌更护眼。",
									swatches: []style.Color{
										style.Hex("#101012"), style.Hex("#19191B"), style.Hex("#252529"),
										style.Hex("#F7F4EF"), style.Hex("#E64468"), style.Hex("#E66121"),
									},
								},
								{
									mode:  "light",
									title: "暖白纸感",
									desc:  "温润柔和的浅色纸张观感，日间浏览清爽自然。",
									swatches: []style.Color{
										style.Hex("#F7F4EF"), style.Hex("#EFEAE2"), style.Hex("#FFFFFF"),
										style.Hex("#101012"), style.Hex("#E64468"),
									},
								},
							}
							if cfg.CustomTheme != nil {
								options = append(options, themeOption{
									mode:  "custom",
									title: "自定义主题",
									desc:  "沿用已保存的自定义配色方案。",
									swatches: []style.Color{
										th.Background, th.CardBg, th.Primary, th.TextMain,
									},
								})
							}
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(16)).Children(func() {
								for _, option := range options {
									opt := option
									active := func() bool { return modeSig.Get() == opt.mode }
									card := ui.ButtonBase().Key("theme_mode_"+opt.mode).Label(opt.title).
										Style(
											style.Width(280), style.Padding(18), style.Radius(theme.RadiusLg),
											style.Direction(style.Vertical), style.Gap(12), style.Align(style.Start),
											style.Background(th.CardBg), style.BorderWidth(1),
											style.Hover(style.Background(th.HoverBg)),
											style.Cursor(style.CursorPointer),
											style.Dynamic(func() style.Attr {
												if active() {
													return style.BorderColor(th.Primary)
												}
												return style.BorderColor(th.Border)
											}),
										)
									card.Children(func() {
										ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
											ui.Text(opt.title).Style(style.FontSize(15), style.FontWeight(style.Semibold), style.TextColor(th.TextMain))
											ui.Spacer()
											ui.Show(active, func() {
												ui.Text("使用中").Style(
													style.FontSize(11), style.FontWeight(style.Semibold),
													style.TextColor(th.OnPrimary()),
													style.Background(th.Primary),
													style.Radius(theme.RadiusPill),
													style.Padding(2, 8),
												)
											})
										})
										ui.Text(opt.desc).Style(style.Width(style.Fill), style.FontSize(12.5), style.LineHeight(1.45), style.TextColor(th.TextSub))
										ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
											for _, sw := range opt.swatches {
												ui.Box().Style(
													style.Width(24), style.Height(24), style.Radius(theme.RadiusSm),
													style.Background(sw), style.BorderWidth(1), style.BorderColor(th.Border),
												)
											}
										})
									})
									card.OnClick(func() {
										if modeSig.Peek() == opt.mode {
											return
										}
										modeSig.Set(opt.mode)
										_ = configMgr.UpdateAsync(func(config *store.AppConfig) { config.SelectTheme(opt.mode) })
										if onThemeChange != nil {
											onThemeChange()
										}
									})
								}
							})
							ui.Text("主题切换会立刻生效，无需重启应用").Style(style.FontSize(12), style.TextColor(th.TextMuted))
						})

					case 1:
						// Tab 1: Audio
						ui.ScrollView().Scrollbars(false).Key("settings_scroll_1").Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Gap(16)).Children(func() {
							ui.Row().Style(style.Gap(12), style.Align(style.Center)).Children(func() {
								notifSig := ui.NewSignal(cfg.EnableTrackNotifications)
								ui.Switch(notifSig, "切歌通知").Key("toggle_track_notifications").
									OnChange(func() {
										v := notifSig.Peek()
										_ = configMgr.UpdateAsync(func(config *store.AppConfig) { config.EnableTrackNotifications = v })
									})
							})
							if eng == nil {
								ui.Text("播放器未就绪").Style(style.FontSize(13), style.TextColor(th.TextMuted))
								return
							}

							renderAudioCache(th, state, eng, configMgr)

							// Playback speed
							speedSig := ui.NewSignal(eng.Speed())
							ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
								ui.Text("播放速度").Style(style.FontSize(14), style.TextColor(th.TextSub), style.Width(90))
								ui.Slider(speedSig, 0.5, 2).Key("speed_slider").Style(style.Grow(1), style.Cursor(style.CursorPointer)).
									OnChange(func() {
										v := speedSig.Peek()
										eng.SetSpeed(v)
										_ = configMgr.UpdateAsync(func(c *store.AppConfig) { c.Speed = v })
									})
								ui.Textf("%.2fx", speedSig).Style(style.FontSize(13), style.TextColor(th.TextMain), style.Width(60))
							})

							ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
								ui.Text("播放音质").Style(style.FontSize(14), style.TextColor(th.TextSub), style.Width(90))
								components.RenderQualityControl(th, eng, configMgr, sigs.PlayStateVer, redraw)
							})

							// Volume
							volSig := ui.NewSignal(eng.Volume())
							ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
								ui.Text("音量").Style(style.FontSize(14), style.TextColor(th.TextSub), style.Width(90))
								ui.Slider(volSig, 0, 1).Key("settings_volume_slider").Style(style.Grow(1), style.Cursor(style.CursorPointer)).
									OnChange(func() {
										v := volSig.Peek()
										eng.SetVolume(v)
										_ = configMgr.UpdateAsync(func(c *store.AppConfig) { c.Volume = v })
									})
								ui.Text(func() string { return fmt.Sprintf("%d%%", int(volSig.Get()*100)) }).Style(style.FontSize(13), style.TextColor(th.TextMain), style.Width(60))
							})

							ui.Divider()
							components.SectionHeader(th, "均衡器")

							gains := eng.Equalizer().Gains()
							for _, band := range eqBandNames {
								currBand := band
								gainSig := ui.NewSignal(gains[currBand.key])
								ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									ui.Text(currBand.label).Style(style.FontSize(13), style.TextColor(th.TextSub), style.Width(110))
									ui.Slider(gainSig, -12, 12).Key("eq_"+currBand.key).Style(style.Grow(1), style.Cursor(style.CursorPointer)).
										OnChange(func() {
											g := gainSig.Peek()
											eng.Equalizer().SetGain(currBand.key, g)
											_ = configMgr.UpdateAsync(func(c *store.AppConfig) {
												if c.Equalizer == nil {
													c.Equalizer = map[string]float64{}
												}
												c.Equalizer[currBand.key] = g
											})
										})
									ui.Textf("%+.1f dB", gainSig).Style(style.FontSize(12), style.TextColor(th.TextMain), style.Width(70))
								})
							}
						})

					case 2:
						// Tab 2: Keyboard Shortcuts
						ui.ScrollView().Scrollbars(false).Key("settings_scroll_2").Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Gap(16)).Children(func() {
							components.SectionHeader(th, "全局快捷键")
							ui.Text("开启后，MusicGo 在后台也能响应这些快捷键。Wayland 桌面会弹出确认窗口，这是桌面系统的要求。").Style(style.FontSize(12), style.TextColor(th.TextSub))
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12), style.Align(style.Center), style.Justify(style.Start)).Children(func() {
								globalSig := ui.NewSignal(cfg.EnableGlobalShortcuts)
								ui.Switch(globalSig, "启用全局快捷键").Key("toggle_global_shortcuts").Style(style.Cursor(style.CursorPointer)).
									OnChange(func() {
										v := globalSig.Peek()
										_ = configMgr.UpdateAsync(func(c *store.AppConfig) { c.EnableGlobalShortcuts = v })
										if onGlobalShortcutsToggle != nil {
											onGlobalShortcutsToggle(v)
										}
									})
							})
							if hotkeyStatus != nil {
								ui.Text(func() string {
									if sigs.DataVer != nil {
										_ = sigs.DataVer.Get()
									}
									msg, _ := hotkeyStatus()
									return msg
								}).Style(
									style.FontSize(12),
									style.TextColor(func() style.Color {
										if sigs.DataVer != nil {
											_ = sigs.DataVer.Get()
										}
										_, st := hotkeyStatus()
										if st == "error" {
											return th.Danger
										}
										return th.TextSub
									}),
								)
							}
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
								ui.Text("播放 / 暂停").Style(style.FontSize(13), style.TextColor(th.TextSub), style.Width(110))
								ui.Text(cfg.Hotkeys.PlayPause).Style(style.FontSize(13), style.TextColor(th.TextMain))
							})
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
								ui.Text("下一首 / 上一首").Style(style.FontSize(13), style.TextColor(th.TextSub), style.Width(110))
								ui.Text(cfg.Hotkeys.NextTrack+" / "+cfg.Hotkeys.PrevTrack).Style(style.FontSize(13), style.TextColor(th.TextMain))
							})
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
								ui.Text("音量增减").Style(style.FontSize(13), style.TextColor(th.TextSub), style.Width(110))
								ui.Text(cfg.Hotkeys.VolumeUp+" / "+cfg.Hotkeys.VolumeDown).Style(style.FontSize(13), style.TextColor(th.TextMain))
							})
						})

					case 3:
						// Tab 3: Download Settings
						ui.ScrollView().Scrollbars(false).Key("settings_scroll_3").Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Gap(16)).Children(func() {
							components.SectionHeader(th, "歌曲下载")

							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
								ui.Text("下载存储目录").Style(style.FontSize(13), style.TextColor(th.TextSub), style.Width(110))
								ui.TextInput(state.DownloadPathInput).Key("dl_path_input").Style(style.Grow(1), style.MinWidth(120))

								components.PrimaryButton(th, "保存目录").Key("dl_path_save").OnClick(func() {
									p := state.DownloadPathInput.Peek()
									if p != "" {
										_ = configMgr.UpdateAsync(func(c *store.AppConfig) { c.Download.DownloadPath = p })
										state.SetStatus("下载目录已保存", false)
										state.bumpUI()
									}
								})

								components.Button("打开目录").Key("dl_path_open").OnClick(func() {
									go openFolderInSystem(state.DownloadPathInput.Peek())
								})
							})

							concurSig := ui.NewSignal(cfg.Download.MaxConcurrent)
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
								ui.Text("最大并发下载数").Style(style.FontSize(13), style.TextColor(th.TextSub), style.Width(110))
								for _, count := range []int{1, 2, 3, 5} {
									val := count
									ui.ButtonBase().Key(fmt.Sprintf("dl_concur_%d", val)).
										Style(
											style.Height(36), style.Padding(0, 14), style.Radius(10), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
											style.Dynamic(func() style.Attr {
												if concurSig.Get() == val {
													return style.Background(th.Primary)
												}
												return style.Background(th.HoverBg)
											}),
										).
										Children(func() {
											ui.Text(fmt.Sprintf("%d 个任务", val)).Style(
												style.FontSize(12),
												style.TextColor(func() style.Color {
													if concurSig.Get() == val {
														return th.OnPrimary()
													}
													return th.TextMain
												}),
											)
										}).
										OnClick(func() {
											concurSig.Set(val)
											_ = configMgr.UpdateAsync(func(c *store.AppConfig) { c.Download.MaxConcurrent = val })
										})
								}
							})

							autoLyricsSig := ui.NewSignal(cfg.Download.AutoDownloadLyrics)
							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
								ui.Text("自动保存歌词").Style(style.FontSize(13), style.TextColor(th.TextSub), style.Width(110))
								ui.ButtonBase().Key("dl_auto_lyrics_btn").
									Style(
										style.Height(36), style.Padding(0, 14), style.Radius(10), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
										style.Dynamic(func() style.Attr {
											if autoLyricsSig.Get() {
												return style.Background(th.Primary)
											}
											return style.Background(th.HoverBg)
										}),
									).
									Children(func() {
										ui.Text(func() string {
											if autoLyricsSig.Get() {
												return "已开启 (保存同名 .lrc 文件)"
											}
											return "已关闭"
										}).Style(
											style.FontSize(12),
											style.TextColor(func() style.Color {
												if autoLyricsSig.Get() {
													return th.OnPrimary()
												}
												return th.TextMain
											}),
										)
									}).
									OnClick(func() {
										next := !autoLyricsSig.Peek()
										autoLyricsSig.Set(next)
										_ = configMgr.UpdateAsync(func(c *store.AppConfig) { c.Download.AutoDownloadLyrics = next })
									})
							})
						})

					case 4:
						// Tab 4: Backup
						ui.ScrollView().Scrollbars(false).Key("settings_scroll_4").Style(style.Width(style.Fill), style.Height(style.Fill), style.MinHeight(0), style.Gap(16)).Children(func() {
							components.SectionHeader(th, "MusicFree 兼容备份")

							ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
								ui.Text("备份文件路径").Style(style.FontSize(14), style.TextColor(th.TextSub))
								ui.TextInput(state.BackupPath).Key("backup_path_input").Style(style.Grow(1), style.MinWidth(120))
							})

							ui.Row().Style(style.Gap(16)).Children(func() {
								components.PrimaryButton(th, "导出备份").Key("export_btn").OnClick(func() {
									path := state.BackupPath.Peek()
									go func() {
										exportBackup(state, st, path)
										c.Post(state.bumpUI)
									}()
								})

								components.Button("导入备份").Key("import_btn").OnClick(func() {
									path := state.BackupPath.Peek()
									go func() {
										importBackup(state, st, path)
										c.Post(state.bumpUI)
									}()
								})
							})
						})
					}
				})
		})
	})
}

func currentThemeMode(cfg store.AppConfig) string {
	if cfg.UsesCustomTheme() {
		return "custom"
	}
	if cfg.Theme == "dark" {
		return "dark"
	}
	return "light"
}

// exportBackup writes the backup to a file, off the interface thread.
func exportBackup(state *SettingsViewState, st *store.Store, path string) {
	if st == nil {
		state.SetStatus("数据存储未就绪", true)
		return
	}
	state.SetBusy(true)
	state.SetStatus("正在导出备份...", false)

	backup, err := st.ExportBackup()
	if err != nil {
		state.SetBusy(false)
		state.SetStatus("导出失败: "+err.Error(), true)
		return
	}

	data, err := json.MarshalIndent(backup, "", "  ")
	if err != nil {
		state.SetBusy(false)
		state.SetStatus("序列化备份失败: "+err.Error(), true)
		return
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		state.SetBusy(false)
		state.SetStatus("写入文件失败: "+err.Error(), true)
		return
	}

	state.SetBusy(false)
	state.SetStatus("成功导出备份至: "+path, false)
}

// importBackup reads a backup file and merges it into the store, off the
// interface thread.
func importBackup(state *SettingsViewState, st *store.Store, path string) {
	if st == nil {
		state.SetStatus("数据存储未就绪", true)
		return
	}
	state.SetBusy(true)
	state.SetStatus("正在导入备份...", false)

	data, err := os.ReadFile(path)
	if err != nil {
		state.SetBusy(false)
		state.SetStatus("读取文件失败: "+err.Error(), true)
		return
	}

	var backup store.BackupData
	if err := json.Unmarshal(data, &backup); err != nil {
		state.SetBusy(false)
		state.SetStatus("解析备份 JSON 失败: "+err.Error(), true)
		return
	}

	if err := st.ImportBackup(&backup); err != nil {
		state.SetBusy(false)
		state.SetStatus("导入失败: "+err.Error(), true)
		return
	}

	state.SetBusy(false)
	state.SetStatus("成功导入备份数据！", false)
}

package views

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/plugin"
	"musicgo/internal/store"
	"musicgo/internal/ui/components"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

// PluginManagerViewState holds state for plugin management
type PluginManagerViewState struct {
	mu sync.RWMutex

	InstallInput       string
	IsInstalling       bool
	StatusMsg          string
	IsError            bool
	ShowNetModal       bool
	showLocalInstaller bool
	NetworkURL         string
	LocalPath          string
	// TestingStatus holds the outcome of the test of each platform.
	TestingStatus map[string]string
	// TestingBroken tells the platforms whose source is broken.
	TestingBroken map[string]bool
	IsBatchClean  bool
	CleanConfirm  bool

	// —— Plugin QR login ——
	// ShowLoginModal is written on the UI thread only; background goroutines
	// go through loginSeq and loginCloseRequested.
	ShowLoginModal bool
	LoginPlatform  string
	LoginPhase     string
	LoginMsg       string
	LoginQR        *ui.Bitmap
	// LoginStates caches each platform's login state message; empty means
	// logged out or unknown.
	LoginStates     map[string]string
	loginSeq        uint64
	loginCloseReq   bool
	loginStatesRev  uint64
	loginStatesBusy bool

	// UI thread signals
	localPathSig  *ui.Signal[string]
	networkURLSig *ui.Signal[string]
	loginOpenSig  *ui.Signal[bool]
	uiVer         *ui.Signal[uint64]
}

func (s *PluginManagerViewState) ensureSignals() {
	if s.localPathSig == nil {
		s.localPathSig = ui.NewSignal(s.LocalPath)
	}
	if s.networkURLSig == nil {
		s.networkURLSig = ui.NewSignal(s.NetworkURLValue())
	}
	if s.loginOpenSig == nil {
		s.loginOpenSig = ui.NewSignal(s.LoginOpen())
	}
	if s.uiVer == nil {
		s.uiVer = ui.NewSignal[uint64](0)
	}
}

func (s *PluginManagerViewState) bumpUI() {
	if s.uiVer != nil {
		s.uiVer.Set(s.uiVer.Peek() + 1)
	}
}

func (s *PluginManagerViewState) SetLocalInstaller(show bool) {
	s.mu.Lock()
	s.showLocalInstaller = show
	s.mu.Unlock()
}
func (s *PluginManagerViewState) LocalInstallerShown() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.showLocalInstaller
}

// NewPluginManagerViewState creates initial state
func NewPluginManagerViewState() *PluginManagerViewState {
	return &PluginManagerViewState{
		TestingStatus: make(map[string]string),
		TestingBroken: make(map[string]bool),
		LoginStates:   make(map[string]string),
	}
}

// SetStatus records the message shown next to the title.
func (s *PluginManagerViewState) SetStatus(msg string, isError bool) {
	s.mu.Lock()
	s.StatusMsg = msg
	s.IsError = isError
	s.mu.Unlock()
}

// Status returns the message shown next to the title.
func (s *PluginManagerViewState) Status() (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.StatusMsg, s.IsError
}

// SetInstalling records whether a plugin is being installed.
func (s *PluginManagerViewState) SetInstalling(installing bool) {
	s.mu.Lock()
	s.IsInstalling = installing
	s.mu.Unlock()
}

// Installing reports whether a plugin is being installed.
func (s *PluginManagerViewState) Installing() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.IsInstalling
}

// SetNetworkURL sets the address the plugin is downloaded from.
func (s *PluginManagerViewState) SetNetworkURL(url string) {
	s.mu.Lock()
	s.NetworkURL = url
	s.mu.Unlock()
}

// NetworkURLValue returns the address the plugin is downloaded from.
func (s *PluginManagerViewState) NetworkURLValue() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.NetworkURL
}

// SetShowNetModal shows or hides the network installer.
func (s *PluginManagerViewState) SetShowNetModal(show bool) {
	s.mu.Lock()
	s.ShowNetModal = show
	s.mu.Unlock()
}

// NetModalShown reports whether the network installer is shown.
func (s *PluginManagerViewState) NetModalShown() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ShowNetModal
}

// SetTestStatus records the outcome of the test of a platform.
func (s *PluginManagerViewState) SetTestStatus(platform, msg string, broken bool) {
	s.mu.Lock()
	if s.TestingStatus == nil {
		s.TestingStatus = make(map[string]string)
	}
	if s.TestingBroken == nil {
		s.TestingBroken = make(map[string]bool)
	}
	s.TestingStatus[platform] = msg
	s.TestingBroken[platform] = broken
	s.mu.Unlock()
}

// TestStatus returns the outcome of the test of a platform.
func (s *PluginManagerViewState) TestStatus(platform string) (string, bool, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	msg, has := s.TestingStatus[platform]
	return msg, has, s.TestingBroken[platform]
}

// SetBatchClean records whether the plugins are being checked.
func (s *PluginManagerViewState) SetBatchClean(cleaning bool) {
	s.mu.Lock()
	s.IsBatchClean = cleaning
	if !cleaning {
		s.CleanConfirm = false
	}
	s.mu.Unlock()
}

// BatchCleaning reports whether the plugins are being checked.
func (s *PluginManagerViewState) BatchCleaning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.IsBatchClean
}

// SetCleanConfirm records whether the cleanup waits for a confirmation.
func (s *PluginManagerViewState) SetCleanConfirm(confirm bool) {
	s.mu.Lock()
	s.CleanConfirm = confirm
	s.mu.Unlock()
}

// CleanConfirmed reports whether the cleanup waits for a confirmation.
func (s *PluginManagerViewState) CleanConfirmed() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.CleanConfirm
}

// RenderPluginManager renders the modern MusicFree plugin management view with source testing and cleanup.
func RenderPluginManager(
	th *theme.Theme,
	state *PluginManagerViewState,
	pluginMgr *plugin.Manager,
	configMgr *store.ConfigManager,
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	invalidate func(),
) {
	state.ensureSignals()
	maybeRefreshLoginStates(state, pluginMgr, invalidate)

	touchData := func() {
		_ = state.uiVer.Get()
		if sigs.DataVer != nil {
			_ = sigs.DataVer.Get()
		}
	}

	ui.ScrollView().Scrollbars(false).
		Style(style.Width(style.Fill), style.Height(style.Fill), components.PagePaddingAttr(), style.Gap(14)).
		Children(func() {
			// 1. Installed plugins & Counter
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.MinHeight(36), style.Align(style.Center)).Children(func() {
				components.PageTitle(th, "插件管理")
				ui.Box().Style(style.Width(10))
				ui.Badge(func() string {
					touchData()
					if pluginMgr == nil {
						return "0 个已启用"
					}
					return fmt.Sprintf("%d 个已启用", len(pluginMgr.ListPlugins()))
				})
				ui.Spacer()

				ui.Show(func() bool {
					touchData()
					msg, _ := state.Status()
					return msg != ""
				}, func() {
					ui.Text(func() string {
						touchData()
						msg, _ := state.Status()
						return msg
					}).Style(
						style.FontSize(12),
						style.TextColor(func() style.Color {
							touchData()
							_, isErr := state.Status()
							if isErr {
								return th.Danger
							}
							return th.TextSub
						}),
					)
				})
			})

			// 2. Action Operations Bar
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.MinHeight(36), style.Align(style.Center), style.Gap(10)).Children(func() {
				components.Button("从本地安装").Key("pm_install_local").OnClick(func() {
					state.SetShowNetModal(false)
					state.SetLocalInstaller(true)
					state.SetStatus("", false)
					state.bumpUI()
				})

				components.Button("从网络安装").Key("pm_install_net").OnClick(func() {
					state.SetShowNetModal(true)
					state.SetLocalInstaller(false)
					state.SetStatus("", false)
					state.bumpUI()
				})

				ui.Spacer()

				ui.DynamicOn(func() bool {
					touchData()
					return state.CleanConfirmed()
				}, func(confirmed bool) {
					cleanLabel := "一键清理失效插件"
					if confirmed {
						cleanLabel = "再次点击确认清理"
					}
					components.Button(cleanLabel).Key("clean_plugins").OnClick(func() {
						if state.BatchCleaning() || pluginMgr == nil {
							return
						}
						if !state.CleanConfirmed() {
							state.SetCleanConfirm(true)
							state.SetStatus("将只移除检测到音源失效的插件，请再次点击确认", false)
							state.bumpUI()
							return
						}
						state.SetBatchClean(true)
						state.SetStatus("正在全量检测并清理失效音源插件...", false)
						state.bumpUI()

						go func() {
							ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
							defer cancel()

							var cleanedCount, checkedCount int
							for _, p := range pluginMgr.ListPlugins() {
								if pluginMetaIsBuiltin(p) {
									continue
								}
								res := pluginMgr.TestPlugin(ctx, p.Platform)
								checkedCount++
								state.SetTestStatus(p.Platform, res.Message, res.Broken)
								if res.Broken {
									_ = pluginMgr.RemovePlugin(p.Platform)
									cleanedCount++
								}
							}
							state.SetBatchClean(false)
							state.SetStatus(fmt.Sprintf("检测完成: 共检测 %d 个插件, 清理失效音源 %d 个", checkedCount, cleanedCount), false)
							if invalidate != nil {
								invalidate()
							}
						}()
					})
				})
			})

			// 3. Local plugin installer
			ui.Show(func() bool {
				touchData()
				return state.LocalInstallerShown()
			}, func() {
				ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.MinHeight(36), style.Align(style.Center), style.Gap(10)).Children(func() {
					ui.Text("本地插件路径").Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(th.TextMain))
					ui.TextInputBase(state.localPathSig).
						Placeholder("输入 .js 插件文件的绝对路径").
						Key("local_plugin_path").
						Label("本地插件路径").
						Style(style.Grow(1), style.MinWidth(80), style.Shrink(1), style.TextColor(th.TextMain))

					components.PrimaryButton(th, "安装").Key("local_plugin_install").Style(style.Padding(0, 14)).OnClick(func() {
						path := strings.TrimSpace(state.localPathSig.Peek())
						state.LocalPath = path
						if path == "" {
							state.SetStatus("请填写本地插件文件的路径", true)
							state.bumpUI()
							return
						}
						go func() {
							installLocalPlugin(state, pluginMgr, path)
							if invalidate != nil {
								invalidate()
							}
						}()
					})
				})
			})

			// 4. Optional inline network installer modal
			ui.Show(func() bool {
				touchData()
				return state.NetModalShown()
			}, func() {
				ui.Row().Key("net_install_card").
					Style(style.Width(style.Fill), style.Wrap(true), style.Background(th.CardBg), style.Radius(12), style.BorderWidth(1), style.BorderColor(th.Border), style.Padding(10, 14), style.Align(style.Center), style.Gap(10)).
					Children(func() {
						ui.Text("网络地址").Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(th.TextMain))
						ui.Row().
							Style(style.Grow(1), style.MinWidth(100), style.Height(36), style.BorderWidth(1), style.BorderColor(th.Border), style.Radius(10), style.Padding(0, 8), style.Align(style.Center)).
							Children(func() {
								ui.TextInputBase(state.networkURLSig).
									Placeholder("输入插件网络URL (http://... 或 https://...)").
									Key("net_url_input").
									Label("插件网络地址").
									Style(style.Grow(1), style.TextColor(th.TextMain)).
									OnChange(func() { state.SetNetworkURL(state.networkURLSig.Peek()) })
							})

						components.PrimaryButton(th, "下载并安装").Key("net_install_confirm").Style(style.Padding(0, 12)).OnClick(func() {
							rawURL := strings.TrimSpace(state.networkURLSig.Peek())
							if rawURL != "" {
								state.SetNetworkURL(rawURL)
								installFromRemoteURL(state, pluginMgr, rawURL, invalidate)
								state.bumpUI()
							}
						})

						components.Button("取消").Key("net_install_cancel").Style(style.Padding(0, 12)).OnClick(func() {
							state.SetShowNetModal(false)
							state.bumpUI()
						})
					})
			})

			// 5. Plugin groups
			ui.Dynamic(func() {
				touchData()
				var plugins []plugin.PluginMeta
				if pluginMgr != nil {
					plugins = pluginMgr.ListPlugins()
				}
				for _, group := range []struct {
					title   string
					builtin bool
				}{{"平台登录", true}, {"音源插件", false}} {
					components.SectionHeader(th, group.title)
					count := 0
					for _, meta := range plugins {
						if pluginMetaIsBuiltin(meta) == group.builtin {
							count++
						}
					}
					if count == 0 {
						ui.Text("暂无"+group.title).Style(style.FontSize(13), style.TextColor(th.TextMuted))
						continue
					}
					ui.Box().Style(
						style.Width(style.Fill), style.Gap(16),
						style.Dynamic(func() style.Attr {
							cols := max(1, min(2, int((components.PageContentWidth()+16)/396)))
							return style.Columns(style.Repeat(cols, style.Fr(1)))
						}),
					).Children(func() {
						for _, meta := range plugins {
							if pluginMetaIsBuiltin(meta) == group.builtin {
								renderPluginCard(th, state, meta, pluginMgr, configMgr, getImage, invalidate)
							}
						}
					})
				}
			})
		})

	renderLoginModal(th, state, pluginMgr, configMgr, sigs, invalidate)
}

func pluginMetaIsBuiltin(meta plugin.PluginMeta) bool {
	v, _ := meta.Hints["builtin"].(bool)
	return v
}

func pluginMetaLogo(meta plugin.PluginMeta) string {
	v, _ := meta.Hints["logo"].(string)
	return v
}

func renderPluginCard(th *theme.Theme, state *PluginManagerViewState, meta plugin.PluginMeta, pm *plugin.Manager, configMgr *store.ConfigManager, getImage func(string) *ui.Bitmap, invalidate func()) {
	name := meta.Platform
	loginMsg := state.LoginState(name)
	supportsLogin := pm != nil && pm.SupportsLogin(name)
	isBuiltin := pluginMetaIsBuiltin(meta)

	ui.Column().Key("plugin_card_"+name).Label("插件卡片："+name).Style(style.MinWidth(0), style.MinHeight(164), style.Padding(18), style.Gap(12), style.Background(th.CardBg), style.BorderWidth(1), style.BorderColor(th.Border), style.Radius(theme.RadiusLg), style.Shadow(th.CardShadow())).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
			ui.Box().Style(style.Width(40), style.Height(40), style.NoShrink(true), style.Radius(10), style.Overflow(style.Clip), style.Background(th.Background), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				components.CoverImage(getImage, pluginMetaLogo(meta), ui.Contain, 10, icons.Plugin, 22, th.TextSub)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
				ui.Text(name).Style(style.FontSize(15), style.FontWeight(style.Bold), style.TextColor(th.TextMain), style.SingleLine(true), style.Ellipsis("…"))
				author := meta.Author
				if author == "" {
					author = "MusicFree 插件"
				}
				ui.Text(author).Style(style.FontSize(12), style.TextColor(th.TextMuted), style.SingleLine(true), style.Ellipsis("…"))
			})
			if supportsLogin && loginMsg != "" {
				ui.Badge(loginMsg).Style(style.MaxWidth(96), style.Overflow(style.Clip)).Tooltip(loginMsg)
			}
		})
		description := meta.Description
		if description == "" {
			var capabilities []string
			names := map[string]string{"music": "单曲", "album": "专辑", "sheet": "歌单", "artist": "歌手", "lyric": "歌词"}
			for _, kind := range meta.SupportedSearchType {
				if label, ok := names[kind]; ok {
					capabilities = append(capabilities, label)
				}
			}
			description = "音乐搜索与播放"
			if len(capabilities) > 0 {
				description = "支持" + strings.Join(capabilities, "、") + "搜索"
			}
		}
		ui.Text(description).Style(style.FontSize(12), style.TextColor(th.TextSub), style.SingleLine(true), style.Ellipsis("…"))
		ui.Spacer()
		ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(8)).Children(func() {
			version := meta.Version
			if version != "" {
				ui.Text("v"+version).Style(style.FontSize(11), style.TextColor(th.TextMuted), style.MaxWidth(85), style.SingleLine(true), style.Ellipsis("…"))
			}
			ui.Spacer()
			components.Button("测试音源").Key("test_" + name).Style(style.Padding(0, 12)).OnClick(func() {
				if pm == nil {
					return
				}
				state.SetTestStatus(name, "测试中...", false)
				state.bumpUI()
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
					defer cancel()
					result := pm.TestPlugin(ctx, name)
					state.SetTestStatus(name, result.Message, result.Broken)
					if invalidate != nil {
						invalidate()
					}
				}()
			})
			if supportsLogin {
				label, key := "扫码登录", "login_"+name
				if loginMsg != "" {
					label, key = "退出登录", "logout_"+name
				}
				components.Button(label).Key(key).Style(style.Padding(0, 12)).OnClick(func() {
					if loginMsg != "" {
						logoutPlugin(state, pm, configMgr, name, invalidate)
					} else {
						beginPluginLogin(state, pm, configMgr, name, invalidate)
						state.loginOpenSig.Set(true)
						state.bumpUI()
					}
				})
				if loginMsg != "" && configMgr != nil && pm.SupportsAccountData(name) {
					components.Button("使用账号").Key("use_account_" + name).Style(style.Padding(0, 12)).OnClick(func() {
						_ = configMgr.UpdateAsync(func(cfg *store.AppConfig) {
							cfg.AccountPlatform = name
							cfg.LibraryMode = "account"
						})
						requestLoginRedraw(invalidate)
					})
				}
			}
			if !isBuiltin {
				remove := ui.ButtonBase().Key("del_"+name).Label("卸载"+name).
					Style(style.Width(32), style.Height(32), style.Radius(8), style.Hover(style.Background(th.HoverBg)), style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer)).
					Tooltip("卸载插件")
				remove.Children(func() {
					ui.Icon(icons.Trash).Style(style.Width(14), style.Height(14), style.TextColor(th.TextMuted))
				})
				remove.OnClick(func() {
					if pm == nil {
						return
					}
					go func() {
						err := pm.RemovePlugin(name)
						if err != nil {
							state.SetStatus("卸载失败："+err.Error(), true)
						} else {
							state.SetStatus("已卸载 "+name, false)
						}
						if invalidate != nil {
							invalidate()
						}
					}()
				})
			}
		})
		if status, tested, broken := state.TestStatus(name); tested {
			color := th.TextSub
			if broken {
				color = th.Danger
			}
			ui.Text(status).Style(style.FontSize(11), style.TextColor(color), style.SingleLine(true), style.Ellipsis("…"))
		}
	})
}

func installLocalPlugin(state *PluginManagerViewState, pm *plugin.Manager, path string) {
	if pm == nil {
		state.SetStatus("插件管理器未就绪", true)
		return
	}
	state.SetStatus("正在安装本地插件: "+path, false)

	meta, err := pm.LoadPluginFile(path)
	if err != nil {
		state.SetStatus("解析并运行插件失败: "+err.Error(), true)
		return
	}
	state.SetStatus(fmt.Sprintf("成功安装插件: %s (v%s)", meta.Platform, meta.Version), false)
}

func installFromRemoteURL(state *PluginManagerViewState, pm *plugin.Manager, rawURL string, invalidate func()) {
	if pm == nil {
		state.SetStatus("插件管理器未就绪", true)
		return
	}
	state.SetInstalling(true)
	state.SetStatus("正在从网络下载插件...", false)

	go func() {
		defer func() {
			if invalidate != nil {
				invalidate()
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
		if err != nil {
			state.SetInstalling(false)
			state.SetStatus("无效的插件 URL: "+err.Error(), true)
			return
		}

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			state.SetInstalling(false)
			state.SetStatus("下载插件失败: "+err.Error(), true)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			state.SetInstalling(false)
			state.SetStatus(fmt.Sprintf("下载插件失败: 服务器返回 %s", resp.Status), true)
			return
		}

		data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			state.SetInstalling(false)
			state.SetStatus("读取插件内容失败: "+err.Error(), true)
			return
		}

		tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("plugin_%d.js", time.Now().UnixNano()))
		if err := os.WriteFile(tmpFile, data, 0644); err != nil {
			state.SetInstalling(false)
			state.SetStatus("写入临时插件文件失败: "+err.Error(), true)
			return
		}
		defer os.Remove(tmpFile)

		meta, err := pm.LoadPluginFile(tmpFile)
		state.SetInstalling(false)
		if err != nil {
			state.SetStatus("解析并运行插件失败: "+err.Error(), true)
			return
		}
		state.SetShowNetModal(false)
		state.SetNetworkURL("")
		state.SetStatus(fmt.Sprintf("成功安装插件: %s (v%s)", meta.Platform, meta.Version), false)
	}()
}

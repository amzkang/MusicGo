package components

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/plugin"
	"musicgo/internal/store"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

// sidebarItem builds a Suno-style pill navigation item: active rows invert to
// the warm ivory/near-black primary pill; inactive rows stay quiet until hover.
func sidebarItem(th *theme.Theme, selected *ui.Signal[string], id string, icon *ui.SVG, label string) ui.Element {
	c := ui.Current()
	var item ui.Element
	ui.Themed(func() *ui.Theme {
		nativeTheme := c.Theme()
		color := th.TextSub
		if selected.Get() == id {
			color = th.OnPrimary()
		}
		itemTheme := *nativeTheme
		itemTheme.Accent, itemTheme.AccentText = color, color
		itemTheme.Text = color
		itemTheme.SurfaceHover = th.HoverBg
		itemTheme.SurfacePressed = th.ActiveBg
		return &itemTheme
	}).Style(s.Background(s.Transparent), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		item = ui.SidebarItem(id, icon, label).Style(
			s.Cursor(s.CursorPointer),
			s.Radius(theme.RadiusPill),
			s.Padding(8, 14),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}, Colors: true}),
			s.Dynamic(func() s.Attr {
				if selected.Get() == id {
					return s.Of(
						s.TextColor(th.OnPrimary()),
						s.FontWeight(s.Semibold),
						s.Background(th.Primary),
						s.Hover(s.Background(th.PrimaryState(0.06))),
					)
				}
				return s.Of(
					s.TextColor(th.TextSub),
					s.FontWeight(s.Medium),
					s.Background(s.Transparent),
					s.Hover(s.Of(s.Background(th.HoverBg), s.TextColor(th.TextMain))),
				)
			}),
		)
	})
	return item
}

// RenderSidebar renders the native MyGo sidebar navigation.
func RenderSidebar(
	th *theme.Theme,
	selectedNav *ui.Signal[string],
	selectedPlaylistID *ui.Signal[string],
	st *store.Store,
	pluginMgr *plugin.Manager,
	downloadActiveCount func() int,
	dataVer *ui.Signal[uint64],
	onCreatePlaylist func(),
) {
	c := ui.Current()
	computeSidebarKey := func(nav, plID string) string {
		if nav == "playlist" && plID != "" && plID != "favorites" {
			return "pl_" + plID
		}
		return nav
	}
	sidebarNav := ui.NewSignal(computeSidebarKey(selectedNav.Peek(), selectedPlaylistID.Peek()))

	type navPair struct{ nav, plID string }
	ui.Watch(func() navPair {
		return navPair{nav: selectedNav.Get(), plID: selectedPlaylistID.Get()}
	}, func(p, _ navPair) {
		sidebarNav.Set(computeSidebarKey(p.nav, p.plID))
	})

	ui.Watch(sidebarNav.Get, func(val, _ string) {
		if strings.HasPrefix(val, "pl_") {
			selectedPlaylistID.Set(strings.TrimPrefix(val, "pl_"))
			selectedNav.Set("playlist")
		} else if val == "playlist" {
			selectedPlaylistID.Set("favorites")
			selectedNav.Set("playlist")
		} else if val != "" {
			selectedNav.Set(val)
		}
	})

	dividerCol := s.RGBA(16, 16, 18, 0.06)
	if th.IsDark() {
		dividerCol = s.RGBA(255, 255, 255, 0.05)
	}

	ui.Column().
		Style(s.Width(SidebarWidth), s.NoShrink(true), s.Height(s.Fill), s.Background(SidebarSurface(th)), s.BorderColor(dividerCol), s.BorderWidth(0, 1, 0, 0)).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(72), s.Padding(0, 20), s.Align(s.Center), s.Gap(10)).DragWindow().Children(func() {
				ui.Image(icons.Logo).Fit(ui.Contain).Label("MusicGo 标志").Style(s.Width(34), s.Height(34))
				ui.Column().Style(s.Gap(1), s.MinWidth(0)).Children(func() {
					ui.Text("MusicGo").Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(th.TextMain), s.LetterSpacing(-0.2), s.SingleLine(true))
					ui.Text("让音乐，回到桌面").Style(s.FontSize(11), s.TextColor(th.TextMuted), s.SingleLine(true))
				})
			})
			ui.Themed(func() *ui.Theme {
				sidebarTheme := *c.Theme()
				sidebarTheme.Surface = SidebarSurface(th)
				sidebarTheme.SurfaceHover = th.HoverBg
				sidebarTheme.SurfacePressed = th.ActiveBg
				return &sidebarTheme
			}).Style(s.Background(s.Transparent), s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Sidebar(sidebarNav, func() {
					sidebarItem(th, sidebarNav, "recommend", icons.Fire, "发现音乐")
					sidebarItem(th, sidebarNav, "personalized", icons.Sparkles, "为你推荐")

					// 2. 我的媒体库
					ui.SidebarSection("我的媒体库", nil, func() {
						sidebarItem(th, sidebarNav, "playlist", icons.HeartOutline, "我喜欢")
						sidebarItem(th, sidebarNav, "history", icons.History, "最近播放")

						dlItem := sidebarItem(th, sidebarNav, "download", icons.Download, "下载管理")
						dlItem.Children(func() {
							ui.Show(func() bool {
								if dataVer != nil {
									_ = dataVer.Get()
								}
								return downloadActiveCount != nil && downloadActiveCount() > 0
							}, func() {
								ui.Badge(func() string {
									if dataVer != nil {
										_ = dataVer.Get()
									}
									if downloadActiveCount == nil {
										return ""
									}
									return fmt.Sprintf("%d", downloadActiveCount())
								})
							})
						})
					})

					// 3. 自建歌单
					ui.Dynamic(func() {
						if dataVer != nil {
							_ = dataVer.Get()
						}
						var playlists []store.Playlist
						if st != nil {
							playlists, _ = st.ListPlaylists()
						}
						if len(playlists) == 0 && onCreatePlaylist == nil {
							return
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(8, 0, 2, 0)).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Padding(2, 12), s.Align(s.Center)).Children(func() {
								ui.Text("自建歌单").Style(s.FontSize(theme.TextXS), s.FontWeight(s.Semibold), s.TextColor(th.TextMuted), s.LetterSpacing(0.4))
								ui.Spacer()
								if onCreatePlaylist != nil {
									addBtn := ui.ButtonBase().Key("sb_create_playlist").Label("新建歌单").Tooltip("新建歌单").
										Style(
											s.Width(22), s.Height(22), s.Radius(theme.RadiusSm),
											s.Align(s.Center), s.Justify(s.Center),
											s.Cursor(s.CursorPointer),
											s.Hover(s.Background(th.HoverBg)),
											s.Pressed(s.Background(th.ActiveBg)),
										)
									addBtn.Children(func() {
										ui.Icon(icons.Plus).Style(s.Width(13), s.Height(13), s.TextColor(th.TextMuted))
									})
									addBtn.OnClick(onCreatePlaylist)
								}
							})
							for _, pl := range playlists {
								currPl := pl
								title := currPl.Title
								if len([]rune(title)) > 11 {
									title = string([]rune(title)[:10]) + "…"
								}
								sidebarItem(th, sidebarNav, "pl_"+currPl.ID, icons.Note, title)
							}
						})
					})
				}).Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(theme.Space8, theme.Space12, theme.Space8, theme.Space12))
			})

			// Bottom-pinned Plugin Management utility entry above the player bar.
			ui.Column().Style(
				s.Width(s.Fill), s.NoShrink(true),
				s.BorderColor(dividerCol), s.BorderWidth(1, 0, 0, 0),
				s.Dynamic(func() s.Attr {
					return s.Padding(theme.Space8, theme.Space12, PlayerBarHeight()+theme.Space8, theme.Space12)
				}),
			).Children(func() {
				isPlugins := func() bool { return selectedNav.Get() == "plugins" }
				pluginBtn := ui.ButtonBase().Key("sb_plugins_footer").Label("插件管理").Tooltip("插件管理").
					Style(
						s.Width(s.Fill), s.Height(38), s.Radius(theme.RadiusPill),
						s.Padding(0, 14),
						s.Align(s.Center), s.Justify(s.Start), s.Cursor(s.CursorPointer),
						ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}, Colors: true}),
						s.Dynamic(func() s.Attr {
							if isPlugins() {
								return s.Of(s.Background(th.Primary), s.Hover(s.Background(th.PrimaryState(0.06))))
							}
							return s.Of(s.Background(s.Transparent), s.Hover(s.Background(th.HoverBg)))
						}),
					)
				pluginBtn.Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(11)).Children(func() {
						ui.Icon(icons.Plugin).Style(
							s.Width(16), s.Height(16),
							s.TextColor(func() s.Color {
								if isPlugins() {
									return th.OnPrimary()
								}
								return th.TextSub
							}),
						)
						ui.Text("插件管理").Style(
							s.FontSize(theme.TextSub),
							s.Dynamic(func() s.Attr {
								if isPlugins() {
									return s.Of(s.FontWeight(s.Semibold), s.TextColor(th.OnPrimary()))
								}
								return s.Of(s.FontWeight(s.Medium), s.TextColor(th.TextSub))
							}),
						)
					})
				})
				pluginBtn.OnClick(func() {
					selectedNav.Set("plugins")
				})
			})
		})
}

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

// sidebarItem builds a navigation item whose background follows the
// pointer and the selection smoothly.
func sidebarItem(th *theme.Theme, selected *ui.Signal[string], id string, icon *ui.SVG, label string) ui.Element {
	c := ui.Current()
	var item ui.Element
	ui.Themed(func() *ui.Theme {
		nativeTheme := c.Theme()
		color := th.TextMain
		if selected.Get() == id {
			color = th.PrimaryText()
		}
		itemTheme := *nativeTheme
		itemTheme.Accent, itemTheme.AccentText = color, color
		itemTheme.Text = color
		itemTheme.SurfaceHover = th.HoverBg
		itemTheme.SurfacePressed = th.SelectedBg()
		return &itemTheme
	}).Style(s.Background(s.Transparent), s.Width(s.Fill), s.NoShrink(true)).Children(func() {
		item = ui.SidebarItem(id, icon, label).Style(
			s.Cursor(s.CursorPointer),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}, Colors: true}),
			s.Dynamic(func() s.Attr {
				if selected.Get() == id {
					return s.Of(
						s.TextColor(th.PrimaryText()),
						s.Background(th.SelectedBg()),
						s.Hover(s.Background(th.SelectedBg())),
					)
				}
				return s.Of(
					s.TextColor(th.TextMain),
					s.Background(s.Transparent),
					s.Hover(s.Background(th.HoverBg)),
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

	ui.Column().
		Style(s.Width(SidebarWidth), s.NoShrink(true), s.Height(s.Fill), s.Background(SidebarSurface(th)), s.BorderColor(th.Border), s.BorderWidth(0, 1, 0, 0)).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(72), s.Padding(0, 24), s.Align(s.Center), s.Gap(10)).DragWindow().Children(func() {
				ui.Image(icons.Logo).Fit(ui.Contain).Label("MusicGo 标志").Style(s.Width(36), s.Height(36))
				ui.Text("MusicGo").Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(th.TextMain))
			})
			ui.Themed(func() *ui.Theme {
				sidebarTheme := *c.Theme()
				sidebarTheme.Surface = SidebarSurface(th)
				sidebarTheme.SurfaceHover = th.HoverBg
				sidebarTheme.SurfacePressed = th.SelectedBg()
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
						if len(playlists) == 0 {
							return
						}
						ui.SidebarSection("自建歌单", nil, func() {
							for _, pl := range playlists {
								currPl := pl
								title := currPl.Title
								if len([]rune(title)) > 10 {
									title = string([]rune(title)[:9]) + "..."
								}
								sidebarItem(th, sidebarNav, "pl_"+currPl.ID, icons.Note, title)
							}
						})
					})

					// 4. 扩展中心
					ui.SidebarSection("扩展中心", nil, func() {
						sidebarItem(th, sidebarNav, "plugins", icons.Plugin, "插件管理")
					})
				}).Style(s.Width(s.Fill), s.Height(s.Fill), s.Dynamic(func() s.Attr {
					return s.Padding(10, 10, PlayerBarHeight()+10, 10)
				}))
			})
		})
}

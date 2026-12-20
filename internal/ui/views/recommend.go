package views

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/download"
	"musicgo/internal/player"
	"musicgo/internal/plugin"
	"musicgo/internal/plugin/builtin"
	"musicgo/internal/store"
	"musicgo/internal/ui/components"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

// recommendQueries are the searches the discovery page offers, one for each
// of its tabs.
var recommendQueries = []string{"热门", "新歌", "经典", "轻音乐"}

// searchTags are the quick searches the discovery page shows.
var searchTags = []string{"周杰伦", "林俊杰", "陈奕迅", "华语热歌", "纯音乐", "摇滚"}

// RecommendViewState holds state for recommend page.
type RecommendViewState struct {
	mu sync.RWMutex

	activeCategory int
	platform       string
	songs          []plugin.MusicItem
	isLoading      bool
	errMsg         string
	loaded         bool
	pluginRevision uint64
	seq            uint64
	dailyDate      string
	noSources      bool
}

// RecommendSnapshot binds the artwork, visible rows and playback callbacks to
// the same generation and source filter.
type RecommendSnapshot struct {
	Songs     []plugin.MusicItem
	Platforms []PlatformCount
	Total     int
	Category  int
	Source    string
	Loading   bool
	NoSources bool
	Error     string
}

func (s *RecommendViewState) Snapshot() RecommendSnapshot {
	s.mu.RLock()
	out := RecommendSnapshot{Total: len(s.songs), Category: s.activeCategory, Source: s.platform, Loading: s.isLoading, NoSources: s.noSources, Error: s.errMsg}
	counts := make(map[string]int)
	for _, item := range s.songs {
		source := sourceOf(item)
		if _, exists := counts[source]; !exists {
			out.Platforms = append(out.Platforms, PlatformCount{Name: source})
		}
		counts[source]++
		if s.platform == "" || source == s.platform {
			out.Songs = append(out.Songs, item.Clone())
		}
	}
	s.mu.RUnlock()
	for i := range out.Platforms {
		out.Platforms[i].Count = counts[out.Platforms[i].Name]
	}
	sort.SliceStable(out.Platforms, func(i, j int) bool { return out.Platforms[i].Count > out.Platforms[j].Count })
	return out
}

// NewRecommendViewState creates initial recommend state.
func NewRecommendViewState() *RecommendViewState {
	return &RecommendViewState{}
}

// SetActiveCategory sets the tab of the discovery page that is shown.
func (s *RecommendViewState) SetActiveCategory(tab int) {
	s.mu.Lock()
	if s.activeCategory != tab {
		s.platform = ""
	}
	s.activeCategory = tab
	s.mu.Unlock()
}

// SetPlatformFilter narrows the list to the songs of a music source, or
// shows all of them again when it is empty.
func (s *RecommendViewState) SetPlatformFilter(source string) {
	s.mu.Lock()
	s.platform = source
	s.mu.Unlock()
}

// PlatformCount is a music source of the discovery page and how many of
// the songs come from it.
type PlatformCount struct {
	Name  string
	Count int
}

func sourceOf(item plugin.MusicItem) string {
	if item.Platform == "" {
		return "网络"
	}
	return item.Platform
}

// Load gathers the songs the discovery page shows, from the plugins that
// are installed. It does nothing when it already has songs for the tab.
func (s *RecommendViewState) Load(pm *plugin.Manager, invalidate func()) {
	if pm == nil {
		return
	}

	revision := pm.Revision()
	today := time.Now().Format("2006-01-02")
	s.mu.Lock()
	tab := s.activeCategory
	if s.pluginRevision == revision && (s.loaded || s.isLoading) && (tab != 0 || s.dailyDate == today) {
		s.mu.Unlock()
		return
	}
	noSources := len(pm.DiscoveryPlugins()) == 0
	if s.pluginRevision != revision {
		s.songs = nil
		s.platform = ""
	}
	s.pluginRevision = revision
	if tab == 0 {
		s.dailyDate = today
	}
	s.seq++
	seq := s.seq
	s.loaded = false
	s.isLoading = true
	s.errMsg = ""
	s.noSources = noSources
	s.mu.Unlock()

	if invalidate != nil {
		invalidate()
	}

	go func(tab int) {
		var items []plugin.MusicItem
		var err error
		if tab == 0 {
			if inst := pm.GetPlugin(builtin.Platform); inst != nil && pm.DiscoveryPlatform() == builtin.Platform && inst.HasMethod("getDailyRecommend") {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				result, e := inst.GetDailyRecommend(ctx)
				cancel()
				if e == nil && result != nil {
					items = result.MusicList
				}
			}
		}
		if len(items) == 0 {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			query := recommendQueries[max(0, tab-1)%len(recommendQueries)]
			items, err = pm.Search(ctx, query, 1, "music")
			cancel()
		}

		s.mu.Lock()
		if seq != s.seq || revision != pm.Revision() {
			s.mu.Unlock()
			if invalidate != nil {
				invalidate()
			}
			return
		}
		s.isLoading = false
		s.loaded = true
		if noSources {
			s.errMsg = "启用一个音源，开始发现歌曲"
		} else if err != nil {
			s.errMsg = "获取推荐失败，请重试"
		}
		if err == nil || len(items) > 0 || noSources {
			s.songs = items
		}
		s.mu.Unlock()

		if invalidate != nil {
			invalidate()
		}
	}(tab)
}

// Reload refreshes the current category without dropping its source filter.
func (s *RecommendViewState) Reload(pm *plugin.Manager, invalidate func()) {
	s.mu.Lock()
	s.loaded = false
	s.isLoading = false
	s.mu.Unlock()
	s.Load(pm, invalidate)
}

// SelectCategory shows another tab of the discovery page, and gathers its
// songs again when it is another one than the tab that is shown.
func (s *RecommendViewState) SelectCategory(tab int, pm *plugin.Manager, invalidate func()) {
	s.mu.Lock()
	changed := s.activeCategory != tab
	s.activeCategory = tab
	if changed {
		s.platform = ""
	}
	s.mu.Unlock()

	if changed {
		s.Reload(pm, invalidate)
	}
}

type recommendListRow struct {
	key   string
	kind  int // 0: header, 1: song, 2: footer
	index int
	song  plugin.MusicItem
}

// RenderRecommend renders the modern native MyGo music discovery and recommendation page.
func RenderRecommend(
	th *theme.Theme,
	state *RecommendViewState,
	eng *player.Engine,
	pm *plugin.Manager,
	st *store.Store,
	dlMgr *download.Manager,
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	getBackdrop func(string) *ui.Bitmap,
	invalidate func(),
	onSearchTag func(tag string),
	navigate func(string),
) {
	state.Load(pm, invalidate)

	snapMemo := ui.NewMemoFunc(func() RecommendSnapshot {
		if sigs.DataVer != nil {
			_ = sigs.DataVer.Get()
		}
		return state.Snapshot()
	}, nil)

	rowsMemo := ui.NewMemoFunc(func() []recommendListRow {
		songs := snapMemo.Get().Songs
		rows := make([]recommendListRow, 0, len(songs)+2)
		rows = append(rows, recommendListRow{key: "__header__", kind: 0})
		for i, item := range songs {
			rows = append(rows, recommendListRow{
				key:   string(item.Key()),
				kind:  1,
				index: i,
				song:  item,
			})
		}
		rows = append(rows, recommendListRow{key: "__footer__", kind: 2})
		return rows
	}, nil)

	catSig := ui.NewSignal(snapMemo.Peek().Category)
	ui.Watch(func() int { return snapMemo.Get().Category }, func(cat, _ int) {
		catSig.Set(cat)
	})

	ui.List(rowsMemo, func(r recommendListRow) string { return r.key }, func(row recommendListRow, _ ui.ListRow) {
		switch row.kind {
		case 2:
			ui.Box().Style(style.Width(style.Fill), style.Height(func() style.Length {
				return style.Px(components.ChromeBottom())
			}))
			return
		case 1:
			var play func()
			if eng != nil {
				play = func() {
					songs := snapMemo.Peek().Songs
					if row.index >= 0 && row.index < len(songs) {
						eng.SetQueue(songs, row.index)
					}
				}
			}
			renderMusicRow(th, row.song, songRowOptions{Index: row.index, Play: play}, eng, st, dlMgr, sigs, getImage, invalidate, nil, nil)
			return
		}

		// Header row (kind == 0)
		ui.Column().Style(
			style.Width(style.Fill),
			style.Dynamic(func() style.Attr {
				gap := float32(18)
				if components.PageWidth() < 836 {
					gap = 14
				}
				return style.Of(style.Gap(gap), style.Padding(components.ChromeTop(), 0, gap, 0))
			}),
		).Children(func() {
			heroText, heroMuted := th.TextMain, th.TextSub
			getHeroBackdrop := func() *ui.Bitmap {
				songs := snapMemo.Get().Songs
				if len(songs) > 0 && songs[0].Artwork != "" && getBackdrop != nil {
					return getBackdrop(songs[0].Artwork)
				}
				return nil
			}
			renderRecommendationHero(th, getHeroBackdrop, func(artSize, titleSize float32) {
				// Left: kicker, huge title, summary & pill CTAs over the tint field
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(8)).Children(func() {
					ui.Text(func() string {
						cat := snapMemo.Get().Category
						if cat == 0 {
							now := time.Now()
							weekdays := []string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
							return fmt.Sprintf("%d月%d日 · %s", int(now.Month()), now.Day(), weekdays[now.Weekday()])
						}
						labels := []string{"每日推荐", "热门单曲", "近期发行", "经典回顾", "纯音乐"}
						if cat >= 0 && cat < len(labels) {
							return labels[cat]
						}
						return "发现音乐"
					}).Style(style.FontSize(12), style.FontWeight(style.Bold), style.LetterSpacing(2.2), style.TextColor(th.KickerColor()), style.SingleLine(true), style.Ellipsis("…"))

					ui.Text(func() string {
						titles := []string{"每日推荐", "大家都在听", "新歌首发", "岁月留声", "安静听一会"}
						cat := snapMemo.Get().Category
						if cat >= 0 && cat < len(titles) {
							return titles[cat]
						}
						return "发现音乐"
					}).Style(
						style.FontSize(titleSize), style.FontWeight(style.Bold),
						style.LetterSpacing(-1.2), style.LineHeight(1.05), style.TextColor(heroText), style.SingleLine(true), style.Ellipsis("…"),
					)

					ui.Text(func() string {
						snap := snapMemo.Get()
						songs := snap.Songs
						if len(songs) == 0 {
							return "搜索喜欢的歌手，开始今天的音乐"
						}
						totalSec := 0
						for _, item := range songs {
							totalSec += int(item.Duration)
						}
						mins := max(1, (totalSec+30)/60)
						if snap.Category == 0 {
							return fmt.Sprintf("%d 首今日精选 · 约 %d 分钟", len(songs), mins)
						}
						return fmt.Sprintf("%d 首单曲 · 约 %d 分钟", len(songs), mins)
					}).Style(style.FontSize(13), style.TextColor(heroMuted), style.SingleLine(true), style.Ellipsis("…"))

					ui.Row().Style(style.Margin(6, 0, 0, 0), style.Align(style.Center), style.Gap(10)).Children(func() {
						components.HeroButton(th, "播放全部", true).Key("rec_play_all").
							Disabled(func() bool { return eng == nil || len(snapMemo.Get().Songs) == 0 }).
							OnClick(func() {
								songs := snapMemo.Peek().Songs
								if len(songs) > 0 && eng != nil {
									eng.SetQueue(songs, 0)
								}
							})

						isFav := func() bool {
							songs := snapMemo.Get().Songs
							return len(songs) > 0 && st != nil && st.IsFavorite(songs[0].Key())
						}
						favorite := ui.ButtonBase().Key("rec_favorite").
							Label(func() string {
								if isFav() {
									return "已收藏首曲"
								}
								return "收藏首曲"
							}).
							Tooltip(func() string {
								if isFav() {
									return "已收藏首曲"
								}
								return "收藏首曲"
							}).
							FocusRingColor(heroText).
							Style(
								style.Width(40), style.Height(40), style.Radius(theme.RadiusPill),
								style.BorderWidth(1), style.BorderColor(th.Border),
								style.Hover(style.Background(th.HoverBg)),
								style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
								ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}, Colors: true}),
							).
							Disabled(func() bool { return st == nil || len(snapMemo.Get().Songs) == 0 })

						favorite.Children(func() {
							ui.Icon(func() *ui.SVG {
								if isFav() {
									return icons.Heart
								}
								return icons.HeartOutline
							}).Style(
								style.Width(16), style.Height(16),
								style.TextColor(func() style.Color {
									if isFav() {
										if th.AccentPink.A != 0 {
											return th.AccentPink
										}
										return th.PrimaryText()
									}
									return th.TextMain
								}),
							)
						})
						favorite.OnClick(func() {
							songs := snapMemo.Peek().Songs
							if st != nil && len(songs) > 0 {
								st.ToggleFavoriteAsync(songs[0], invalidate)
							}
						})
					})
				})
				// Right: large artwork card over the tint field (with subtle calendar stamp on 每日推荐)
				coverBox := ui.Box().Label("推荐唱片封面").
					Style(
						style.Width(artSize), style.Height(artSize), style.NoShrink(true),
						style.Radius(12), style.Overflow(style.Clip), style.Background(th.ActiveBg),
						style.Shadow(style.BoxShadow{X: 0, Y: 16, Blur: 40, Color: style.RGBA(40, 20, 12, 0.28)}),
						style.Align(style.Center), style.Justify(style.Center),
					)
				coverBox.Children(func() {
					ui.Dynamic(func() {
						songs := snapMemo.Get().Songs
						art := ""
						if len(songs) > 0 {
							art = songs[0].Artwork
						}
						components.CoverImage(getImage, art, ui.Cover, 0, icons.Album, artSize*0.24, heroMuted)
					})
					ui.Show(func() bool { return snapMemo.Get().Category == 0 }, func() {
						now := time.Now()
						weekdays := []string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
						ui.Column().Style(
							style.Position(style.Absolute), style.Top(0), style.Left(0),
							style.Width(style.Fill), style.Height(style.Fill),
							style.Background(style.RGBA(16, 16, 18, 0.36)),
							style.Align(style.Center), style.Justify(style.Center), style.Gap(2),
						).Children(func() {
							ui.Text(weekdays[now.Weekday()]).Style(
								style.FontSize(11), style.LetterSpacing(1.2),
								style.TextColor(style.Hex("#FCFBF9").Alpha(0.86)),
							)
							ui.Text(fmt.Sprintf("%d", now.Day())).Style(
								style.Font(theme.DisplaySerifFont),
								style.FontSize(artSize*0.40), style.FontWeight(style.Regular),
								style.LineHeight(1.0), style.TextColor(style.Hex("#FCFBF9")),
							)
						})
					})
				})

			})

			// Category tabs & quick search tags
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Align(style.Center), style.Gap(12)).Children(func() {
				renderTabs(catSig, "每日推荐", "热门", "新歌", "经典", "轻音乐").Key("rec_tabs").OnChange(func() {
					state.SetActiveCategory(catSig.Peek())
					state.Reload(pm, invalidate)
				})
				ui.Show(func() bool { return components.PageWidth() >= 836 }, func() {
					ui.Spacer()
					ui.Row().Style(style.Wrap(true), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
						for _, tag := range searchTags {
							currTag := tag
							btn := ui.ButtonBase().Key("rec_tag_"+currTag).Group().
								Style(
									style.Height(28), style.Padding(0, 12), style.Radius(theme.RadiusPill),
									style.Background(style.Transparent), style.BorderWidth(1), style.BorderColor(th.Border),
									style.Hover(style.Of(style.Background(th.HoverBg), style.BorderColor(th.Primary.Alpha(0.35)))),
									style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
									ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}, Colors: true}),
								)
							btn.Children(func() {
								ui.Text(currTag).Style(
									style.FontSize(12), style.TextColor(th.TextSub),
									style.GroupHover(style.TextColor(th.TextMain)),
									style.GroupFocusWithin(style.TextColor(th.TextMain)),
								)
							})
							btn.OnClick(func() {
								if onSearchTag != nil {
									onSearchTag(currTag)
								}
							})
						}
					})
				})
			})

			renderSongColumnHeader(th)

			// Loading / Error / Empty banners
			ui.Dynamic(func() {
				snap := snapMemo.Get()
				songs := snap.Songs
				if snap.Loading {
					if len(songs) == 0 {
						renderSongSkeleton(th)
						return
					}
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Spinner().Label("正在更新").Style(style.TextColor(th.TextSub))
						ui.Text("正在更新推荐").Style(style.FontSize(12), style.TextColor(th.TextSub))
					})
				}
				if snap.Error != "" {
					ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(12), style.Align(style.Center)).Children(func() {
						message := snap.Error
						if len(songs) > 0 {
							message = "更新失败，正在显示上次推荐"
						}
						color := th.Danger
						if snap.NoSources {
							color = th.TextSub
						}
						ui.Text(message).Style(style.MinWidth(0), style.FontSize(13), style.TextColor(color))
						if snap.NoSources {
							components.Button("管理插件").Key("rec_plugins").OnClick(func() {
								if navigate != nil {
									navigate("plugins")
								}
							})
						} else {
							components.Button("重试").Key("rec_retry").Disabled(snap.Loading).OnClick(func() {
								state.Reload(pm, invalidate)
							})
						}
					})
				}
				if len(songs) == 0 && snap.Error == "" {
					message := "暂无可展示的推荐曲目"
					if snap.Source != "" {
						message = "该音源暂无曲目"
					}
					components.EmptyState(th, icons.Note, message)
				}
			})
		})
	}).Scrollbars(false).Style(
		style.Grow(1), style.MinHeight(0), style.Width(style.Fill),
		style.Dynamic(func() style.Attr {
			pad := components.PagePadding()
			return style.Padding(0, pad, 0, pad)
		}),
	).Label("发现音乐")
}

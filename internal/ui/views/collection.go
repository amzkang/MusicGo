package views

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/download"
	"musicgo/internal/player"
	"musicgo/internal/plugin"
	"musicgo/internal/store"
	"musicgo/internal/ui/components"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

type CollectionSnapshot struct {
	Item           plugin.MusicItem
	Kind           string
	Items          []plugin.MusicItem
	Page           int
	IsEnd, Loading bool
	Error          string
}

func cloneMusicItems(items []plugin.MusicItem) []plugin.MusicItem {
	out := make([]plugin.MusicItem, len(items))
	for i, item := range items {
		out[i] = item.Clone()
	}
	return out
}

func (s *SearchViewState) HasCollection() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.detail != nil
}

func (s *SearchViewState) BackToResults() {
	s.mu.Lock()
	if s.detailCancel != nil {
		s.detailCancel()
	}
	s.detail = nil
	s.detailSeq++
	s.mu.Unlock()
}

func (s *SearchViewState) OpenCollection(pm *plugin.Manager, item plugin.MusicItem, kind string, redraw func()) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if s.detailCancel != nil {
		s.detailCancel()
	}
	s.detailSeq++
	seq := s.detailSeq
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	s.detailCancel = cancel
	s.detail = &CollectionSnapshot{Item: item.Clone(), Kind: kind, Loading: true}
	s.mu.Unlock()

	if s.CollectionFilter != nil {
		s.CollectionFilter.Set("")
	}
	if s.CollectionNotice != nil {
		s.CollectionNotice.Set("")
	}
	if redraw != nil {
		redraw()
	}
	go func() {
		defer cancel()
		s.loadCollection(ctx, seq, 1, pm, item.Clone(), kind, redraw)
	}()
}

func (s *SearchViewState) LoadMore(pm *plugin.Manager, redraw func()) {
	s.mu.Lock()
	if s.closed || s.detail == nil || s.detail.Loading || s.detail.IsEnd {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	s.detailCancel = cancel
	seq, page, item, kind := s.detailSeq, s.detail.Page+1, s.detail.Item.Clone(), s.detail.Kind
	s.detail.Loading = true
	s.detail.Error = ""
	s.mu.Unlock()
	if redraw != nil {
		redraw()
	}
	go func() {
		defer cancel()
		s.loadCollection(ctx, seq, page, pm, item, kind, redraw)
	}()
}

func (s *SearchViewState) loadCollection(ctx context.Context, seq uint64, page int, pm *plugin.Manager, item plugin.MusicItem, kind string, redraw func()) {
	var result *plugin.CollectionResult
	var err error
	if pm == nil {
		err = fmt.Errorf("音源插件未加载")
	} else {
		switch kind {
		case "album":
			result, err = pm.GetAlbumInfo(ctx, item, page)
		case "sheet":
			result, err = pm.GetMusicSheetInfo(ctx, item, page)
		case "artist":
			result, err = pm.GetArtistWorks(ctx, item, page)
		default:
			err = fmt.Errorf("不支持的搜索分类")
		}
	}
	s.mu.Lock()
	if s.closed || s.detail == nil || seq != s.detailSeq || errors.Is(ctx.Err(), context.Canceled) {
		s.mu.Unlock()
		return
	}
	d := s.detail
	d.Loading = false
	if err != nil {
		var unsupported *plugin.MethodError
		if errors.As(err, &unsupported) {
			d.Error = "此音源暂不支持这类详情"
		} else {
			d.Error = "加载失败: " + err.Error()
		}
	} else if result != nil {
		seen := make(map[plugin.SongKey]bool, len(d.Items))
		for _, song := range d.Items {
			seen[song.Key()] = true
		}
		for _, song := range result.MusicList {
			if !seen[song.Key()] {
				seen[song.Key()] = true
				d.Items = append(d.Items, song.Clone())
			}
		}
		d.Page = page
		d.IsEnd = result.IsEnd || len(result.MusicList) == 0
	}
	if s.detailCancel != nil {
		s.detailCancel()
		s.detailCancel = nil
	}
	s.mu.Unlock()
	if redraw != nil {
		redraw()
	}
}

func renderCollectionResults(th *theme.Theme, state *SearchViewState, items []plugin.MusicItem, tab int, pm *plugin.Manager, redraw func()) {
	kind := searchTypeForTab(tab)
	ui.ScrollView().Scrollbars(false).Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			for i, item := range items {
				i, item := i, item
				row := ui.Row().Key(fmt.Sprintf("search_collection_%d", i)).
					Style(style.Width(style.Fill), style.Padding(12, 14), style.Gap(12), style.Align(style.Center), style.Background(th.CardBg), style.Radius(8))
				row.Children(func() {
					ui.Column().Style(style.Grow(1), style.Gap(4)).Children(func() {
						ui.Text(item.Title).Style(style.FontSize(15), style.FontWeight(style.Bold), style.TextColor(th.TextMain))
						if item.Artist != "" {
							ui.Text(item.Artist).Style(style.FontSize(12), style.TextColor(th.TextSub))
						}
					})
					components.Button("打开").Key(fmt.Sprintf("collection_open_%d", i)).OnClick(func() {
						state.OpenCollection(pm, item, kind, redraw)
					})
				})
				row.OnPointer(func(ev ui.PointerEvent) {
					if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
						state.OpenCollection(pm, item, kind, redraw)
					}
				})
			}
		})
	})
}

func collectionKindLabel(kind string) string {
	switch kind {
	case "sheet":
		return "歌单"
	case "artist":
		return "歌手"
	}
	return "专辑"
}

type collectionEntry struct {
	index int
	song  plugin.MusicItem
}

func renderCollection(
	th *theme.Theme,
	state *SearchViewState,
	snapMemo *ui.Memo[SearchSnapshot],
	pm *plugin.Manager,
	eng *player.Engine,
	st *store.Store,
	dl *download.Manager,
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	redraw func(),
) {
	detailMemo := ui.NewMemoFunc(func() CollectionSnapshot {
		if d := snapMemo.Get().Collection; d != nil {
			return *d
		}
		return CollectionSnapshot{}
	}, nil)

	visibleMemo := ui.NewMemoFunc(func() []collectionEntry {
		detail := detailMemo.Get()
		filter := strings.ToLower(strings.TrimSpace(state.CollectionFilter.Get()))
		out := make([]collectionEntry, 0, len(detail.Items))
		for i, song := range detail.Items {
			if filter == "" || strings.Contains(strings.ToLower(song.Title+" "+song.Artist+" "+song.Album), filter) {
				out = append(out, collectionEntry{index: i, song: song})
			}
		}
		return out
	}, nil)

	var listEl *ui.ListElement[collectionEntry, plugin.SongKey]

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), components.PagePaddingAttr(), style.Gap(12)).Children(func() {
		ui.Row().Style(style.Width(style.Fill)).Children(func() {
			components.BackButton(th, "返回搜索").Key("collection_back").OnClick(func() {
				state.BackToResults()
				if redraw != nil {
					redraw()
				}
			})
		})

		// Apple library header: no card, big title on the page surface.
		ui.Row().Key("collection_hero").Style(style.Width(style.Fill), style.NoShrink(true), style.Gap(16), style.Align(style.End)).Children(func() {
			ui.Show(func() bool {
				art := detailMemo.Get().Item.Artwork
				return art != "" && getImage != nil && getImage(art) != nil
			}, func() {
				ui.Image(func() ui.ImageSource {
					art := detailMemo.Get().Item.Artwork
					if art == "" || getImage == nil {
						return nil
					}
					if bm := getImage(art); bm != nil {
						return bm
					}
					return nil
				}).Fit(ui.Cover).Style(style.Width(72), style.Height(72), style.Radius(10))
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
				ui.Text(func() string { return detailMemo.Get().Item.Title }).Style(style.FontSize(34), style.FontWeight(style.Bold), style.LetterSpacing(-0.5), style.TextColor(th.TextMain), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				ui.Text(func() string {
					d := detailMemo.Get()
					label := collectionKindLabel(d.Kind)
					if d.Item.Artist != "" {
						label += " · " + d.Item.Artist
					}
					return fmt.Sprintf("%s · %d 首", label, len(d.Items))
				}).Style(style.FontSize(13), style.TextColor(th.TextSub), style.SingleLine(true), style.Ellipsis("…"))
			})
			ui.Row().Style(style.Gap(10), style.Align(style.Center), style.NoShrink(true)).Children(func() {
				ui.DynamicOn(func() bool { return detailMemo.Get().IsEnd }, func(isEnd bool) {
					playLabel := "播放全部"
					if !isEnd {
						playLabel = "播放已加载"
					}
					components.HeroButton(th, playLabel, true).Key("collection_play_all").
						Disabled(func() bool { return len(detailMemo.Get().Items) == 0 || eng == nil }).
						OnClick(func() {
							items := detailMemo.Peek().Items
							if eng != nil && len(items) > 0 {
								eng.SetQueue(items, 0)
							}
						})
				})
				components.HeroButton(th, "定位当前歌曲", false).Key("collection_locate").OnClick(func() {
					detail := detailMemo.Peek()
					if eng != nil {
						if song := eng.CurrentSong(); song != nil {
							for i, item := range detail.Items {
								if item.Key() == song.Key() {
									state.CollectionFilter.Set("")
									ui.Flush()
									if listEl != nil {
										listEl.ScrollTo(i, style.Center)
									}
									return
								}
							}
						}
					}
					state.CollectionNotice.Set("当前歌曲不在已加载范围")
				})
			})
		})

		ui.Show(func() bool { return detailMemo.Get().Error != "" }, func() {
			ui.Text(func() string { return detailMemo.Get().Error }).Style(style.FontSize(13), style.TextColor(th.Danger))
		})

		ui.Show(func() bool {
			d := detailMemo.Get()
			return len(d.Items) == 0
		}, func() {
			ui.Dynamic(func() {
				d := detailMemo.Get()
				if d.Loading {
					ui.Row().Key("collection_loading").Style(style.Width(style.Fill), style.Height(160), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
						ui.Spinner().Label("正在加载").Style(style.TextColor(th.TextSub))
						ui.Text("正在加载").Style(style.FontSize(13), style.TextColor(th.TextSub))
					})
				} else if d.Error == "" {
					components.EmptyState(th, icons.Note, "暂无歌曲")
				}
			})
		}, func() {
			ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.SearchField(state.CollectionFilter).Placeholder("筛选歌曲").Key("collection_filter").
					Style(style.Width(240), style.MinWidth(120), style.Shrink(1)).
					OnChange(func() {
						state.CollectionNotice.Set("")
					})
				ui.Show(func() bool { return !detailMemo.Get().IsEnd }, func() {
					ui.Text(func() string { return fmt.Sprintf("已加载 %d 首", len(detailMemo.Get().Items)) }).
						Style(style.FontSize(12), style.TextColor(th.TextSub))
				})
				ui.Show(func() bool { return state.CollectionNotice.Get() != "" }, func() {
					ui.Text(state.CollectionNotice).Style(style.FontSize(12), style.TextColor(th.TextSub), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				})
			})

			listEl = ui.List(visibleMemo, func(e collectionEntry) plugin.SongKey { return e.song.Key() }, func(entry collectionEntry, _ ui.ListRow) {
				var play func()
				if eng != nil {
					play = func() {
						items := detailMemo.Peek().Items
						if entry.index >= 0 && entry.index < len(items) {
							eng.SetQueue(items, entry.index)
						}
					}
				}
				renderMusicRow(th, entry.song, songRowOptions{Index: entry.index, Play: play}, eng, st, dl, sigs, getImage, redraw, func(message string) {
					state.CollectionNotice.Set(message)
				}, nil)
			}).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
			listEl.Scrollbars(false)

			ui.Show(func() bool { return !detailMemo.Get().IsEnd }, func() {
				ui.Dynamic(func() {
					d := detailMemo.Get()
					if d.Loading && d.Page > 1 {
						ui.Row().Key("collection_more_loading").Style(style.Width(style.Fill), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							ui.Spinner().Label("加载中").Style(style.TextColor(th.TextSub))
						})
					} else {
						label := "加载更多"
						if d.Error != "" {
							label = "重试"
						}
						ui.Row().Key("collection_more_row").Style(style.Width(style.Fill), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							components.HeroButton(th, label, false).Key("collection_more").OnClick(func() {
								state.LoadMore(pm, redraw)
							})
						})
					}
				})
			})
		})
	})
}

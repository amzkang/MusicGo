package views

import (
	"context"
	"strings"
	"sync"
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

// SearchViewState owns background requests under mu; list and filter input
// state remain on the UI thread.
type SearchViewState struct {
	mu               sync.RWMutex
	query            string
	activeTab        int
	isSearching      bool
	results          []plugin.MusicItem
	errMsg           string
	seq              uint64
	cancel           context.CancelFunc
	closed           bool
	detail           *CollectionSnapshot
	detailSeq        uint64
	detailCancel     context.CancelFunc
	CollectionFilter *ui.Signal[string]
	CollectionNotice *ui.Signal[string]
}

type SearchSnapshot struct {
	Query      string
	Tab        int
	Searching  bool
	Error      string
	Total      int
	Items      []plugin.MusicItem
	Collection *CollectionSnapshot
}

func NewSearchViewState() *SearchViewState {
	return &SearchViewState{
		CollectionFilter: ui.NewSignal(""),
		CollectionNotice: ui.NewSignal(""),
	}
}

// Snapshot makes one generation of query, results and source counts visible.
func (s *SearchViewState) Snapshot() SearchSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := SearchSnapshot{Query: s.query, Tab: s.activeTab, Searching: s.isSearching, Error: s.errMsg, Total: len(s.results)}
	if s.detail != nil {
		detail := *s.detail
		detail.Item = detail.Item.Clone()
		detail.Items = cloneMusicItems(detail.Items)
		out.Collection = &detail
		return out
	}
	for _, item := range s.results {
		out.Items = append(out.Items, item.Clone())
	}
	return out
}

// Close cancels work before plugins are shut down and rejects late results.
func (s *SearchViewState) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.seq++
	s.detailSeq++
	s.isSearching = false
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.detailCancel != nil {
		s.detailCancel()
		s.detailCancel = nil
	}
}

func (s *SearchViewState) PerformSearch(pm *plugin.Manager, query string, tab int, invalidate func()) {
	query = strings.TrimSpace(query)
	if query == "" {
		return
	}
	var revision uint64
	if pm != nil {
		revision = pm.Revision()
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if s.cancel != nil {
		s.cancel()
	}
	if s.detailCancel != nil {
		s.detailCancel()
		s.detailCancel = nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	s.cancel = cancel
	s.detail = nil
	s.detailSeq++
	s.query, s.activeTab = query, tab
	s.isSearching, s.errMsg, s.results = true, "", nil
	s.seq++
	seq := s.seq
	s.mu.Unlock()
	if invalidate != nil {
		invalidate()
	}
	go func() {
		defer cancel()
		var items []plugin.MusicItem
		var err error
		if pm != nil {
			items, err = pm.Search(ctx, query, 1, searchTypeForTab(tab))
		}
		s.mu.Lock()
		if s.closed || seq != s.seq {
			s.mu.Unlock()
			return
		}
		s.cancel = nil
		s.isSearching = false
		switch {
		case pm == nil:
			s.errMsg = "音源插件未加载"
		case revision != pm.Revision():
			s.errMsg = "音源已更新，请重试搜索"
		case err != nil && len(items) == 0:
			if ctx.Err() == context.DeadlineExceeded {
				s.errMsg = "搜索超时，请重试"
			} else if len(pm.ListPlugins()) == 0 {
				s.errMsg = "未安装可用的音源插件，请先到插件管理安装"
			} else {
				s.errMsg = "搜索失败，请重试或更换音源"
			}
		default:
			s.results = cloneMusicItems(items)
		}
		s.mu.Unlock()
		if invalidate != nil {
			invalidate()
		}
	}()
}

// searchTypeForTab maps a tab of the search view to the kind of search the
// plugins are asked for.
func searchTypeForTab(tab int) string {
	switch tab {
	case 1:
		return "album"
	case 2:
		return "sheet"
	case 3:
		return "artist"
	default:
		return "music"
	}
}

// RenderSearch renders only a snapshot; requests run in the background.
func RenderSearch(
	th *theme.Theme,
	state *SearchViewState,
	pm *plugin.Manager,
	eng *player.Engine,
	st *store.Store,
	dlMgr *download.Manager,
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	invalidate func(),
) {
	if state.CollectionFilter == nil {
		state.CollectionFilter = ui.NewSignal("")
	}
	if state.CollectionNotice == nil {
		state.CollectionNotice = ui.NewSignal("")
	}

	snapMemo := ui.NewMemoFunc(func() SearchSnapshot {
		if sigs.DataVer != nil {
			_ = sigs.DataVer.Get()
		}
		return state.Snapshot()
	}, nil)

	ui.Show(func() bool { return snapMemo.Get().Collection != nil }, func() {
		renderCollection(th, state, snapMemo, pm, eng, st, dlMgr, sigs, getImage, invalidate)
	}, func() {
		tabSig := ui.NewSignal(snapMemo.Peek().Tab)
		ui.Watch(func() int { return snapMemo.Get().Tab }, func(tab, _ int) {
			tabSig.Set(tab)
		})

		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), components.PagePaddingAttr(), style.Gap(14)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text(func() string { return "搜索：" + snapMemo.Get().Query }).
					Style(style.Grow(1), style.FontSize(24), style.FontWeight(style.Bold), style.TextColor(th.TextMain), style.MinWidth(0), style.MinHeight(32), style.SingleLine(true), style.Ellipsis("…"))
				ui.Text(func() string { return "找到 " + itoa(snapMemo.Get().Total) + " 条结果" }).
					Style(style.FontSize(12), style.TextColor(th.TextMuted))
			})
			renderTabs(tabSig, "单曲", "专辑", "歌单", "歌手").Key("search_tabs").OnChange(func() {
				snap := snapMemo.Peek()
				state.PerformSearch(pm, snap.Query, tabSig.Peek(), invalidate)
			})

			ui.Dynamic(func() {
				snap := snapMemo.Get()
				if snap.Searching {
					renderSongSkeleton(th)
					return
				}
				if snap.Error != "" {
					ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
						ui.Text(snap.Error).Style(style.FontSize(13), style.TextColor(th.Danger))
						components.Button("重试").Key("search_retry").Style(style.AlignSelf(style.Start)).Disabled(pm == nil).OnClick(func() {
							state.PerformSearch(pm, snap.Query, snap.Tab, invalidate)
						})
					})
					return
				}
				if len(snap.Items) == 0 {
					message := "未找到相关结果"
					if snap.Query == "" {
						message = "输入歌曲、歌手或专辑开始搜索"
					}
					components.EmptyState(th, icons.Search, message)
					return
				}
				if snap.Tab != 0 {
					renderCollectionResults(th, state, snap.Items, snap.Tab, pm, invalidate)
					return
				}
				items := snap.Items
				ui.List(items, func(it plugin.MusicItem) plugin.SongKey { return it.Key() }, func(item plugin.MusicItem, r ui.ListRow) {
					var play func()
					if eng != nil {
						play = func() { eng.SetQueue(items, r.Index()) }
					}
					renderMusicRow(th, item, songRowOptions{IndexFn: r.Index, Play: play}, eng, st, dlMgr, sigs, getImage, invalidate, nil, nil)
				}).Scrollbars(false).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))
			})
		})
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

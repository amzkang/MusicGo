package views

import (
	"context"
	"fmt"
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

// AccountViewState holds the read-only account library: the profile and the
// sheets of the one plugin that is logged in and exports the account hooks.
// Everything loads in the background; the renderers only take snapshots.
type AccountViewState struct {
	mu sync.RWMutex

	platform string
	userID   string
	loggedIn bool
	profile  plugin.UserProfile
	logoURL  string

	sheets     []plugin.UserSheet
	sheetsDone bool
	sheetsErr  string

	// selected names the open sheet; "" shows the sheet home.
	selected  string
	songCache map[string]*accountSongs
	songSeq   uint64
	songCtx   context.CancelFunc

	rev        uint64
	refreshSeq uint64
	preferred  string

	// Scroll positions belong to the UI thread, independently of async data.
	sheetsScroll *ui.ScrollState
}

// accountSongs is one sheet's loaded pages.
type accountSongs struct {
	items   []plugin.MusicItem
	page    int
	isEnd   bool
	loading bool
	err     string
}

func NewAccountViewState() *AccountViewState {
	return &AccountViewState{
		songCache:    map[string]*accountSongs{},
		sheetsScroll: ui.NewScrollState(),
	}
}

// AccountChipData is the snapshot the header chip draws.
type AccountChipData struct {
	Platform string
	Nickname string
	Avatar   string
	Logo     string
	VipLabel string
}

// MaybeRefresh reloads the account state once per plugin revision: profile,
// sheets and the open sheet's songs. It is cheap when nothing changed.
func (s *AccountViewState) MaybeRefresh(pm *plugin.Manager, cm *store.ConfigManager, invalidate func()) {
	if pm == nil {
		return
	}
	preferred := ""
	if cm != nil {
		preferred = cm.AccountPlatformValue()
	}
	s.mu.Lock()
	rev := pm.Revision()
	if s.rev == rev && s.preferred == preferred {
		s.mu.Unlock()
		return
	}
	s.rev = rev
	s.preferred = preferred
	s.refreshSeq++
	seq := s.refreshSeq
	s.mu.Unlock()

	go func() {
		platform := ""
		logo := ""
		var vars map[string]string
		for _, meta := range pm.ListPlugins() {
			stored := pm.StoredUserVars(meta.Platform)
			if pm.SupportsAccountData(meta.Platform) && len(stored) > 0 && (platform == "" || meta.Platform == preferred) {
				platform = meta.Platform
				vars = stored
				logo = ""
				if v, ok := meta.Hints["logo"].(string); ok {
					logo = v
				}
				if platform == preferred {
					break
				}
			}
		}

		s.mu.Lock()
		if s.refreshSeq != seq || pm.Revision() != rev {
			s.mu.Unlock()
			return
		}
		sameAccount := s.platform == platform && s.userID == vars["userid"]
		if !sameAccount || platform == "" {
			if s.songCtx != nil {
				s.songCtx()
			}
			s.songSeq++
			s.profile = plugin.UserProfile{Nickname: vars["nickname"], Avatar: vars["avatar"]}
			s.sheets = nil
			s.sheetsDone = false
			s.sheetsErr = ""
			s.selected = ""
			s.songCache = map[string]*accountSongs{}
		}
		if platform == "" {
			// Logged out (or the plugin is gone): the account library closes.
			s.platform = ""
			s.userID = ""
			s.loggedIn = false
			s.logoURL = ""
			s.mu.Unlock()
			if invalidate != nil {
				invalidate()
			}
			return
		}
		s.platform = platform
		s.userID = vars["userid"]
		s.loggedIn = true
		s.logoURL = logo
		s.mu.Unlock()
		if invalidate != nil {
			invalidate()
		}

		// A transient profile failure gets one retry. Each operation owns its
		// deadline, so profile/VIP latency cannot consume the sheets' budget.
		for attempt := 0; attempt < 2; attempt++ {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			profile, err := pm.GetUserProfile(ctx, platform)
			cancel()
			s.mu.Lock()
			if s.refreshSeq != seq || pm.Revision() != rev {
				s.mu.Unlock()
				return
			}
			if err == nil && profile != nil {
				s.profile = *profile
			}
			s.mu.Unlock()
			if err == nil {
				if invalidate != nil {
					invalidate()
				}
				break
			}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		sheets, serr := pm.GetUserSheets(ctx, platform)
		cancel()

		s.mu.Lock()
		if s.refreshSeq != seq || pm.Revision() != rev {
			s.mu.Unlock()
			return
		}
		if serr != nil {
			s.sheetsErr = "歌单加载失败: " + serr.Error()
		} else {
			s.sheetsErr = ""
			s.sheets = append([]plugin.UserSheet(nil), sheets...)
			s.sheetsDone = true
		}
		s.mu.Unlock()

		if invalidate != nil {
			invalidate()
		}

		// Reopen the sheet that was open, from its first page.
		s.mu.RLock()
		open := s.selected
		s.mu.RUnlock()
		if open != "" {
			s.reloadOpenSheet(pm, open, invalidate)
		}
		if serr == nil {
			go s.loadMissingSheetCovers(pm, platform, rev, seq, sheets, invalidate)
		}
	}()
}

// loadMissingSheetCovers fetches only the first page, off the UI thread.
func (s *AccountViewState) loadMissingSheetCovers(pm *plugin.Manager, platform string, rev, seq uint64, sheets []plugin.UserSheet, invalidate func()) {
	for _, sheet := range sheets {
		if sheet.CoverImg != "" {
			continue
		}
		s.mu.RLock()
		valid := s.refreshSeq == seq && s.platform == platform && pm.Revision() == rev
		s.mu.RUnlock()
		if !valid {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		result, err := pm.GetSheetSongs(ctx, platform, sheet.ID, 1)
		cancel()
		if err != nil || result == nil || len(result.Data) == 0 || result.Data[0].Artwork == "" {
			continue
		}
		s.mu.Lock()
		if s.refreshSeq != seq || s.platform != platform || pm.Revision() != rev {
			s.mu.Unlock()
			return
		}
		for i := range s.sheets {
			if s.sheets[i].ID == sheet.ID && s.sheets[i].CoverImg == "" {
				s.sheets[i].CoverImg = result.Data[0].Artwork
				break
			}
		}
		s.mu.Unlock()
		if invalidate != nil {
			invalidate()
		}
	}
}

// Chip returns the header chip data, or nil when no account is logged in.
func (s *AccountViewState) Chip() *AccountChipData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.loggedIn || s.platform == "" {
		return nil
	}
	nick := s.profile.Nickname
	if nick == "" {
		nick = s.platform
	}
	return &AccountChipData{
		Platform: s.platform,
		Nickname: nick,
		Avatar:   s.profile.Avatar,
		Logo:     s.logoURL,
		VipLabel: s.profile.VipLabel,
	}
}

// LoggedIn tells whether an account backs the library right now.
func (s *AccountViewState) LoggedIn() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loggedIn
}

// SheetsSnapshot copies the sheet list for rendering.
func (s *AccountViewState) SheetsSnapshot() ([]plugin.UserSheet, bool, string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]plugin.UserSheet, len(s.sheets))
	copy(out, s.sheets)
	return out, s.sheetsDone, s.sheetsErr
}

// SongsSnapshot copies the open sheet's loaded songs.
func (s *AccountViewState) SongsSnapshot() (string, *accountSongs) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cache := s.songCache[s.selected]
	if cache == nil {
		return s.selected, nil
	}
	copyItems := make([]plugin.MusicItem, len(cache.items))
	copy(copyItems, cache.items)
	return s.selected, &accountSongs{items: copyItems, page: cache.page, isEnd: cache.isEnd, loading: cache.loading, err: cache.err}
}

// OpenSheet shows a sheet's songs, loading its first page.
func (s *AccountViewState) OpenSheet(pm *plugin.Manager, id string, invalidate func()) {
	s.mu.Lock()
	if s.selected == id && s.songCache[id] != nil {
		s.mu.Unlock()
		return
	}
	if s.songCtx != nil {
		s.songCtx()
	}
	s.songSeq++
	s.selected = id
	s.songCache[id] = &accountSongs{loading: true}
	s.mu.Unlock()
	if invalidate != nil {
		invalidate()
	}
	s.reloadOpenSheet(pm, id, invalidate)
}

// BackToSheets returns from a sheet's songs to the sheet home.
func (s *AccountViewState) HasOpenSheet() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.selected != ""
}

func (s *AccountViewState) BackToSheets(invalidate func()) {
	s.mu.Lock()
	if s.songCtx != nil {
		s.songCtx()
	}
	s.songSeq++
	s.selected = ""
	s.mu.Unlock()
	if invalidate != nil {
		invalidate()
	}
}

// LoadMoreSongs fetches the next page of the open sheet.
func (s *AccountViewState) LoadMoreSongs(pm *plugin.Manager, invalidate func()) {
	s.mu.Lock()
	platform, id := s.platform, s.selected
	cache := s.songCache[id]
	if platform == "" || id == "" || cache == nil || cache.loading || cache.isEnd {
		s.mu.Unlock()
		return
	}
	cache.loading = true
	cache.err = ""
	page := cache.page + 1
	if s.songCtx != nil {
		s.songCtx()
	}
	s.songSeq++
	seq := s.songSeq
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	s.songCtx = cancel
	s.mu.Unlock()
	if invalidate != nil {
		invalidate()
	}
	go s.loadSheetPage(ctx, seq, pm, platform, id, page, invalidate)
}

func (s *AccountViewState) reloadOpenSheet(pm *plugin.Manager, id string, invalidate func()) {
	s.mu.Lock()
	platform := s.platform
	if platform == "" {
		s.mu.Unlock()
		return
	}
	if s.songCtx != nil {
		s.songCtx()
	}
	s.songSeq++
	seq := s.songSeq
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	s.songCtx = cancel
	if cache := s.songCache[id]; cache != nil {
		cache.loading = true
		cache.err = ""
	}
	s.mu.Unlock()
	go s.loadSheetPage(ctx, seq, pm, platform, id, 1, invalidate)
}

func (s *AccountViewState) loadSheetPage(ctx context.Context, seq uint64, pm *plugin.Manager, platform, id string, page int, invalidate func()) {
	var result *plugin.SheetSongs
	var err error
	if pm == nil {
		err = fmt.Errorf("音源插件未加载")
	} else {
		result, err = pm.GetSheetSongs(ctx, platform, id, page)
	}

	s.mu.Lock()
	if seq != s.songSeq {
		s.mu.Unlock()
		return
	}
	cache := s.songCache[id]
	if cache == nil {
		cache = &accountSongs{}
		s.songCache[id] = cache
	}
	cache.loading = false
	if err != nil {
		cache.err = "歌曲加载失败: " + err.Error()
	} else {
		cache.err = ""
		cache.page = page
		if page == 1 {
			cache.items = result.Data
			if len(result.Data) > 0 && result.Data[0].Artwork != "" {
				for i := range s.sheets {
					if s.sheets[i].ID == id && s.sheets[i].CoverImg == "" {
						s.sheets[i].CoverImg = result.Data[0].Artwork
						break
					}
				}
			}
		} else {
			seen := map[plugin.SongKey]bool{}
			for _, it := range cache.items {
				seen[it.Key()] = true
			}
			for _, it := range result.Data {
				if !seen[it.Key()] {
					cache.items = append(cache.items, it)
				}
			}
		}
		cache.isEnd = result.IsEnd || len(result.Data) == 0
	}
	s.mu.Unlock()
	if invalidate != nil {
		invalidate()
	}
}

// RenderAccountLibrary draws the account mode of「我的音乐」: the logged-in
// plugin's sheets on the home page, one sheet's songs once a sheet is open.
func RenderAccountLibrary(
	th *theme.Theme,
	state *AccountViewState,
	eng *player.Engine,
	pm *plugin.Manager,
	cm *store.ConfigManager,
	st *store.Store,
	dl *download.Manager,
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	invalidate func(),
) {
	if state.sheetsScroll == nil {
		state.sheetsScroll = ui.NewScrollState()
	}
	state.MaybeRefresh(pm, cm, invalidate)
	ui.Effect(func() {
		if sigs.DataVer != nil {
			_ = sigs.DataVer.Get()
		}
		state.MaybeRefresh(pm, cm, invalidate)
	})

	type acctMode struct {
		loggedIn bool
		selected string
	}
	ui.DynamicOn(func() acctMode {
		if sigs.DataVer != nil {
			_ = sigs.DataVer.Get()
		}
		chip := state.Chip()
		if chip == nil {
			return acctMode{}
		}
		sel, _ := state.SongsSnapshot()
		return acctMode{loggedIn: true, selected: sel}
	}, func(m acctMode) {
		if !m.loggedIn {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
				ui.Icon(icons.Headphone).Style(style.Width(32), style.Height(32), style.TextColor(th.TextMuted))
				ui.Text("账号未登录").Style(style.FontSize(14), style.TextColor(th.TextMain))
				ui.Text("在插件管理中扫码登录后，这里显示云端歌单").Style(style.FontSize(12), style.TextColor(th.TextSub))
			})
			return
		}
		if m.selected != "" {
			renderAccountSheet(th, state, m.selected, eng, pm, st, dl, sigs, getImage, invalidate)
			return
		}
		renderAccountSheetsHome(th, state, pm, sigs, getImage, invalidate)
	})
}

func renderAccountSheetsHome(
	th *theme.Theme,
	state *AccountViewState,
	pm *plugin.Manager,
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	invalidate func(),
) {
	ui.ScrollView().Scrollbars(false).Key("acct_sheets").TrackScroll(state.sheetsScroll).
		Style(style.Width(style.Fill), style.Height(style.Fill), components.PagePaddingAttr(), style.Gap(18)).
		Children(func() {
			ui.Dynamic(func() {
				if sigs.DataVer != nil {
					_ = sigs.DataVer.Get()
				}
				chip := state.Chip()
				if chip == nil {
					return
				}
				sheets, done, errMsg := state.SheetsSnapshot()

				ui.Row().Style(style.Width(style.Fill), style.Gap(16), style.Align(style.Center)).Children(func() {
					avatar := ui.Box().Style(
						style.Width(64), style.Height(64), style.NoShrink(true),
						style.Background(th.CardBg), style.BorderWidth(1), style.BorderColor(th.Border),
						style.Align(style.Center), style.Justify(style.Center),
						style.Dynamic(func() style.Attr {
							if getImage != nil && getImage(chip.Avatar) == nil && getImage(chip.Logo) != nil {
								return style.Radius(16)
							}
							return style.Radius(32)
						}),
					)
					avatar.Children(func() {
						ui.Dynamic(func() {
							if getImage != nil {
								if bm := getImage(chip.Avatar); bm != nil {
									ui.Image(bm).Fit(ui.Cover).Style(style.Width(64), style.Height(64), style.Radius(32))
									return
								}
								if bm := getImage(chip.Logo); bm != nil {
									ui.Image(bm).Fit(ui.Contain).Style(style.Width(64), style.Height(64), style.Radius(16))
									return
								}
							}
							ui.Icon(icons.Headphone).Style(style.Width(30), style.Height(30), style.TextColor(th.TextSub))
						})
					})
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(8)).Children(func() {
						ui.Row().Style(style.Align(style.Center), style.Gap(10)).Children(func() {
							components.PageTitle(th, chip.Nickname).Style(style.Grow(1))
						})
						sub := fmt.Sprintf("云端歌单 %d 个", len(sheets))
						if chip.VipLabel != "" {
							sub += " · " + chip.VipLabel
						}
						ui.Text(sub).Style(style.FontSize(12), style.TextColor(th.TextMuted))
					})
				})

				if errMsg != "" {
					ui.Text(errMsg).Style(style.FontSize(13), style.TextColor(th.Danger))
				}
				if !done && errMsg == "" {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
						ui.Spinner().Label("正在加载歌单").Style(style.TextColor(th.TextSub))
						ui.Text("正在加载歌单").Style(style.FontSize(13), style.TextColor(th.TextSub))
					})
				}
				if done && len(sheets) == 0 {
					components.EmptyState(th, icons.Playlist, "账号里还没有歌单")
				} else if len(sheets) > 0 {
					ui.Box().Style(
						style.Width(style.Fill), style.Gap(16),
						style.Dynamic(func() style.Attr {
							cols := max(1, min(3, int((components.PageContentWidth()+16)/208)))
							return style.Columns(style.Repeat(cols, style.Fr(1)))
						}),
					).Children(func() {
						for _, sheet := range sheets {
							sheet := sheet
							card := ui.Column().Key("acct_sheet_"+sheet.ID).Label("歌单卡片："+sheet.Title).Style(
								style.MinWidth(0), style.Padding(16), style.Gap(12),
								style.Background(th.CardBg), style.Hover(style.Background(th.HoverBg)),
								style.BorderWidth(1), style.BorderColor(th.Border), style.Radius(12), style.Cursor(style.CursorPointer),
							)
							card.Children(func() {
								ui.Box().Style(style.Width(96), style.Height(96), style.Radius(12), style.Overflow(style.Clip), style.Background(th.Background), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
									components.CoverImage(getImage, sheet.CoverImg, ui.Cover, 12, icons.Playlist, 34, th.TextSub)
								})
								ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
									ui.Text(sheet.Title).Style(style.FontSize(14), style.FontWeight(style.Bold), style.TextColor(th.TextMain), style.SingleLine(true), style.Ellipsis("…"))
									ui.Textf("%d 首", sheet.Count).Style(style.FontSize(12), style.TextColor(th.TextMuted))
								})
							})
							card.OnClick(func() {
								state.OpenSheet(pm, sheet.ID, invalidate)
							})
						}
					})
				}
			})
		})
}

func renderAccountSheet(
	th *theme.Theme,
	state *AccountViewState,
	selected string,
	eng *player.Engine,
	pm *plugin.Manager,
	st *store.Store,
	dl *download.Manager,
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	invalidate func(),
) {
	songsSnapMemo := ui.NewMemoFunc(func() *accountSongs {
		if sigs.DataVer != nil {
			_ = sigs.DataVer.Get()
		}
		_, songs := state.SongsSnapshot()
		return songs
	}, nil)

	itemsMemo := ui.NewMemoFunc(func() []plugin.MusicItem {
		s := songsSnapMemo.Get()
		if s == nil {
			return nil
		}
		return s.items
	}, nil)

	title := ""
	if sheets, _, _ := state.SheetsSnapshot(); len(sheets) > 0 {
		for _, sheet := range sheets {
			if sheet.ID == selected {
				title = sheet.Title
				break
			}
		}
	}
	if title == "" {
		title = "歌单 " + selected
	}

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), components.PagePaddingAttr(), style.Gap(16)).Children(func() {
		ui.Row().Style(style.Width(style.Fill)).Children(func() {
			components.BackButton(th, "返回歌单列表").Key("acct_sheet_back").OnClick(func() {
				state.BackToSheets(invalidate)
			})
		})

		// Hero card
		ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Radius(16), style.Background(th.CardBg), style.Padding(20, 24), style.Gap(18), style.Align(style.Center)).Children(func() {
			ui.Box().Style(style.Width(88), style.Height(88), style.NoShrink(true), style.Radius(12), style.Overflow(style.Clip), style.Background(th.Background), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Dynamic(func() {
					items := itemsMemo.Get()
					art := ""
					if len(items) > 0 {
						art = items[0].Artwork
					}
					components.CoverImage(getImage, art, ui.Cover, 12, icons.Album, 38, th.TextSub)
				})
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Text("云端歌单").Style(style.FontSize(12), style.TextColor(th.TextMuted))
				ui.Text(title).Style(style.FontSize(24), style.FontWeight(style.Bold), style.TextColor(th.TextMain), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"))
				ui.Show(func() bool { return songsSnapMemo.Get() != nil }, func() {
					ui.Text(func() string {
						return fmt.Sprintf("已加载 %d 首", len(itemsMemo.Get()))
					}).Style(style.FontSize(12), style.TextColor(th.TextMuted))
				})
			})
			ui.DynamicOn(func() bool {
				s := songsSnapMemo.Get()
				return s != nil && !s.isEnd
			}, func(partial bool) {
				playLabel := "播放全部"
				if partial {
					playLabel = "播放已加载"
				}
				components.HeroButton(th, playLabel, true).Key("acct_play_all").
					Disabled(func() bool { return eng == nil || len(itemsMemo.Get()) == 0 }).
					OnClick(func() {
						items := itemsMemo.Peek()
						if eng != nil && len(items) > 0 {
							eng.SetQueue(items, 0)
						}
					})
			})
		})

		ui.Show(func() bool { return songsSnapMemo.Get() == nil }, func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(160), style.Align(style.Center), style.Justify(style.Center), style.Gap(10)).Children(func() {
				ui.Spinner().Label("正在加载歌曲").Style(style.TextColor(th.TextSub))
				ui.Text("正在加载歌曲").Style(style.FontSize(13), style.TextColor(th.TextSub))
			})
		})

		ui.Show(func() bool {
			s := songsSnapMemo.Get()
			return s != nil && s.err != ""
		}, func() {
			ui.Text(func() string {
				if s := songsSnapMemo.Get(); s != nil {
					return s.err
				}
				return ""
			}).Style(style.FontSize(13), style.TextColor(th.Danger))
		})

		ui.Show(func() bool {
			s := songsSnapMemo.Get()
			return s != nil && len(s.items) == 0 && !s.loading && s.err == ""
		}, func() {
			components.EmptyState(th, icons.Playlist, "歌单里没有歌曲")
		})

		ui.Show(func() bool { return len(itemsMemo.Get()) > 0 }, func() {
			ui.List(itemsMemo, func(it plugin.MusicItem) plugin.SongKey { return it.Key() }, func(song plugin.MusicItem, r ui.ListRow) {
				var play func()
				if eng != nil {
					play = func() {
						items := itemsMemo.Peek()
						idx := r.Index()
						if idx >= 0 && idx < len(items) {
							eng.SetQueue(items, idx)
						}
					}
				}
				renderMusicRow(th, song, songRowOptions{IndexFn: r.Index, Play: play}, eng, st, dl, sigs, getImage, invalidate, nil, nil)
			}).Scrollbars(false).Key("acct_songs_"+selected).Style(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))

			ui.Dynamic(func() {
				s := songsSnapMemo.Get()
				if s == nil {
					return
				}
				if !s.isEnd && !s.loading {
					ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						components.HeroButton(th, "加载更多", false).Key("acct_more").OnClick(func() {
							state.LoadMoreSongs(pm, invalidate)
						})
					})
				}
				if s.loading {
					ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Spinner().Label("加载中").Style(style.TextColor(th.TextSub))
					})
				}
			})
		})
	})
}

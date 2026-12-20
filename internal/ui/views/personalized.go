package views

import (
	"fmt"
	"strings"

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

// PersonalizedPageState keeps input and overlay state on the UI thread. Data
// arriving from plugins belongs to the locked PersonalizedViewState.
type PersonalizedPageState struct {
	Data            *PersonalizedViewState
	all             *ui.Signal[bool]
	settingsOpen    *ui.Signal[bool]
	manageExcluded  *ui.Signal[bool]
	draftMix        *ui.Signal[string]
	draft           PersonalizedSettings
	keywords        *ui.Signal[string]
	seed            *ui.Signal[string]
	settingsError   *ui.Signal[string]
	actionNotice    *ui.Signal[string]
	dismissedNotice *ui.Signal[string]
	homeScroll      *ui.ScrollState
	allScroll       *ui.ScrollState
	artistScroll    *ui.ScrollState
	artistScrollFor string
}

func NewPersonalizedPageState(cm *store.ConfigManager) *PersonalizedPageState {
	return &PersonalizedPageState{
		Data:            NewPersonalizedViewState(cm),
		all:             ui.NewSignal(false),
		settingsOpen:    ui.NewSignal(false),
		manageExcluded:  ui.NewSignal(false),
		draftMix:        ui.NewSignal("balanced"),
		keywords:        ui.NewSignal(""),
		seed:            ui.NewSignal(""),
		settingsError:   ui.NewSignal(""),
		actionNotice:    ui.NewSignal(""),
		dismissedNotice: ui.NewSignal(""),
		homeScroll:      ui.NewScrollState(),
		allScroll:       ui.NewScrollState(),
		artistScroll:    ui.NewScrollState(),
	}
}

func (page *PersonalizedPageState) ensure() {
	if page.all == nil {
		page.all = ui.NewSignal(false)
	}
	if page.settingsOpen == nil {
		page.settingsOpen = ui.NewSignal(false)
	}
	if page.manageExcluded == nil {
		page.manageExcluded = ui.NewSignal(false)
	}
	if page.draftMix == nil {
		page.draftMix = ui.NewSignal("balanced")
	}
	if page.keywords == nil {
		page.keywords = ui.NewSignal("")
	}
	if page.seed == nil {
		page.seed = ui.NewSignal("")
	}
	if page.settingsError == nil {
		page.settingsError = ui.NewSignal("")
	}
	if page.actionNotice == nil {
		page.actionNotice = ui.NewSignal("")
	}
	if page.dismissedNotice == nil {
		page.dismissedNotice = ui.NewSignal("")
	}
	if page.homeScroll == nil {
		page.homeScroll = ui.NewScrollState()
	}
	if page.allScroll == nil {
		page.allScroll = ui.NewScrollState()
	}
	if page.artistScroll == nil {
		page.artistScroll = ui.NewScrollState()
	}
}

func (page *PersonalizedPageState) CanGoBack() bool {
	page.Data.mu.RLock()
	hasArtist := page.Data.artist != nil
	page.Data.mu.RUnlock()
	return (page.all != nil && page.all.Peek()) || hasArtist
}

func (page *PersonalizedPageState) CanGoBackReactive() bool {
	page.Data.mu.RLock()
	hasArtist := page.Data.artist != nil
	page.Data.mu.RUnlock()
	return (page.all != nil && page.all.Get()) || hasArtist
}

func (page *PersonalizedPageState) Back(redraw func()) {
	if page.all != nil {
		page.all.Set(false)
	}
	page.Data.Back(redraw)
}

func RenderPersonalized(
	th *theme.Theme,
	page *PersonalizedPageState,
	eng *player.Engine,
	pm *plugin.Manager,
	st *store.Store,
	dl *download.Manager,
	sigs components.PlaybackSignals,
	getImage, getBackdrop func(string) *ui.Bitmap,
	redraw func(),
	navigate func(string),
) {
	page.ensure()
	page.Data.Ensure(pm, st, redraw)

	snapMemo := ui.NewMemoFunc(func() PersonalizedSnapshot {
		if sigs.DataVer != nil {
			_ = sigs.DataVer.Get()
		}
		return page.Data.Snapshot()
	}, nil)

	viewKeyMemo := ui.NewMemo(func() string {
		snap := snapMemo.Get()
		if snap.Artist != nil {
			return "artist_" + snap.Artist.Name
		}
		if page.all.Get() {
			return "all"
		}
		return "home"
	})

	ui.DynamicOn(viewKeyMemo.Get, func(viewKey string) {
		scroll := page.homeScroll
		if strings.HasPrefix(viewKey, "artist_") {
			name := strings.TrimPrefix(viewKey, "artist_")
			if page.artistScrollFor != name {
				page.artistScrollFor = name
				page.artistScroll = ui.NewScrollState()
			}
			scroll = page.artistScroll
		} else if viewKey == "all" {
			scroll = page.allScroll
		}

		ui.ScrollView().Scrollbars(false).Key("personalized_scroll_"+viewKey).TrackScroll(scroll).Style(style.Grow(1), style.MinHeight(0), style.Width(style.Fill)).Children(func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Dynamic(func() style.Attr {
					pad := components.PagePadding()
					gap := float32(18)
					if components.PageWidth() < 836 {
						gap = 14
					}
					return style.Of(style.Gap(gap), style.Padding(components.ChromeTop(), pad, components.ChromeBottom(), pad))
				}),
			).Children(func() {
				if viewKey != "home" {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						ui.Spacer()
						page.renderSettingsButton(th, snapMemo)
					})
					page.renderFullList(th, snapMemo, eng, pm, st, dl, sigs, getImage, redraw)
					return
				}

				heroText, heroMuted := th.TextMain, th.TextSub
				needsSeedMemo := ui.NewMemo(func() bool {
					snap := snapMemo.Get()
					return snap.NeedsSeed && len(snap.Settings.Keywords) == 0 && !snap.Loading && !snap.Restoring && !snap.NoSources
				})

				getHeroBackdrop := func() *ui.Bitmap {
					snap := snapMemo.Get()
					if len(snap.Batch) > 0 && snap.Batch[0].Item.Artwork != "" && getBackdrop != nil {
						return getBackdrop(snap.Batch[0].Item.Artwork)
					}
					return nil
				}

				renderRecommendationHero(th, getHeroBackdrop, func(artSize, titleSize float32) {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(10)).Children(func() {
						ui.Text("PERSONAL ROAM").Style(style.FontSize(12), style.FontWeight(style.Medium), style.LetterSpacing(2.2), style.TextColor(th.KickerColor()), style.SingleLine(true))
						ui.Text(func() string {
							if needsSeedMemo.Get() {
								return "先选一位喜欢的歌手"
							}
							return "私人漫游"
						}).Style(
							style.FontSize(titleSize), style.FontWeight(style.Bold),
							style.LetterSpacing(-1.2), style.LineHeight(1.05), style.TextColor(heroText), style.SingleLine(true), style.Ellipsis("…"),
						)

						ui.Text(func() string {
							if needsSeedMemo.Get() {
								return "从一位歌手开始，发现更多作品"
							}
							return personalSubtitle(snapMemo.Get())
						}).Style(style.FontSize(13), style.TextColor(heroMuted), style.SingleLine(true), style.Ellipsis("…"))

						ui.Row().Style(style.Width(style.Fill), style.Margin(6, 0, 0, 0), style.Gap(10), style.Align(style.Center)).Children(func() {
							ui.Show(needsSeedMemo, func() {
								doGen := func() {
									if strings.TrimSpace(page.seed.Peek()) != "" {
										page.Data.Generate(page.seed.Peek(), pm, st, redraw)
									}
								}
								ui.TextInputBase(page.seed).
									Placeholder("输入歌手名").
									OnSubmit(doGen).
									Key("personal_seed").
									Label("喜欢的歌手").
									Style(style.Grow(1), style.MaxWidth(280), style.MinWidth(80), style.Height(40), style.Padding(6, 12), style.Radius(10), style.Background(th.CardBg), style.BorderWidth(1), style.BorderColor(th.Border), style.TextColor(heroText), style.FontSize(13))
								components.HeroButton(th, "生成推荐", true).Key("personal_generate").
									Disabled(func() bool { return strings.TrimSpace(page.seed.Get()) == "" }).
									OnClick(doGen)
							}, func() {
								components.HeroButton(th, "播放推荐", true).Key("personal_play").
									Disabled(func() bool { return eng == nil || len(snapMemo.Get().Songs) == 0 }).
									OnClick(func() {
										songs := snapMemo.Peek().Songs
										if eng != nil && len(songs) > 0 {
											eng.SetQueue(songs, 0)
										}
									})

								ui.DynamicOn(func() bool {
									s := snapMemo.Get()
									return s.Loading || s.Restoring
								}, func(busy bool) {
									label := "换一批"
									if busy {
										label = "正在更新"
									}
									components.HeroButton(th, label, false).Key("personal_refresh").
										Disabled(func() bool {
											s := snapMemo.Get()
											return s.Loading || s.Restoring || s.NoSources
										}).
										OnClick(func() {
											page.actionNotice.Set("")
											page.dismissedNotice.Set("")
											page.Data.Refresh(pm, st, redraw)
										})
								})
							})
						})
					})

					ui.Show(func() bool {
						return !needsSeedMemo.Get() || components.PageWidth() >= 836
					}, func() {
						renderPersonalSleeves(th, snapMemo, artSize*1.6+8, artSize, getImage)
					})
				})

				ui.Show(func() bool {
					return len(snapMemo.Get().Candidates) > 0 && !needsSeedMemo.Get()
				}, func() {
					components.SectionHeader(th, "为你挑选", func() {
						personalTextButton(th, "查看全部").Key("personal_view_all").OnClick(func() {
							page.all.Set(true)
						})
						page.renderSettingsButton(th, snapMemo)
					})
				}, func() {
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						ui.Spacer()
						page.renderSettingsButton(th, snapMemo)
					})
				})

				page.renderStatus(th, snapMemo, pm, st, redraw)

				ui.Dynamic(func() {
					snap := snapMemo.Get()
					needsSeed := needsSeedMemo.Get()
					if snap.NoSources {
						ui.Column().Style(style.Width(style.Fill), style.Gap(14), style.Padding(12, 0)).Children(func() {
							ui.Text("启用一个音源，开始发现歌曲").Style(style.FontSize(18), style.FontWeight(style.Bold), style.TextColor(th.TextMain))
							components.Button("管理插件").Key("personal_plugins").OnClick(func() {
								if navigate != nil {
									navigate("plugins")
								}
							})
						})
						if len(snap.Candidates) == 0 {
							return
						}
					}
					if needsSeed {
						ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
							components.SectionHeader(th, "也可以从热门歌曲开始")
							components.Button("浏览热门歌曲").Key("personal_discover").OnClick(func() {
								if navigate != nil {
									navigate("recommend")
								}
							})
						})
						return
					}
					if len(snap.Candidates) == 0 {
						if snap.Loading || snap.Restoring {
							renderSongSkeleton(th)
						} else if snap.Error == "" {
							components.EmptyState(th, icons.Note, "暂时没有更多推荐，试试其他歌手或探索关键词")
						}
						return
					}

					ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
						count := min(6, len(snap.Candidates))
						ui.Show(func() bool { return components.PageContentWidth() < 800 }, func() {
							ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
								for i := 0; i < count; i++ {
									page.renderSong(th, snap.Candidates[i], snap.Songs, i, eng, st, dl, sigs, getImage, redraw)
								}
							})
						}, func() {
							ui.Row().Style(style.Width(style.Fill), style.Gap(24)).Children(func() {
								for col := 0; col < 2; col++ {
									col := col
									ui.Column().Style(style.Basis(0), style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
										for i := col * 3; i < min(col*3+3, count); i++ {
											page.renderSong(th, snap.Candidates[i], snap.Songs, i, eng, st, dl, sigs, getImage, redraw)
										}
									})
								}
							})
						})
					})

					if len(snap.Artists) > 0 {
						ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
							components.SectionHeader(th, "从喜欢的歌手听起")
							ui.Box().Style(
								style.Width(style.Fill), style.Gap(12),
								style.Dynamic(func() style.Attr {
									cols := max(1, min(3, int((components.PageContentWidth()+12)/204)))
									return style.Columns(style.Repeat(cols, style.Fr(1)))
								}),
							).Children(func() {
								for i, artist := range snap.Artists {
									if i >= 3 {
										break
									}
									artist := artist
									b := ui.ButtonBase().Key("personal_artist_"+artist.Name).Label("歌手："+artist.Name).
										Style(
											style.Basis(0), style.Grow(1), style.MinWidth(0), style.Height(68), style.Radius(10),
											style.Background(th.CardBg), style.Hover(style.Background(th.HoverBg)),
											style.Padding(10, 12), style.Cursor(style.CursorPointer),
										)
									b.Children(func() {
										ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
											ui.Box().Style(style.Width(34), style.Height(34), style.NoShrink(true), style.Radius(17), style.Background(th.ActiveBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
												name := []rune(artist.Name)
												if len(name) > 0 {
													ui.Text(string(name[0])).Style(style.FontSize(15), style.TextColor(th.TextSub))
												}
											})
											ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
												ui.Text(artist.Name).Style(style.FontSize(14), style.FontWeight(style.Bold), style.TextColor(th.TextMain), style.SingleLine(true), style.Ellipsis("…"))
												ui.Show(func() bool { return components.PageWidth() >= 836 }, func() {
													ui.Text("听听其他作品").Style(style.FontSize(11), style.TextColor(th.TextSub))
												})
											})
											ui.Icon(icons.ChevronRight).Style(style.Width(12), style.Height(12), style.NoShrink(true), style.TextColor(th.TextSub))
										})
									})
									b.OnClick(func() {
										page.Data.OpenArtist(artist.Name, pm, st, redraw)
									})
								}
							})
						})
					}
				})
			})
		})
	})

	page.renderSettings(th, snapMemo, redraw)
}

func personalSubtitle(s PersonalizedSnapshot) string {
	if s.Restoring {
		return "正在恢复推荐"
	}
	if s.NoSources {
		return "启用音源后生成推荐"
	}
	if len(s.Batch) == 0 {
		if s.Loading {
			return "正在为你挑选歌曲"
		}
		return "从喜欢的歌手，找到下一首"
	}
	prefix := "根据你收藏的歌曲"
	hasFavorite, hasHistory, hasSeed := false, false, false
	for _, entry := range s.Batch {
		hasFavorite = hasFavorite || entry.Kind == "favorite"
		hasHistory = hasHistory || entry.Kind == "history"
		hasSeed = hasSeed || entry.Kind == "seed"
	}
	if !hasFavorite {
		if hasSeed {
			prefix = "从你选择的歌手出发"
		} else if hasHistory {
			prefix = "从你最近选择的歌曲出发"
		} else {
			prefix = "根据你选择的探索关键词"
		}
	}
	return fmt.Sprintf("%s，挑选 %d 首", prefix, len(s.Batch))
}

func personalTextButton(th *theme.Theme, label string) ui.Element {
	b := ui.ButtonBase().Group().Label(label).Style(
		style.Height(36), style.MaxWidth(180), style.Padding(0, 8), style.Radius(10),
		style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
		style.Hover(style.Background(th.HoverBg)),
		style.FocusVisible(style.Background(th.HoverBg)),
	)
	b.Children(func() {
		ui.Text(label).Style(
			style.FontSize(12), style.TextColor(th.TextSub),
			style.GroupHover(style.TextColor(th.TextMain)),
			style.GroupFocusWithin(style.TextColor(th.TextMain)),
			style.SingleLine(true), style.Ellipsis("…"),
		)
	})
	return b
}

func (page *PersonalizedPageState) renderSettingsButton(th *theme.Theme, snapMemo *ui.Memo[PersonalizedSnapshot]) {
	personalTextButton(th, "推荐设置").Key("personal_settings_btn").OnClick(func() {
		snap := snapMemo.Peek()
		page.draft = snap.Settings
		page.draft.Keywords = append([]string(nil), snap.Settings.Keywords...)
		page.draftMix.Set(snap.Settings.Mix)
		page.keywords.Set(strings.Join(snap.Settings.Keywords, "、"))
		page.settingsError.Set("")
		page.manageExcluded.Set(false)
		page.settingsOpen.Set(true)
	})
}

func renderPersonalSleeves(th *theme.Theme, snapMemo *ui.Memo[PersonalizedSnapshot], width, size float32, getImage func(string) *ui.Bitmap) {
	ui.Box().Label("推荐封套").Style(style.Width(width), style.Height(size+16), style.NoShrink(true)).Children(func() {
		for i := 2; i >= 0; i-- {
			idx := i
			x := float32(i) * (width - size - 8) / 2
			ui.Box().Key(fmt.Sprintf("personal_sleeve_%d", i)).
				Style(style.Position(style.Absolute), style.Left(x), style.Top(float32(i)*6), style.Width(size), style.Height(size), style.Radius(8), style.Overflow(style.Clip), style.BorderWidth(2), style.BorderColor(th.CardBg), style.Background(th.ActiveBg), style.Align(style.Center), style.Justify(style.Center)).
				Children(func() {
					ui.Dynamic(func() {
						items := snapMemo.Get().Batch
						art := ""
						if idx < len(items) {
							art = items[idx].Item.Artwork
						}
						components.CoverImage(getImage, art, ui.Cover, 0, icons.Album, size*0.24, th.TextSub)
					})
				})
		}
	})
}

func (page *PersonalizedPageState) renderStatus(th *theme.Theme, snapMemo *ui.Memo[PersonalizedSnapshot], pm *plugin.Manager, st *store.Store, redraw func()) {
	ui.Dynamic(func() {
		s := snapMemo.Get()
		actionNotice := page.actionNotice.Get()
		dismissedNotice := page.dismissedNotice.Get()

		messages := []string{s.Error, s.Notice, s.PersistenceError, actionNotice}
		seen := make(map[string]bool)
		for _, message := range messages {
			if message == "" || seen[message] || message == s.Notice && (s.CanUndo || actionNotice != "" || message == dismissedNotice) || s.NoSources && message == s.Error {
				continue
			}
			seen[message] = true
			msg := message
			ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
				color := th.TextSub
				if msg == s.Error || msg == s.PersistenceError {
					color = th.Danger
				}
				ui.Text(msg).Style(style.Grow(1), style.MinWidth(0), style.FontSize(12), style.TextColor(color))
				if msg == s.Error && !s.Loading {
					personalTextButton(th, "重试").Key("personal_retry").OnClick(func() {
						page.Data.Retry(pm, st, redraw)
					})
				}
				if msg == actionNotice {
					personalTextButton(th, "关闭提示").Key("personal_dismiss_notice").OnClick(func() {
						page.dismissedNotice.Set(s.Notice)
						page.actionNotice.Set("")
					})
				}
			})
		}
		if s.CanUndo {
			ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
				ui.Text("已暂不推荐这首歌曲").Style(style.FontSize(12), style.TextColor(th.TextSub))
				personalTextButton(th, "撤销").Key("personal_undo_exclude").OnClick(func() {
					page.Data.UndoExclude(redraw)
				})
			})
		}
		failed := false
		for _, src := range s.Sources {
			failed = failed || src.Failed
		}
		if failed {
			personalTextButton(th, "重试更新").Key("personal_retry_update").OnClick(func() {
				page.Data.Retry(pm, st, redraw)
			})
		}
	})
}

func (page *PersonalizedPageState) renderSong(
	th *theme.Theme,
	candidate PersonalizedCandidate,
	songs []plugin.MusicItem,
	index int,
	eng *player.Engine,
	st *store.Store,
	dl *download.Manager,
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	redraw func(),
) {
	item := candidate.Item
	var play func()
	if eng != nil {
		play = func() { eng.SetQueue(songs, index) }
	}
	preview := !page.CanGoBack()
	width := components.PageWidthPeek()
	if width >= 836 {
		width -= 64
	} else {
		width -= 48
	}
	if preview && width >= 800 {
		width = (width - 24) / 2
	}
	options := songRowOptions{
		Index:   index,
		Preview: preview,
		Reason:  candidate.Reason,
		Width:   width,
		Play:    play,
	}
	renderMusicRow(th, item, options, eng, st, dl, sigs, getImage, redraw, func(message string) {
		page.actionNotice.Set(message)
	}, func(m *ui.Menu) {
		m.Item("暂不推荐").OnClick(func() {
			page.Data.Exclude(item, redraw)
		})
	})
}

func (page *PersonalizedPageState) renderFullList(
	th *theme.Theme,
	snapMemo *ui.Memo[PersonalizedSnapshot],
	eng *player.Engine,
	pm *plugin.Manager,
	st *store.Store,
	dl *download.Manager,
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	redraw func(),
) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
		components.BackButton(th, "返回推荐").Key("personal_back").OnClick(func() {
			page.Back(redraw)
		})
		ui.Text(func() string {
			s := snapMemo.Get()
			if s.Artist != nil {
				return s.Artist.Name + "的其他作品"
			}
			return "本批推荐"
		}).Style(style.Grow(1), style.FontSize(24), style.FontWeight(style.Bold), style.TextColor(th.TextMain), style.MinWidth(0), style.MinHeight(32), style.SingleLine(true), style.Ellipsis("…"))
		components.HeroButton(th, "播放全部", true).Key("personal_full_play").
			Disabled(func() bool { return eng == nil || len(snapMemo.Get().Songs) == 0 }).
			OnClick(func() {
				songs := snapMemo.Peek().Songs
				if eng != nil && len(songs) > 0 {
					eng.SetQueue(songs, 0)
				}
			})
	})
	page.renderStatus(th, snapMemo, pm, st, redraw)

	ui.Dynamic(func() {
		s := snapMemo.Get()
		if s.Artist != nil {
			if s.Artist.Loading {
				components.BusyRow(th, "正在查找其他作品")
			}
			if s.Artist.Error != "" {
				ui.Text(s.Artist.Error).Style(style.FontSize(13), style.TextColor(th.Danger))
				artistName := s.Artist.Name
				components.Button("重试").Key("personal_artist_retry").OnClick(func() {
					page.Data.OpenArtist(artistName, pm, st, redraw)
				})
			}
		}
		if len(s.Candidates) == 0 {
			components.EmptyState(th, icons.Note, "暂无可展示的歌曲")
			return
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
			for i, candidate := range s.Candidates {
				page.renderSong(th, candidate, s.Songs, i, eng, st, dl, sigs, getImage, redraw)
			}
		})
	})
}

func (page *PersonalizedPageState) renderSettings(th *theme.Theme, snapMemo *ui.Memo[PersonalizedSnapshot], redraw func()) {
	c := ui.Current()
	sizeReader := c.Size()

	ui.DialogBase(page.settingsOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(style.RGBA(0, 0, 0, .38)))
		panel.Label("推荐设置面板").Style(
			style.Dynamic(func() style.Attr {
				sz := sizeReader.Get()
				return style.Of(style.Width(min(float32(520), sz.Width-40)), style.MaxHeight(sz.Height-40))
			}),
			style.Background(th.CardBg), style.Radius(16), style.Padding(24),
		)
		ui.Column().Style(style.Width(style.Fill), style.Gap(14)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
				ui.Text("推荐设置").Style(style.FontSize(20), style.FontWeight(style.Bold), style.TextColor(th.TextMain))
				ui.Spacer()
				personalTextButton(th, "关闭").Key("personal_settings_close").OnClick(func() {
					page.settingsOpen.Set(false)
				})
			})

			ui.Show(page.manageExcluded, func() {
				personalTextButton(th, "返回设置").Key("personal_excluded_back").OnClick(func() {
					page.manageExcluded.Set(false)
				})
				ui.Dynamic(func() {
					excluded := snapMemo.Get().Excluded
					if len(excluded) == 0 {
						ui.Text("没有排除的歌曲").Style(style.FontSize(13), style.TextColor(th.TextSub))
					}
					ui.ScrollView().Scrollbars(false).Style(
						style.Width(style.Fill),
						style.Height(func() style.Length {
							return style.Px(min(float32(260), sizeReader.Get().Height-250))
						}),
					).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
							for i, item := range excluded {
								item := item
								ui.Row().Key(fmt.Sprintf("personal_excluded_%d", i)).Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
									ui.Text(item.Title+" / "+item.Artist).Style(style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"), style.FontSize(13), style.TextColor(th.TextMain))
									components.Button("恢复").OnClick(func() {
										page.Data.RestoreExcluded(item.Key(), redraw)
									})
								})
							}
						})
					})
					components.Button("恢复全部歌曲").Key("personal_clear_excluded").Disabled(len(excluded) == 0).OnClick(func() {
						page.Data.ClearExcluded(redraw)
					})
				})
			}, func() {
				ui.Text("发现偏好").Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(th.TextMain))
				ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
					for _, option := range []struct{ value, label string }{{"familiar", "熟悉一些"}, {"balanced", "均衡"}, {"fresh", "新鲜一些"}} {
						o := option
						b := ui.ButtonBase().Key("personal_mix_"+o.value).Label(o.label).Style(
							style.Grow(1), style.Basis(0), style.Height(36), style.Radius(9),
							style.Align(style.Center), style.Justify(style.Center),
							style.BorderWidth(1), style.BorderColor(th.Border), style.Cursor(style.CursorPointer),
							style.Hover(style.Background(th.HoverBg)),
							style.Dynamic(func() style.Attr {
								if page.draftMix.Get() == o.value {
									return style.Background(th.ActiveBg)
								}
								return style.Attr{}
							}),
						)
						b.Children(func() {
							ui.Text(o.label).Style(style.FontSize(13), style.TextColor(th.TextMain))
						})
						b.OnClick(func() {
							page.draft.Mix = o.value
							page.draftMix.Set(o.value)
						})
					}
				})

				ui.Text("探索关键词").Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(th.TextMain))
				ui.TextInput(page.keywords).Placeholder("例如：民谣、摇滚、纯音乐").Key("personal_keywords").Label("探索关键词").Style(style.Width(style.Fill), style.Height(38))
				ui.Row().Style(style.Wrap(true), style.Gap(8)).Children(func() {
					for _, keyword := range []string{"民谣", "摇滚", "纯音乐", "爵士", "电子"} {
						word := keyword
						personalTextButton(th, word).Key("personal_kw_" + word).OnClick(func() {
							words := personalKeywords(page.keywords.Peek())
							found := false
							for _, v := range words {
								found = found || v == word
							}
							if !found {
								words = append(words, word)
								page.keywords.Set(strings.Join(words, "、"))
							}
						})
					}
				})
				ui.Text("输入关键词探索歌曲；留空时从喜欢的歌手继续发现。").Style(style.FontSize(12), style.TextColor(th.TextSub))

				ui.Show(func() bool { return page.settingsError.Get() != "" }, func() {
					ui.Text(page.settingsError).Style(style.FontSize(12), style.TextColor(th.Danger))
				})

				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.ButtonBase().Group().Key("personal_manage_excluded").Label("管理排除歌曲").Style(
						style.Height(36), style.MaxWidth(180), style.Padding(0, 8), style.Radius(10),
						style.Align(style.Center), style.Justify(style.Center), style.Cursor(style.CursorPointer),
						style.Hover(style.Background(th.HoverBg)),
					).Children(func() {
						ui.Text(func() string {
							return fmt.Sprintf("管理排除歌曲（%d）", len(snapMemo.Get().Excluded))
						}).Style(style.FontSize(12), style.TextColor(th.TextSub), style.GroupHover(style.TextColor(th.TextMain)))
					}).OnClick(func() {
						page.manageExcluded.Set(true)
					})
					ui.Spacer()
					components.PrimaryButton(th, "保存").Key("personal_settings_save").OnClick(func() {
						page.draft.Mix = page.draftMix.Peek()
						page.draft.Keywords = personalKeywords(page.keywords.Peek())
						if err := page.Data.UpdateSettings(page.draft, redraw); err != nil {
							page.settingsError.Set(err.Error())
						} else {
							page.settingsOpen.Set(false)
							page.actionNotice.Set("推荐偏好已保存，下次换批时生效")
						}
					})
				})
			})
		})
	})
}

func personalKeywords(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == '、' || r == ',' || r == '，' || r == ';' || r == '；' || r == '\n' })
	var result []string
	seen := map[string]bool{}
	for _, part := range parts {
		word := strings.TrimSpace(part)
		if word != "" && !seen[word] {
			seen[word] = true
			result = append(result, word)
		}
	}
	return result
}

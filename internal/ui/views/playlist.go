package views

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/download"
	"musicgo/internal/player"
	"musicgo/internal/plugin"
	"musicgo/internal/store"
	"musicgo/internal/ui/components"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

// songMatches reports whether a song holds the text of a filter, in its
// title, its artist or its album.
func songMatches(song plugin.MusicItem, lowerFilter string) bool {
	for _, field := range []string{song.Title, song.Artist, song.Album} {
		if field != "" && strings.Contains(strings.ToLower(field), lowerFilter) {
			return true
		}
	}
	return false
}

// PlaylistViewState holds state for playlist view.
type PlaylistViewState struct {
	SelectedPlaylistID string
	FilterQuery        *ui.Signal[string]
	ActiveTab          *ui.Signal[int] // 0: 歌曲列表, 1: 评论
}

// NewPlaylistViewState creates initial playlist state.
func NewPlaylistViewState() *PlaylistViewState {
	return &PlaylistViewState{
		SelectedPlaylistID: "favorites",
		FilterQuery:        ui.NewSignal(""),
		ActiveTab:          ui.NewSignal(0),
	}
}

// RenderPlaylist renders the playlist and history view.
func RenderPlaylist(
	th *theme.Theme,
	state *PlaylistViewState,
	playlistID string,
	eng *player.Engine,
	st *store.Store,
	dlMgr *download.Manager,
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	redraw ...func(),
) {
	var invalidate func()
	if len(redraw) > 0 {
		invalidate = redraw[0]
	}
	if state.FilterQuery == nil {
		state.FilterQuery = ui.NewSignal("")
	}
	state.SelectedPlaylistID = playlistID
	builtinPlaylist := playlistID == "history" || playlistID == "favorites" || playlistID == ""

	type playlistData struct {
		title string
		all   []plugin.MusicItem
		songs []plugin.MusicItem
	}
	dataMemo := ui.NewMemoFunc(func() playlistData {
		if sigs.DataVer != nil {
			_ = sigs.DataVer.Get()
		}
		var title string
		var all []plugin.MusicItem
		switch {
		case playlistID == "history":
			title = "最近播放"
			if st != nil {
				all, _ = st.ListHistory()
			}
		case playlistID == "favorites" || playlistID == "":
			title = "我喜欢"
			if st != nil {
				all, _ = st.ListFavorites()
			}
		default:
			if st != nil {
				if pl, err := st.GetPlaylist(playlistID); err == nil && pl != nil {
					title = pl.Title
					all = pl.Songs
				}
			}
		}
		songs := all
		if filter := strings.TrimSpace(state.FilterQuery.Get()); filter != "" {
			lower := strings.ToLower(filter)
			filtered := make([]plugin.MusicItem, 0, len(all))
			for _, song := range all {
				if songMatches(song, lower) {
					filtered = append(filtered, song)
				}
			}
			songs = filtered
		}
		return playlistData{title: title, all: all, songs: songs}
	}, nil)

	songsMemo := ui.NewMemoFunc(func() []plugin.MusicItem {
		return dataMemo.Get().songs
	}, nil)

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), components.PagePaddingAttr(), s.Gap(16)).Children(func() {
		kindText := "歌单"
		if playlistID == "history" {
			kindText = "播放历史"
		}
		ui.Row().Key("playlist_hero").Style(s.Width(s.Fill), s.NoShrink(true), s.Radius(theme.RadiusLg), s.Background(th.CardBg), s.Shadow(th.CardShadow()), s.Padding(20, 24), s.Gap(18), s.Align(s.Center)).Children(func() {
			if !builtinPlaylist {
				ui.Box().Style(s.Width(96), s.Height(96), s.NoShrink(true), s.Background(th.Background), s.Radius(12), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Dynamic(func() {
						d := dataMemo.Get()
						art := ""
						if len(d.songs) > 0 {
							art = d.songs[0].Artwork
						}
						components.CoverImage(getImage, art, ui.Cover, 12, icons.Album, 40, th.TextSub)
					})
				})
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
				ui.Text(kindText).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string { return dataMemo.Get().title }).Style(s.FontSize(24), s.FontWeight(s.Bold), s.TextColor(th.TextMain), s.MinWidth(0), s.MinHeight(32), s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(func() string {
					d := dataMemo.Get()
					if strings.TrimSpace(state.FilterQuery.Get()) != "" {
						return fmt.Sprintf("筛选出 %d 首，共 %d 首", len(d.songs), len(d.all))
					}
					return fmt.Sprintf("%d 首", len(d.songs))
				}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				components.HeroButton(th, "播放全部", true).Key("playlist_play_all").
					Disabled(func() bool { return eng == nil || len(dataMemo.Get().songs) == 0 }).
					OnClick(func() {
						songs := dataMemo.Peek().songs
						if len(songs) > 0 && eng != nil {
							eng.SetQueue(songs, 0)
						}
					})
				if playlistID == "history" && st != nil {
					components.HeroButton(th, "清空历史", false).Key("playlist_clear").OnClick(func() {
						st.RunAsync(st.ClearHistory, invalidate)
					})
				}
			})
		})

		ui.Show(func() bool { return len(dataMemo.Get().all) > 0 }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.SearchField(state.FilterQuery).Placeholder("筛选歌曲").Style(s.Width(240), s.MinWidth(120), s.Shrink(1))
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Show(func() bool { return len(songsMemo.Get()) == 0 }, func() {
				ui.Dynamic(func() {
					message := "列表中暂无歌曲"
					if strings.TrimSpace(state.FilterQuery.Get()) != "" {
						message = "没有歌曲匹配筛选条件"
					}
					components.EmptyState(th, icons.Playlist, message)
				})
			}, func() {
				ui.List(songsMemo, func(item plugin.MusicItem) plugin.SongKey { return item.Key() }, func(currSong plugin.MusicItem, r ui.ListRow) {
					var play func()
					if eng != nil {
						play = func() {
							songs := songsMemo.Peek()
							idx := r.Index()
							if idx >= 0 && idx < len(songs) {
								eng.SetQueue(songs, idx)
							}
						}
					}
					renderMusicRow(th, currSong, songRowOptions{IndexFn: r.Index, Play: play}, eng, st, dlMgr, sigs, getImage, invalidate, nil, nil)
				}).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
			})
		})
	})
}

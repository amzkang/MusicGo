package components

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/ui/theme"
)

func renderSearchInput(th *theme.Theme, state *HeaderState, plate ui.Element, onSearch func(string)) {
	querySig := state.SearchQuery
	if querySig == nil {
		querySig = ui.NewSignal("")
		state.SearchQuery = querySig
	}

	cb := ui.ComboboxBase(querySig)
	submit := func(query string) {
		query = strings.TrimSpace(query)
		if query == "" {
			return
		}
		cb.SetOpen(false)
		querySig.Set(query)
		if onSearch != nil {
			onSearch(query)
		}
	}

	cb.Input.
		Placeholder("搜索歌曲、歌手、专辑").
		OnSubmit(func() { submit(querySig.Peek()) }).
		Key("header_search").
		Label("搜索歌曲、歌手、专辑").
		Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(th.TextMain))

	ui.Watch(func() bool {
		if state.DataVer != nil {
			_ = state.DataVer.Get()
		}
		q := strings.TrimSpace(querySig.Get())
		var hist []string
		if state.SearchHistory != nil {
			hist = state.SearchHistory()
		}
		return q == "" && len(hist) == 0
	}, func(empty, _ bool) {
		if empty {
			cb.SetOpen(false)
		}
	})

	cb.Popup(func(panel ui.Element) {
		panel.Label("搜索建议").Style(
			s.Width(SidebarWidth-24), s.MaxHeight(360),
			s.Padding(6), s.Radius(12),
			s.Background(th.PanelBg), s.BorderWidth(1), s.BorderColor(th.Border),
			s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.14)}),
		)
		option := func(target, label string) {
			item := cb.Item(target).Label(label).Style(
				s.Width(s.Fill), s.MinHeight(34), s.Padding(8, 10), s.Radius(7), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(th.HoverBg)),
				s.Checked(s.Background(th.ActiveBg)),
			)
			item.Children(func() {
				ui.Text(label).Style(s.FontSize(13), s.TextColor(th.TextMain), s.SingleLine(true), s.Ellipsis("…"))
			})
			item.OnClick(func() {
				submit(target)
			})
		}

		ui.Dynamic(func() {
			if state.DataVer != nil {
				_ = state.DataVer.Get()
			}
			query := strings.TrimSpace(querySig.Get())
			var history []string
			if state.SearchHistory != nil {
				history = state.SearchHistory()
			}
			if query != "" {
				option(query, "搜索“"+query+"”")
			}
			if len(history) > 0 {
				ui.Row().Style(s.Width(s.Fill), s.Padding(3, 8), s.Align(s.Center)).Children(func() {
					ui.Text("搜索历史").Style(s.Grow(1), s.FontSize(11), s.TextColor(th.TextMuted))
					clear := ui.ButtonBase().Key("clear_search_history").Label("清空搜索历史").Style(s.Padding(4, 6), s.Cursor(s.CursorPointer)).KeepFocus()
					clear.Children(func() {
						ui.Text("清空").Style(s.FontSize(11), s.TextColor(th.TextSub))
					})
					clear.OnClick(func() {
						if state.ClearSearchHistory != nil {
							state.ClearSearchHistory()
						}
						if state.OnClearHistory != nil {
							state.OnClearHistory()
						}
						if strings.TrimSpace(querySig.Peek()) == "" {
							cb.SetOpen(false)
						}
					})
				})
				ui.ScrollView().Scrollbars(false).Style(s.MaxHeight(270), s.Width(s.Fill)).Children(func() {
					for _, term := range history {
						if query == "" || strings.Contains(term, query) {
							if term != query || query == "" {
								option(term, term)
							}
						}
					}
				})
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 8})
}

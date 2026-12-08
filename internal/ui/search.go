package ui

import "strings"

func (app *App) submitSearch(query string) {
	query = strings.TrimSpace(query)
	if query == "" {
		return
	}
	app.ConfigMgr.RememberSearch(query)
	if app.HeaderState.SearchQuery != nil {
		app.HeaderState.SearchQuery.Set(query)
	}
	app.SelectedNav.Set("search")
	app.SearchState.PerformSearch(app.PluginMgr, query, 0, app.requestRedraw)
}

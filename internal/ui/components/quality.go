package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/player"
	"musicgo/internal/store"
	"musicgo/internal/ui/theme"
)

var playbackQualities = []struct{ value, label string }{
	{"low", "普通"}, {"standard", "高品"}, {"high", "无损"}, {"super", "Hi-Res"},
}

// RenderQualityControl selects the preferred quality, not a guarantee about the stream.
func RenderQualityControl(th *theme.Theme, eng *player.Engine, config *store.ConfigManager, playStateVer *ui.Signal[uint64], redraw func()) {
	qualityInfo := func() (label, tip string) {
		if playStateVer != nil {
			_ = playStateVer.Get()
		}
		requested, source := eng.Quality()
		label = "高品"
		for _, choice := range playbackQualities {
			if choice.value == requested {
				label = choice.label
			}
		}
		tip = "请求音质：" + label
		if source != "" {
			tip += "；实际音质：" + source
			if player.KnownQualityDowngrade(requested, source) {
				label += " ↓"
				tip += "（已降级）"
			}
		}
		return label, tip
	}

	button := ui.ButtonBase().Key("pb_quality").Label("选择播放音质").
		Tooltip(func() string { _, tip := qualityInfo(); return tip }).
		Style(s.Padding(5, 8), s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(th.HoverBg)))
	button.Children(func() {
		ui.Text(func() string { label, _ := qualityInfo(); return label }).Style(s.FontSize(12), s.TextColor(th.TextMain))
	})
	button.Menu(func(menu *ui.Menu) {
		requested, _ := eng.Quality()
		for _, choice := range playbackQualities {
			choice := choice
			name := choice.label
			if choice.value == requested {
				name = "✓ " + name
			}
			menu.Item(name).OnClick(func() {
				eng.SetQuality(choice.value)
				if config != nil {
					_ = config.UpdateAsync(func(cfg *store.AppConfig) { cfg.PlaybackQuality = choice.value })
				}
				if redraw != nil {
					redraw()
				}
			})
		}
	})
}

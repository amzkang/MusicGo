package views

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/ui/components"
	"musicgo/internal/ui/theme"
)

// Both recommendation pages share the same open editorial hero: no card
// box, the cover aura veils into the page and type carries the hierarchy.
func renderRecommendationHero(th *theme.Theme, getBackdrop func() *ui.Bitmap, content func(artSize, titleSize float32)) {
	c := ui.Current()
	sizeReader := c.Size()

	type heroMetrics struct {
		height, artSize, titleSize, padding, gap float32
	}
	metrics := func() heroMetrics {
		sz := sizeReader.Get()
		m := heroMetrics{height: 228, artSize: 176, titleSize: 40, padding: 0, gap: 36}
		if sz.Height < 800 {
			m.height, m.artSize = 176, 128
		}
		if max(0, sz.Width-components.SidebarWidth) < 836 {
			m.height, m.artSize, m.titleSize = 160, 112, 30
			m.padding, m.gap = 0, 20
		}
		return m
	}

	var currentBackdrop *ui.Bitmap
	row := ui.Row().Label("推荐音乐").Style(
		s.Width(s.Fill), s.NoShrink(true), s.Overflow(s.Clip), s.Background(th.PanelBg), s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			m := metrics()
			return s.Of(s.Height(m.height), s.Padding(0, m.padding), s.Gap(m.gap))
		}),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		components.DrawArtworkBackdrop(p, r, th, currentBackdrop, 0)
	})

	ui.Effect(func() {
		if getBackdrop != nil {
			currentBackdrop = getBackdrop()
		} else {
			currentBackdrop = nil
		}
		row.Repaint()
	})

	row.Children(func() {
		ui.DynamicOn(metrics, func(m heroMetrics) {
			content(m.artSize, m.titleSize)
		})
	})
}

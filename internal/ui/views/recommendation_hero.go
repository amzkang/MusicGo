package views

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/ui/components"
	"musicgo/internal/ui/theme"
)

// Both recommendation pages share the same surface and responsive geometry.
func renderRecommendationHero(th *theme.Theme, getBackdrop func() *ui.Bitmap, content func(artSize, titleSize float32)) {
	c := ui.Current()
	sizeReader := c.Size()

	type heroMetrics struct {
		height, artSize, titleSize, padding, gap float32
	}
	metrics := func() heroMetrics {
		sz := sizeReader.Get()
		m := heroMetrics{height: 208, artSize: 160, titleSize: 34, padding: 28, gap: 20}
		if sz.Height < 800 {
			m.height, m.artSize = 160, 112
		}
		if max(0, sz.Width-components.SidebarWidth) < 836 {
			m.height, m.artSize, m.titleSize = 152, 104, 28
			m.padding, m.gap = 20, 16
		}
		return m
	}

	var currentBackdrop *ui.Bitmap
	row := ui.Row().Label("推荐音乐").Style(
		s.Width(s.Fill), s.NoShrink(true), s.Overflow(s.Clip), s.Radius(theme.RadiusLg), s.Background(th.CardBg), s.BorderWidth(1), s.BorderColor(th.Border), s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			m := metrics()
			return s.Of(s.Height(m.height), s.Padding(0, m.padding), s.Gap(m.gap))
		}),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		components.DrawArtworkBackdrop(p, r, th, currentBackdrop, theme.RadiusLg)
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

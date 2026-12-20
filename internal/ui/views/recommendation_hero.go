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
		m := heroMetrics{height: 300, artSize: 220, titleSize: 54, padding: 0, gap: 44}
		if sz.Height < 800 {
			m.height, m.artSize, m.titleSize = 244, 180, 44
		}
		if max(0, sz.Width-components.SidebarWidth) < 836 {
			m.height, m.artSize, m.titleSize = 196, 128, 34
			m.padding, m.gap = 0, 20
		}
		return m
	}

	var currentBackdrop *ui.Bitmap
	// Full-bleed like an Apple Music album header: the tint runs edge to
	// edge (negative margin cancels the page padding) while the content
	// keeps the page inset.
	// Explicit width: a negative margin alone only shifts a Fill box
	// left, leaving a page-padding gap on the right. The negative top
	// margin pulls the tint up under the transparent drag strip to the
	// window's top edge; matching top padding keeps content in place.
	row := ui.Row().Label("推荐音乐").Style(
		s.NoShrink(true), s.Overflow(s.Clip), s.Background(th.PanelBg), s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			m := metrics()
			pad := components.PagePadding()
			top := components.ChromeTop()
			return s.Of(
				s.Width(components.PageWidth()),
				s.Height(m.height+top),
				s.Margin(-top, 0, 0, -pad),
				s.Padding(top, pad+m.padding, 0, pad+m.padding),
				s.Gap(m.gap),
			)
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

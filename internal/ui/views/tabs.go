package views

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/ui/anim"
	"musicgo/internal/ui/theme"
)

// choiceButton marks the current option as a full pill without looking disabled.
func choiceButton(label string, selected func() bool) ui.Element {
	return ui.Button(label).Style(
		s.Cursor(s.CursorPointer),
		s.Radius(theme.RadiusPill),
		s.Dynamic(func() s.Attr {
			if selected != nil && selected() {
				return s.Of(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
			}
			return s.Of(s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted))
		}),
	)
}

// renderTabs builds Suno-inspired pill tabs with pointer cursor and smooth state transitions.
func renderTabs(selected *ui.Signal[int], labels ...string) ui.Element {
	fns := make([]func() string, len(labels))
	for i, l := range labels {
		l := l
		fns[i] = func() string { return l }
	}
	return renderTabsFunc(selected, fns...)
}

// renderTabsFunc builds pill tabs with reactive labels.
func renderTabsFunc(selected *ui.Signal[int], labels ...func() string) ui.Element {
	c := ui.Current()
	tabs := ui.TabsBase(selected)
	tabs.List.Style(s.Wrap(true), s.MinHeight(36), s.Gap(2), s.Align(s.Center),
		s.Background(c.Theme().SurfaceHover), s.Radius(theme.RadiusPill), s.Padding(3))
	tabs.List.Children(func() {
		for i, labelFn := range labels {
			i, labelFn := i, labelFn
			isOn := ui.NewMemo(func() bool { return selected.Get() == i })

			tab := tabs.Tab().
				FocusRing(false).
				Style(
					s.Height(30),
					s.Padding(0, 18),
					s.Radius(theme.RadiusPill),
					s.Align(s.Center), s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					ui.Animate(&ui.Transition{Animation: anim.Quick, Colors: true}),
					s.Dynamic(func() s.Attr {
						nt := c.Theme()
						if isOn.Get() {
							return s.Of(
								s.Background(nt.SurfacePressed),
								s.BorderWidth(1), s.BorderColor(nt.Border),
								s.TextColor(nt.Text),
								s.FontWeight(s.Semibold),
							)
						}
						return s.Of(
							s.Background(s.Transparent),

							s.TextColor(nt.TextMuted),
							s.FontWeight(s.Medium),
							s.Hover(s.Of(s.Background(nt.SurfaceHover), s.TextColor(nt.Text))),
						)
					}),
				)

			tab.DrawOver(func(p *ui.Painter, r ui.Rect) {
				if tab.FocusVisible() {
					p.FocusRing(r, theme.RadiusPill)
				}
			})
			ui.Effect(func() {
				_ = tab.FocusVisible()
				tab.Repaint()
			})
			tab.Children(func() { ui.Text(labelFn).Style(s.FontSize(theme.TextSub), s.SingleLine(true)) })
		}
	})
	return tabs.List
}

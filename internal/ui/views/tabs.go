package views

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/ui/anim"
)

// choiceButton marks the current option without making it look disabled.
func choiceButton(label string, selected func() bool) ui.Element {
	return ui.Button(label).Style(
		s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if selected != nil && selected() {
				return s.Of(s.TextColor(s.Palette.Accent), s.BorderWidth(1), s.BorderColor(s.Palette.Accent))
			}
			return s.TextColor(s.Palette.Text)
		}),
	)
}

// renderTabs builds the theme's tabs, with the pointer cursor on each tab.
func renderTabs(selected *ui.Signal[int], labels ...string) ui.Element {
	fns := make([]func() string, len(labels))
	for i, l := range labels {
		l := l
		fns[i] = func() string { return l }
	}
	return renderTabsFunc(selected, fns...)
}

// renderTabsFunc builds tabs with reactive labels.
func renderTabsFunc(selected *ui.Signal[int], labels ...func() string) ui.Element {
	c := ui.Current()
	t := c.Theme()
	tabs := ui.TabsBase(selected)
	tabs.List.Style(s.Wrap(true), s.MinHeight(40), s.Gap(t.Space(1)))
	tabs.List.Children(func() {
		for i, labelFn := range labels {
			i, labelFn := i, labelFn
			isOn := ui.NewMemo(func() bool { return selected.Get() == i })
			col := ui.AnimateColorTo(func() s.Color {
				if isOn.Get() {
					return c.Theme().Accent
				}
				return c.Theme().Text
			}, anim.Quick)
			underline := ui.AnimateTo(func() float32 {
				if isOn.Get() {
					return 1
				}
				return 0
			}, anim.Quick)

			tab := tabs.Tab().
				FocusRing(false).
				Style(
					s.Padding(t.Space(2), t.Space(3)),
					s.Cursor(s.CursorPointer),
					s.TextColor(col.Get),
					s.Dynamic(func() s.Attr {
						if isOn.Get() {
							return s.FontWeight(600)
						}
						return s.FontWeight(s.Regular)
					}),
				)

			tab.DrawOver(func(p *ui.Painter, r ui.Rect) {
				u := underline.Peek()
				if u > 0.01 {
					in, h := t.Space(1.5), t.Space(0.5)
					p.Fill(ui.Rect{X: r.X + in, Y: r.Y + r.H - h, W: r.W - 2*in, H: h}, c.Theme().Accent.Alpha(u), h/2)
				}
				if tab.FocusVisible() {
					p.FocusRing(r, t.Radius)
				}
			})
			ui.Effect(func() {
				_ = underline.Get()
				_ = tab.FocusVisible()
				tab.Repaint()
			})
			tab.Children(func() { ui.Text(labelFn).Style(s.SingleLine(true)) })
		}
	})
	return tabs.List
}

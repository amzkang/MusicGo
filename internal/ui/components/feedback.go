package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/ui/anim"
	"musicgo/internal/ui/theme"
)

// TrackTooltips is retained as a no-op; MyGo 1.0 tooltips natively handle
// hover delay, warm handoff, keyboard focus, and dismissal on scroll/press.
func TrackTooltips() {}

// Tooltip attaches a native MyGo 1.0 tooltip and accessible description.
func Tooltip(anchor ui.Element, text string) ui.Element {
	if text == "" {
		return anchor
	}
	return anchor.Tooltip(text)
}

// HoverLights gives a small button its pointer feedback: it lights up
// under the pointer and holds a deeper shade while the pointer presses
// it, so a held click reads as held.
func HoverLights(btn ui.Element, th *theme.Theme) {
	btn.Style(
		s.Hover(s.Background(th.HoverBg)),
		s.Pressed(s.Background(th.ActiveBg)),
	)
}

// Scales grows a control under the pointer and leans it in while it is
// held: hover grows it to hoverScale, a held click settles to pressScale.
func Scales(btn ui.Element, hoverScale, pressScale float32) {
	btn.Style(
		s.Hover(s.Scale(hoverScale)),
		s.Pressed(s.Scale(pressScale)),
		ui.Animate(&ui.Transition{Animation: anim.Press, Pose: true}),
	)
}

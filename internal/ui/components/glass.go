package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/ui/theme"
)

// HeaderHeight is the height of the slim top chrome: back/forward on the
// left, window controls on the right. Search, account and settings live
// in the sidebar now, so the header is only a drag strip with buttons.
const HeaderHeight = float32(52)

// PlayerBarHeight is the height reserved for the floating player
// card plus its bottom hover margin, in DIPs.
func PlayerBarHeight() float32 {
	return PlayerCapsuleHeight + PlayerCapsuleBottom + 8
}

// ChromeTop is the space a page keeps above its content: the solid header
// plus the page's own margin. The content scrolls beneath the header, so
// this padding travels with it instead of clipping the viewport.
func ChromeTop() float32 { return HeaderHeight + 20 }

// ChromeBottom is the space a page keeps below its content: the solid
// player bar plus the page's own margin.
func ChromeBottom() float32 { return PlayerBarHeight() + 28 }

// The floating player card: a single-row bar with large (not pill)
// corners, centered in the content area beside the sidebar, hovering
// PlayerCapsuleBottom DIPs above the window's bottom edge. The
// travelling artwork's small pose and the card's cover slot share
// these numbers, so the cover always lands exactly in the slot.
const (
	PlayerCapsuleHeight float32 = 72
	PlayerCapsuleBottom float32 = 16
	PlayerCardRadius    float32 = 26
	PlayerCoverSize     float32 = 44
	playerCoverInsetX   float32 = 20
	playerCoverInsetY   float32 = 14 // (card 72 - cover 44) / 2: vertically centered
)

// PlayerCapsuleWidth is the card's width for the current page width.
func PlayerCapsuleWidth() float32 {
	return min(800, max(600, PageWidth()-48))
}

// PlayerCapsuleLeft is the card's left edge in window coordinates.
func PlayerCapsuleLeft() float32 {
	return SidebarWidth + (PageWidth()-PlayerCapsuleWidth())/2
}

// PlayerCoverOrigin is the small artwork's top-left in window
// coordinates: inside the card's left end, vertically centered
// (14 above and below the 44px cover).
func PlayerCoverOrigin(windowW, windowH float32) ui.Point {
	return ui.Point{
		X: PlayerCapsuleLeft() + playerCoverInsetX,
		Y: windowH - PlayerCapsuleBottom - PlayerCapsuleHeight + playerCoverInsetY,
	}
}

// DrawGlass paints the solid header surface with a subtle bottom hairline.
// The listening room keeps chrome quiet and opaque: no frosted blur, so the
// artwork aura below is the only atmosphere on screen.
func DrawGlass(p *ui.Painter, r ui.Rect, th *theme.Theme, tint s.Color) {
	p.Fill(r, opaque(tint), 0)
	if th.IsDark() {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, s.RGBA(255, 255, 255, 0.06), 0)
	} else {
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, s.RGBA(16, 16, 18, 0.07), 0)
	}
}

// DrawGlassTop paints the docked bottom player bar as a solid surface with a
// crisp 1px top hairline, matching the header.
func DrawGlassTop(p *ui.Painter, r ui.Rect, th *theme.Theme, tint s.Color) {
	p.Fill(r, opaque(tint), 0)
	if th.IsDark() {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, s.RGBA(255, 255, 255, 0.08), 0)
	} else {
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, s.RGBA(16, 16, 18, 0.08), 0)
	}
}

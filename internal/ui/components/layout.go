package components

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

const SidebarWidth float32 = 224

// PageWidth is the space beside the sidebar, in the current zoom's DIPs.
// Call inside a reactive binding to follow window resizes.
func PageWidth() float32 {
	w := ui.Current().Size().Get().Width
	return max(0, w-SidebarWidth)
}

// PageWidthPeek reads PageWidth without subscribing to resize signals.
func PageWidthPeek() float32 {
	w := ui.Current().Size().Peek().Width
	return max(0, w-SidebarWidth)
}

func PagePadding() float32 {
	if PageWidth() < 836 {
		return 24
	}
	return 32
}

func PageContentWidth() float32 {
	return max(0, PageWidth()-2*PagePadding())
}

// PagePaddingAttr returns a reactive padding attribute for page scroll views.
func PagePaddingAttr() s.Attr {
	return s.Dynamic(func() s.Attr {
		pad := PagePadding()
		return s.Padding(ChromeTop(), pad, ChromeBottom(), pad)
	})
}

// CoverImage renders an asynchronously loaded artwork image with a fallback icon.
func CoverImage(getImage func(string) *ui.Bitmap, url string, fit ui.Fit, radius float32, fallbackIcon *ui.SVG, iconSize float32, iconColor s.Color) {
	ui.Show(func() bool {
		return url != "" && getImage != nil && getImage(url) != nil
	}, func() {
		ui.Image(func() ui.ImageSource {
			if url == "" || getImage == nil {
				return nil
			}
			if bm := getImage(url); bm != nil {
				return bm
			}
			return nil
		}).Fit(fit).Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(radius))
	}, func() {
		ui.Icon(fallbackIcon).Style(s.Width(iconSize), s.Height(iconSize), s.TextColor(iconColor))
	})
}

func PageTitle(th *theme.Theme, title string) ui.Element {
	return ui.Text(title).Style(
		s.Font(theme.DisplaySerifFont), s.FontSize(theme.TextPage), s.FontWeight(s.Regular),
		s.LetterSpacing(-0.4), s.TextColor(th.TextMain),
		s.MinWidth(0), s.MinHeight(36), s.SingleLine(true), s.Ellipsis("…"),
	)
}

func Button(label string) ui.Element {
	return ui.Button(label).Style(s.Height(36), s.NoShrink(true), s.Radius(theme.RadiusPill), s.Padding(0, theme.Space16), s.Cursor(s.CursorPointer))
}

func PrimaryButton(th *theme.Theme, label string) ui.Element {
	buttonTheme := th.ButtonTheme(th.ToMyGoTheme())
	return ui.PrimaryButton(label).Style(
		s.Height(36), s.NoShrink(true), s.Radius(theme.RadiusPill), s.Padding(0, theme.Space20), s.Cursor(s.CursorPointer),
		s.Background(buttonTheme.Accent),
		s.TextColor(buttonTheme.AccentText),
		s.Hover(s.Background(buttonTheme.AccentHover)),
		s.Pressed(s.Background(buttonTheme.AccentPressed)),
	)
}

func IconButton(th *theme.Theme, label string, icon *ui.SVG, color s.Color) ui.Element {
	button := Tooltip(ui.ButtonBase().Label(label), label).
		Style(s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(theme.RadiusPill), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
	HoverLights(button, th)
	button.Children(func() { ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(color)) })
	return button
}

func BackButton(th *theme.Theme, label string) ui.Element {
	return IconButton(th, label, icons.ChevronLeft, th.TextMain)
}

func HeroButton(palette *theme.Theme, label string, primary bool) ui.Element {
	button := ui.ButtonBase().Label(label).
		Style(s.Height(40), s.Padding(0, theme.Space20), s.Radius(theme.RadiusPill), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
		FocusRingColor(palette.TextMain)
	color := palette.TextMain
	if primary {
		buttonTheme := palette.ButtonTheme(palette.ToMyGoTheme())
		color = buttonTheme.AccentText
		button.Style(
			s.Background(buttonTheme.Accent),
			s.Hover(s.Background(buttonTheme.AccentHover)),
			s.Pressed(s.Background(buttonTheme.AccentPressed)),
		)
	} else {
		glassBg := s.RGBA(255, 255, 255, 0.06)
		if !palette.IsDark() {
			glassBg = s.RGBA(16, 16, 18, 0.045)
		}
		button.Style(s.Background(glassBg), s.BorderWidth(1), s.BorderColor(palette.Border))
		HoverLights(button, palette)
	}
	button.Children(func() {
		ui.Row().Style(s.Gap(theme.Space8), s.Align(s.Center)).Children(func() {
			if primary && strings.HasPrefix(label, "播放") {
				ui.Icon(icons.Play).Style(s.Width(14), s.Height(14), s.TextColor(color))
			}
			ui.Text(label).Style(s.FontSize(theme.TextSub), s.FontWeight(s.Semibold), s.TextColor(color))
		})
	})
	return button
}

func EmptyState(th *theme.Theme, icon *ui.SVG, message string) {
	ui.Column().Style(s.Width(s.Fill), s.MinHeight(144), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		ui.Icon(icon).Style(s.Width(36), s.Height(36), s.TextColor(th.TextMuted))
		ui.Text(message).Style(s.FontSize(14), s.TextColor(th.TextSub), s.TextAlign(s.Center))
	})
}

// SectionHeader titles a group of content, with optional trailing actions
// drawn after the title. The shared size keeps section rhythm identical
// across pages.
func SectionHeader(th *theme.Theme, title string, actions ...func()) {
	ui.Row().Style(s.Width(s.Fill), s.Height(36), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Text(title).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(th.TextMain), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		for _, action := range actions {
			action()
		}
		ui.Spacer()
	})
}

// BusyRow is the shared loading state: a spinner with its label, centered
// so that it holds its space without jumpy layout when content arrives.
func BusyRow(th *theme.Theme, label string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
		ui.Spinner().Label(label).Style(s.TextColor(th.TextSub))
		ui.Text(label).Style(s.FontSize(13), s.TextColor(th.TextSub))
	})
}

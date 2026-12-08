package theme

import (
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/store"
)

// Theme holds colors for rendering the native GPU UI
type Theme struct {
	Name            string
	Background      s.Color
	HeaderBg        s.Color
	HeaderTextColor s.Color
	SidebarBg       s.Color
	PanelBg         s.Color
	HoverBg         s.Color
	ActiveBg        s.Color
	Border          s.Color
	Primary         s.Color
	TextMain        s.Color
	TextSub         s.Color
	TextMuted       s.Color
	PlayBarBg       s.Color
	CardBg          s.Color
	// Danger paints failures. It follows the theme, so that error text
	// keeps its contrast on both surfaces.
	Danger s.Color

	// Some clients use neutral buttons and playback controls beside their accent.
	buttonBg          s.Color
	buttonText        s.Color
	buttonHover       s.Color
	playButtonBg      s.Color
	playButtonText    s.Color
	playButtonHover   s.Color
	progress          s.Color
	primaryForeground s.Color
}

func FromConfig(cfg store.AppConfig) *Theme {
	if cfg.UsesCustomTheme() {
		return FromCustom(cfg.CustomTheme)
	}
	if cfg.Theme == "dark" {
		return DarkTheme()
	}
	return LightTheme()
}

// SetPlatformAccent leaves the selected palette intact outside account mode.
func (t *Theme) SetPlatformAccent(platform string) {
	t.buttonBg, t.buttonText, t.buttonHover, t.progress = s.Color{}, s.Color{}, s.Color{}, s.Color{}
	t.playButtonBg, t.playButtonText, t.playButtonHover = s.Color{}, s.Color{}, s.Color{}
	t.primaryForeground = s.Color{}
	switch platform {
	case "QQ音乐":
		// Keep the web accent as MusicGo's fallback for unverified desktop roles.
		t.Primary = s.Hex("#31c27c")
		// Official Windows 22.81: Button_Play/Pause -> MainWndBottom/play/pause.svg.
		// https://y.qq.com/download/; all three states use the same SVG.
		t.playButtonBg, t.playButtonText, t.playButtonHover = s.Hex("#00f268"), s.Hex("#000000"), s.Hex("#00f268")
	case "汽水音乐":
		// Official PC 3.7.0, assets/main-ClRriGJ-.css (main.asar).
		// The green active state, neutral primary button and slider are separate roles.
		t.Primary = s.Hex("#00cb64")
		t.buttonBg, t.buttonText, t.buttonHover = t.TextMain.Alpha(.85), t.Background, t.TextMain
		t.playButtonBg, t.playButtonText, t.playButtonHover = t.TextMain.Alpha(.05), t.TextMain.Alpha(.85), t.TextMain.Alpha(.1)
		t.progress = s.Hex("#666666")
		if t.IsDark() {
			t.buttonBg, t.buttonText, t.buttonHover = s.Hex("#ffffff").Alpha(.85), s.Hex("#121212"), s.Hex("#ffffff")
			white := s.Hex("#ffffff")
			t.playButtonBg, t.playButtonText, t.playButtonHover = white.Alpha(.05), white.Alpha(.85), white.Alpha(.1)
			t.progress = s.Hex("#b8b8b8")
		}
	case "酷狗概念版":
		// Blue controls with white labels; the APK also ships a cyan v5 palette.
		// Official Android 5.2.9: skin_common_widget_v3 / skin_playing_bar_progress.
		// https://download.kugou.com/ (com.kugou.android.lite, versionCode 11590).
		t.Primary = s.Hex("#00b4ff")
		t.primaryForeground = s.Hex("#ffffff")
		t.progress = s.Hex("#51ccff")
	}
}

// ButtonTheme changes only filled action buttons; switches retain the accent.
func (t *Theme) ButtonTheme(base *ui.Theme) *ui.Theme {
	return buttonTheme(base, t.buttonBg, t.buttonText, t.buttonHover)
}

// PlaybackButtonTheme follows the transport control, not the "play all" action.
func (t *Theme) PlaybackButtonTheme(base *ui.Theme) *ui.Theme {
	return buttonTheme(base, t.playButtonBg, t.playButtonText, t.playButtonHover)
}

func buttonTheme(base *ui.Theme, background, text, hover s.Color) *ui.Theme {
	if background.A == 0 {
		return base
	}
	result := *base
	result.Accent, result.AccentText = background, text
	result.AccentHover, result.AccentPressed = hover, hover
	return &result
}

func (t *Theme) ProgressColor() s.Color {
	if t.progress.A != 0 {
		return t.progress
	}
	return t.Primary
}

// DarkTheme layers deep neutral surfaces under a blue accent, so that the
// eye reads the interface in planes: canvas, sidebar, card, control.
func DarkTheme() *Theme {
	return &Theme{
		Name:       "Dark",
		Background: s.Hex("#111111"), HeaderBg: s.Hex("#111111"),
		HeaderTextColor: s.Hex("#f2f2f2"), SidebarBg: s.Hex("#161616"),
		PanelBg: s.Hex("#111111"), HoverBg: s.Hex("#232323"),
		ActiveBg: s.Hex("#2d2d2d"), Border: s.Hex("#2a2a2a"),
		Primary: s.Hex("#5b8dff"), TextMain: s.Hex("#f2f2f2"),
		TextSub: s.Hex("#a6a6a6"), TextMuted: s.Hex("#9a9a9a"),
		PlayBarBg: s.Hex("#181818"), CardBg: s.Hex("#191919"),
		Danger: s.Hex("#f87171"),
	}
}

// LightTheme layers a quiet grey canvas under white cards and a blue
// accent, with the same plane ordering as the dark theme.
func LightTheme() *Theme {
	return &Theme{
		Name:       "Light",
		Background: s.Hex("#f6f6f6"), HeaderBg: s.Hex("#f6f6f6"),
		HeaderTextColor: s.Hex("#1a1a1a"), SidebarBg: s.Hex("#f1f1f1"),
		PanelBg: s.Hex("#f6f6f6"), HoverBg: s.Hex("#eeeeee"),
		ActiveBg: s.Hex("#e6e6e6"), Border: s.Hex("#e2e2e2"),
		Primary: s.Hex("#2563eb"), TextMain: s.Hex("#1a1a1a"),
		TextSub: s.Hex("#5f5f5f"), TextMuted: s.Hex("#6b6b6b"),
		PlayBarBg: s.Hex("#ffffff"), CardBg: s.Hex("#ffffff"),
		Danger: s.Hex("#dc2626"),
	}
}

// OnPrimary follows the platform's foreground, otherwise choosing by contrast.
func (t *Theme) OnPrimary() s.Color {
	if t.primaryForeground.A != 0 {
		return t.primaryForeground
	}
	if luminance(t.Primary) > 0.179 {
		return s.Hex("#000000")
	}
	return s.Hex("#ffffff")
}

// PrimaryText keeps bright platform accents readable as text and small icons.
// Filled controls retain Primary; lyric overlays already use light text.
func (t *Theme) PrimaryText() s.Color {
	if luminance(t.Primary) > 0.179 && luminance(t.TextMain) < 0.179 {
		return t.Primary.Mix(t.TextMain, .6)
	}
	return t.Primary
}

func luminance(color s.Color) float64 {
	linear := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(color.R) + 0.7152*linear(color.G) + 0.0722*linear(color.B)
}

// IsDark follows the actual background, including custom theme names.
func (t *Theme) IsDark() bool {
	return t != nil && luminance(t.Background) < 0.179
}

// SelectedBg keeps small accent text readable on selected neutral surfaces.
func (t *Theme) SelectedBg() s.Color {
	return t.ActiveBg.Mix(t.CardBg, .5)
}

// PrimaryState preserves text contrast; near black/white it moves inward
// so that the pointer still produces a visible change.
func (t *Theme) PrimaryState(amount float32) s.Color {
	if t.primaryForeground.A != 0 {
		target := s.Hex("#000000")
		if luminance(t.primaryForeground) < .179 {
			target = s.Hex("#ffffff")
		}
		return t.Primary.Mix(target, amount)
	}
	brightness := luminance(t.Primary)
	target := s.Hex("#000000")
	if brightness < .02 || brightness > .179 && brightness < .8 {
		target = s.Hex("#ffffff")
	}
	return t.Primary.Mix(target, amount)
}

// Stage supplies the fixed light foreground used over dark artwork overlays.
func Stage() *Theme {
	t := DarkTheme()
	t.Background = s.Hex("#242424")
	t.TextMain = s.Hex("#fafafa")
	t.TextSub = s.Hex("#bebebe")
	t.Primary = t.TextMain
	t.Border = s.Hex("#707070")
	t.HoverBg = s.Hex("#424242")
	t.ActiveBg = s.Hex("#d8d8d8")
	return t
}

// ForLyrics keeps the user's accent while making controls readable over artwork.
// The library theme and MyGo's application palette are left intact.
func (t *Theme) ForLyrics() *Theme {
	result := *t
	white := s.Hex("#ffffff")
	result.TextMain = white
	result.TextSub = white.Alpha(0.6)
	result.TextMuted = white.Alpha(0.4)
	result.Border = white.Alpha(0.18)
	result.CardBg = white.Alpha(0.08)
	result.HoverBg = white.Alpha(0.12)
	result.ActiveBg = white.Alpha(0.18)
	if result.buttonBg.A != 0 {
		result.buttonBg, result.buttonText, result.buttonHover = white.Alpha(.85), s.Hex("#121212"), white
		result.playButtonBg, result.playButtonText, result.playButtonHover = white.Alpha(.05), white.Alpha(.85), white.Alpha(.1)
		result.progress = s.Hex("#b8b8b8")
	}
	return &result
}

// ToMyGoTheme converts Theme to a native MyGo Theme
func (t *Theme) ToMyGoTheme() *ui.Theme {
	mt := ui.LightTheme()
	if t.IsDark() {
		mt = ui.DarkTheme()
	}
	mt.Background = t.Background
	mt.Surface = t.CardBg
	mt.SurfaceHover = t.HoverBg
	mt.SurfacePressed = t.ActiveBg
	mt.Border = t.Border
	mt.Text = t.TextMain
	mt.TextMuted = t.TextMuted
	mt.Accent = t.Primary
	mt.AccentText = t.OnPrimary()
	mt.AccentHover = t.PrimaryState(.12)
	mt.AccentPressed = t.PrimaryState(.20)
	mt.Focus = t.Primary.Alpha(0.45)
	mt.Selection = t.Primary.Alpha(0.18)
	mt.Danger = t.Danger
	mt.Radius = 10
	mt.Spacing = 4
	mt.Font = "PingFang SC, PingFangSC-Regular, -apple-system, BlinkMacSystemFont, Noto Sans CJK SC, sans-serif"
	return mt
}

// FromCustom creates a Theme from custom config
func FromCustom(cfg *store.CustomThemeCfg) *Theme {
	if cfg == nil {
		return LightTheme()
	}
	t := LightTheme()
	background := parseColor(cfg.ColorBg, parseColor(cfg.ColorPanel, t.Background))
	if luminance(background) < 0.179 {
		t = DarkTheme()
	}
	t.Name = strings.TrimSpace(cfg.Name)
	if t.Name == "" {
		t.Name = "Custom"
	}
	if cfg.ColorPrimary != "" {
		t.Primary = parseColor(cfg.ColorPrimary, t.Primary)
	}
	if cfg.ColorBg != "" {
		t.Background = parseColor(cfg.ColorBg, t.Background)
	}
	if cfg.ColorPanel != "" {
		t.PanelBg = parseColor(cfg.ColorPanel, t.PanelBg)
		t.CardBg = t.PanelBg
		t.HeaderBg = t.PanelBg
		t.SidebarBg = t.PanelBg
		t.PlayBarBg = t.PanelBg
	}
	if cfg.ColorTextMain != "" {
		t.TextMain = parseColor(cfg.ColorTextMain, t.TextMain)
	}
	if cfg.ColorTextSub != "" {
		t.TextSub = parseColor(cfg.ColorTextSub, t.TextSub)
	}
	if cfg.ColorBorder != "" {
		t.Border = parseColor(cfg.ColorBorder, t.Border)
	}
	return t
}

// parseColor reads a color of the configuration, falling back to the color
// the theme holds when the text is not a color.
func parseColor(str string, fallback s.Color) (color s.Color) {
	color = fallback
	defer func() {
		if r := recover(); r != nil {
			color = fallback
		}
	}()
	return s.Hex(str)
}

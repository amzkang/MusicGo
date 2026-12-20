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
	// SurfaceRaised is a slightly elevated neutral plate (active chips, secondary pills).
	SurfaceRaised s.Color
	// AccentPink marks favorite hearts without overtaking the listening-room palette.
	AccentPink s.Color
	// AuraRose and AuraAmber provide warm atmospheric fallback glow behind hero cards.
	AuraRose  s.Color
	AuraAmber s.Color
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

// SetPlatformAccent intentionally preserves MusicGo's unified Listening Room
// palette across all accounts and sources so switching platforms never fractures
// visual identity. Multi-source identity is expressed subtly via PlatformColor.
func (t *Theme) SetPlatformAccent(_ string) {
	t.buttonBg, t.buttonText, t.buttonHover, t.progress = s.Color{}, s.Color{}, s.Color{}, s.Color{}
	t.playButtonBg, t.playButtonText, t.playButtonHover = s.Color{}, s.Color{}, s.Color{}
	t.primaryForeground = s.Color{}
}

// PlatformColor returns a subtle 6px indicator dot color for multi-source rows.
func PlatformColor(platform string) s.Color {
	switch platform {
	case "QQ音乐":
		return s.Hex("#34E680")
	case "汽水音乐":
		return s.Hex("#FF77BC")
	case "酷狗概念版":
		return s.Hex("#67D2FF")
	default:
		return s.Hex("#C2C2C1")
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

// DarkTheme implements Suno's Dark Listening Room palette: warm near-black
// charcoal surfaces, warm ivory primary pills and text, translucent white
// hairlines, and album-art-driven atmospheric warmth.
func DarkTheme() *Theme {
	return &Theme{
		Name:            "Dark",
		Background:      s.Hex("#101012"),
		HeaderBg:        s.Hex("#101012"),
		HeaderTextColor: s.Hex("#F7F4EF"),
		SidebarBg:       s.Hex("#0B0B0D"),
		PanelBg:         s.Hex("#101012"),
		HoverBg:         s.Hex("#1C1C1F"),
		ActiveBg:        s.Hex("#313032"),
		Border:          s.RGBA(255, 255, 255, 0.09),
		Primary:         s.Hex("#F7F4EF"),
		TextMain:        s.Hex("#F7F4EF"),
		TextSub:         s.Hex("#C2C2C1"),
		TextMuted:       s.Hex("#8C8C90"),
		PlayBarBg:       s.Hex("#19191B"),
		CardBg:          s.Hex("#19191B"),
		SurfaceRaised:   s.Hex("#252529"),
		AccentPink:      s.Hex("#FD429C"),
		AuraRose:        s.Hex("#E64468"),
		AuraAmber:       s.Hex("#E66121"),
		Danger:          s.Hex("#FB7185"),
	}
}

// LightTheme implements the Warm Paper daytime listening room: warm ivory paper
// canvas, warm stone rail, pure white cards, and crisp near-black primary pills.
func LightTheme() *Theme {
	return &Theme{
		Name:            "Light",
		Background:      s.Hex("#F7F4EF"),
		HeaderBg:        s.Hex("#F7F4EF"),
		HeaderTextColor: s.Hex("#141416"),
		SidebarBg:       s.Hex("#EFEAE2"),
		PanelBg:         s.Hex("#F7F4EF"),
		HoverBg:         s.Hex("#EAE4DB"),
		ActiveBg:        s.Hex("#E1DAD0"),
		Border:          s.RGBA(16, 16, 18, 0.09),
		Primary:         s.Hex("#101012"),
		TextMain:        s.Hex("#141416"),
		TextSub:         s.Hex("#57534E"),
		TextMuted:       s.Hex("#8A847C"),
		PlayBarBg:       s.Hex("#FFFFFF"),
		CardBg:          s.Hex("#FFFFFF"),
		SurfaceRaised:   s.Hex("#EAE4DB"),
		AccentPink:      s.Hex("#E11D48"),
		AuraRose:        s.Hex("#E64468"),
		AuraAmber:       s.Hex("#E66121"),
		Danger:          s.Hex("#E11D48"),
	}
}

// KickerColor is the small editorial eyebrow tint: a rose derived from the
// artwork aura, softened per surface so it stays legible without becoming a
// second brand color. The cover remains the only saturated color source.
func (t *Theme) KickerColor() s.Color {
	if t.IsDark() {
		return s.Hex("#E8A2B4")
	}
	return s.Hex("#C22A52")
}

// CardShadow lifts cards off the page. On Warm Paper the shadow is warm gray
// and does the separating work instead of a border; on the dark room it is a
// deeper, quieter falloff.
func (t *Theme) CardShadow() s.BoxShadow {
	if t.IsDark() {
		return s.BoxShadow{X: 0, Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, 0.32)}
	}
	return s.BoxShadow{X: 0, Y: 12, Blur: 32, Color: s.RGBA(87, 72, 50, 0.10)}
}

// OnPrimary follows the platform's foreground, otherwise choosing warm ivory
// or near-black by contrast.
func (t *Theme) OnPrimary() s.Color {
	if t.primaryForeground.A != 0 {
		return t.primaryForeground
	}
	if luminance(t.Primary) > 0.179 {
		return s.Hex("#101012")
	}
	return s.Hex("#F7F4EF")
}

// PrimaryText keeps accents readable as text and small icons in both themes.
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

// SelectedBg gives active playing rows a calm elevated charcoal or warm paper
// plane without heavy color saturation.
func (t *Theme) SelectedBg() s.Color {
	if !t.IsDark() {
		// Deeper warm sand than HoverBg so the playing row reads as
		// selected, not merely hovered, without inverting to black.
		return s.Hex("#E4D8C3")
	}
	if t.SurfaceRaised.A != 0 {
		return t.SurfaceRaised
	}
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

// Stage supplies the fixed warm-ivory foreground used over dark artwork overlays.
func Stage() *Theme {
	t := DarkTheme()
	t.Background = s.Hex("#101012")
	t.TextMain = s.Hex("#F7F4EF")
	t.TextSub = s.Hex("#C2C2C1")
	t.Primary = t.TextMain
	t.Border = s.RGBA(255, 255, 255, 0.14)
	t.HoverBg = s.RGBA(255, 255, 255, 0.12)
	t.ActiveBg = s.RGBA(255, 255, 255, 0.20)
	return t
}

// ForLyrics supplies the warm ivory listening-room foreground over blurred cover
// artwork regardless of whether the main window uses Dark or Warm Paper Light.
func (t *Theme) ForLyrics() *Theme {
	result := *t
	ivory := s.Hex("#F7F4EF")
	result.Primary = ivory
	result.primaryForeground = s.Hex("#101012")
	result.TextMain = ivory
	result.TextSub = ivory.Alpha(0.64)
	result.TextMuted = ivory.Alpha(0.42)
	result.Border = s.RGBA(255, 255, 255, 0.14)
	result.CardBg = s.RGBA(255, 255, 255, 0.08)
	result.HoverBg = s.RGBA(255, 255, 255, 0.14)
	result.ActiveBg = s.RGBA(255, 255, 255, 0.22)
	result.progress = ivory
	result.buttonBg, result.buttonText, result.buttonHover = ivory, s.Hex("#101012"), s.Hex("#FCFBF9")
	result.playButtonBg, result.playButtonText, result.playButtonHover = ivory, s.Hex("#101012"), s.Hex("#FCFBF9")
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
	mt.Radius = RadiusMd
	mt.Spacing = Space4
	mt.Font = UISansFont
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

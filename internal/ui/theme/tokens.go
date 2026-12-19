package theme

// Shared geometric and typographic tokens for MusicGo's Suno Listening Room UI.
// Keeping radii, spacing, and typography tiers consistent prevents visual drift
// across native GPU pages and components.
const (
	// Corner radii (4-tier scale matching Suno DESIGN.md)
	RadiusSm   float32 = 6   // Compact badges, keycaps, quality chips
	RadiusMd   float32 = 12  // Track rows, menu items, standard inputs
	RadiusLg   float32 = 20  // Hero cards, plugin/playlist cards, lyric cover
	RadiusPill float32 = 999 // Primary/secondary pills, sidebar active, search, controls

	// Spacing scale (strict 4px grid)
	Space4  float32 = 4
	Space8  float32 = 8
	Space12 float32 = 12
	Space16 float32 = 16
	Space20 float32 = 20
	Space24 float32 = 24
	Space32 float32 = 32

	// Typography scale
	TextXS    float32 = 11 // Badges, metadata, durations
	TextSub   float32 = 13 // Secondary copy, artist/album, labels
	TextBody  float32 = 14 // Track titles, body text, nav labels
	TextTitle float32 = 18 // Section headings
	TextPage  float32 = 28 // Editorial page titles (serif, never bold)
	TextHero  float32 = 44 // Editorial hero titles (serif, never bold)

	// Font stacks
	UISansFont       = "PingFang SC, PingFangSC-Regular, -apple-system, BlinkMacSystemFont, Microsoft YaHei UI, Microsoft YaHei, Segoe UI, Noto Sans CJK SC, sans-serif"
	DisplaySerifFont = "Songti SC, STSong, Noto Serif CJK SC, Source Han Serif SC, Georgia, SimSun, serif"
)

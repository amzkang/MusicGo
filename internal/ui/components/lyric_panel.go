package components

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/lyric"
	"musicgo/internal/player"
	"musicgo/internal/plugin"
	"musicgo/internal/ui/theme"
)

// LyricCoverRadius rounds both the artwork and its card/shadow.
const LyricCoverRadius float32 = 20

const (
	lyricCoverInfoGap    float32 = 20
	lyricCoverInfoHeight float32 = 96
)

// LargeLyricState caches text fitting and tracks seek presentation on the UI thread.
type LargeLyricState struct {
	parsed       *lyric.ParsedLyric
	index        int
	revision     uint64
	skipEntrance bool
	text, font   string
	size         [2]float32
	fontSize     float32
}

// startLyricPacer drives a local lyricTick signal on word/line boundaries while playing.
func startLyricPacer(
	eng *player.Engine,
	playback *PlayerBarState,
	getParsed func() *lyric.ParsedLyric,
	sigs PlaybackSignals,
	lineEntrance bool,
) *ui.Signal[uint64] {
	c := ui.Current()
	tick := ui.NewSignal[uint64](0)

	ui.Watch(func() uint64 {
		var v uint64
		if sigs.PlayStateVer != nil {
			v += sigs.PlayStateVer.Get()
		}
		if sigs.LyricVer != nil {
			v += sigs.LyricVer.Get() * 7
		}
		if sigs.PlaybackVer != nil {
			v += sigs.PlaybackVer.Get() * 13
		}
		if playback != nil && playback.SeekPending != nil {
			if playback.SeekPending.Get() {
				v += 1000
			}
		}
		return v + tick.Get()*31
	}, func(_, _ uint64) {
		parsed := getParsed()
		if parsed == nil || len(parsed.Lines) == 0 || eng.State() != player.StatePlaying {
			return
		}
		if playback != nil && playback.SeekPending != nil && playback.SeekPending.Peek() {
			return
		}
		pos := eng.Position()
		index := parsed.FindCurrentIndex(pos)
		if index < 0 || index >= len(parsed.Lines) {
			return
		}
		line := parsed.Lines[index]
		next := math.Inf(1)
		consider := func(at float64) {
			if at > pos {
				next = min(next, at-pos)
			}
		}
		consider(float64(line.TimeMs) / 1000)
		if index+1 < len(parsed.Lines) {
			consider(float64(parsed.Lines[index+1].TimeMs) / 1000)
		}
		if lineEntrance && !c.Preferences().ReduceMotion && pos*1000 >= float64(line.TimeMs) && pos < float64(line.TimeMs)/1000+0.42 {
			next = min(next, 1.0/60)
		}
		for _, word := range line.Words {
			start := float64(word.TimeMs) / 1000
			consider(start)
			if pos >= start && pos < start+float64(word.DurationMs)/1000 {
				next = min(next, 1.0/60)
			}
		}
		if !math.IsInf(next, 1) {
			delay := max(time.Millisecond, time.Duration(next/max(eng.Speed(), 0.5)*float64(time.Second)))
			cancel := c.After(delay, func() {
				tick.Set(tick.Peek() + 1)
			})
			ui.OnCleanup(cancel)
		}
	})

	return tick
}

// RenderLargeLyric uses the same audio cursor for the sentence, its entrance,
// and source-provided word timing. Pausing freezes all three.
func RenderLargeLyric(
	th *theme.Theme,
	eng *player.Engine,
	getParsed func() *lyric.ParsedLyric,
	playback *PlayerBarState,
	state *LargeLyricState,
	sigs PlaybackSignals,
) {
	c := ui.Current()
	th = th.ForLyrics()
	sizeReader := c.Size()
	lyricTick := startLyricPacer(eng, playback, getParsed, sigs, true)

	fitFontSize := func(text, font string, w, h float32) float32 {
		if state.text == text && state.font == font && state.size == [2]float32{w, h} && state.fontSize > 0 {
			return state.fontSize
		}
		width := w * 0.84
		size := max(float32(14), min(w*0.105, (h-168)*0.26, float32(150)))
		unwrapped := ui.ShapeText(text, s.Of(s.Font(font), s.FontSize(size), s.FontWeight(700)), 0).Width
		if unwrapped > width && width/unwrapped >= 0.55 {
			size *= width / unwrapped * 0.97
		}
		low, high := float32(14), size
		for range 7 {
			mid := (low + high) / 2
			height := ui.ShapeText(text, s.Of(s.Font(font), s.FontSize(mid), s.FontWeight(700)), width).Height
			if height <= (h-168)*0.48 {
				low = mid
			} else {
				high = mid
			}
		}
		state.text, state.font, state.size, state.fontSize = text, font, [2]float32{w, h}, low
		return low
	}

	currentPos := func() float64 {
		_ = lyricTick.Get()
		if sigs.PlaybackVer != nil {
			_ = sigs.PlaybackVer.Get()
		}
		if playback != nil {
			return playback.Position(eng)
		}
		return eng.Position()
	}

	lineInfo := func() (*lyric.ParsedLyric, int, lyric.Line, float64) {
		if sigs.LyricVer != nil {
			_ = sigs.LyricVer.Get()
		}
		parsed := getParsed()
		pos := currentPos()
		index := -1
		line := lyric.Line{Text: "纯音乐，请欣赏"}
		if parsed != nil && len(parsed.Lines) > 0 {
			index = parsed.FindCurrentIndex(pos)
			line = parsed.Lines[index]
		}
		if state.parsed != parsed || state.index != index {
			state.parsed, state.index, state.skipEntrance = parsed, index, false
		}
		if playback != nil && playback.SeekRevision != nil {
			rev := playback.SeekRevision.Get()
			if playback.SeekPending.Get() || rev != state.revision {
				state.skipEntrance = true
			}
			state.revision = rev
		}
		return parsed, index, line, pos
	}

	ui.Box().Label("大字歌词内容").Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		ui.Column().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(18)).Children(func() {
			// Rebuild the text element only when the active line index/lyric changes;
			// animate word highlights and entrance smoothly inside bindings.
			type lineKey struct {
				parsed *lyric.ParsedLyric
				index  int
			}
			ui.DynamicOn(func() lineKey {
				parsed, idx, _, _ := lineInfo()
				return lineKey{parsed: parsed, index: idx}
			}, func(k lineKey) {
				line := lyric.Line{Text: "纯音乐，请欣赏"}
				if k.parsed != nil && k.index >= 0 && k.index < len(k.parsed.Lines) {
					line = k.parsed.Lines[k.index]
				}
				progressFn := func() float32 {
					pos := currentPos()
					if k.index >= 0 && pos*1000 < float64(line.TimeMs) {
						return 1
					}
					if k.index >= 0 && len(line.Words) == 0 && !state.skipEntrance && !c.Preferences().ReduceMotion {
						elapsed := max(float64(0), pos-float64(line.TimeMs)/1000)
						return float32(1 - math.Pow(1-min(elapsed/0.42, 1), 3))
					}
					return 1
				}
				font := c.Theme().Font
				sharedStyle := s.Of(
					s.TextAlign(s.Center), s.Font(font), s.FontWeight(s.Bold), s.MaxLines(4),
					s.Dynamic(func() s.Attr {
						sz := sizeReader.Get()
						fs := fitFontSize(line.Text, font, sz.Width, sz.Height)
						return s.Of(s.Width(sz.Width*0.84), s.FontSize(fs))
					}),
					ui.LiveOpacity(func() float32 { return 0.7 + 0.3*progressFn() }),
					ui.LivePose(func() s.Transform { return s.Transform{Y: 5 * (1 - progressFn())} }),
				)
				if len(line.Words) > 0 {
					ui.Spans(func() []ui.Span {
						return timedLyricSpans(line, th, currentPos())
					}).Label(line.Text).Style(sharedStyle)
				} else {
					ui.Text(line.Text).Style(
						sharedStyle,
						s.TextColor(func() s.Color {
							pos := currentPos()
							if k.index >= 0 && pos*1000 < float64(line.TimeMs) {
								return th.TextSub
							}
							return th.TextMain
						}),
					)
				}
				if line.Translation != "" {
					ui.Text(line.Translation).Style(
						s.TextAlign(s.Center), s.TextColor(th.TextSub), s.MaxLines(2),
						s.Dynamic(func() s.Attr {
							sz := sizeReader.Get()
							fs := fitFontSize(line.Text, font, sz.Width, sz.Height)
							return s.Of(s.Width(sz.Width*0.84), s.FontSize(max(float32(16), min(fs*0.28, 25))))
						}),
					)
				}
			})
		})
	})
}

// Rich text preserves shaping, spaces and wrapping; a source-timed word may
// contain several characters, and its duration must not be split heuristically.
func timedLyricSpans(line lyric.Line, th *theme.Theme, pos float64) []ui.Span {
	spans := make([]ui.Span, 0, len(line.Words))
	for _, word := range line.Words {
		progress := word.Progress(pos)
		spans = append(spans, ui.Span{Text: word.Text, Style: s.TextColor(th.TextSub.Mix(th.PrimaryText(), progress))})
	}
	return spans
}

// RenderLyricBackdrop stretches the small, preblurred bitmap prepared by the
// image cache's worker. Moving the page requires no full-window blur pass.
// The owning lyric sheet clips the overscan to its rounded boundary.
func RenderLyricBackdrop(
	th *theme.Theme,
	getSong func() *plugin.MusicItem,
	getImage func(string) *ui.Bitmap,
	state *LyricBackdropState,
	sigs PlaybackSignals,
) {
	c := ui.Current()
	sizeReader := c.Size()
	if state == nil {
		state = &LyricBackdropState{}
	}
	box := ui.Box().Label("歌词背景").Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0),
		s.Dynamic(func() s.Attr {
			sz := sizeReader.Get()
			return s.Of(s.Width(sz.Width), s.Height(sz.Height))
		}),
	).Cache().Draw(func(p *ui.Painter, r ui.Rect) { state.draw(p, r) })

	ui.Effect(func() {
		if sigs.SongVer != nil {
			_ = sigs.SongVer.Get()
		}
		var song *plugin.MusicItem
		if getSong != nil {
			song = getSong()
		}
		key := ""
		var bitmap *ui.Bitmap
		if song != nil && song.Artwork != "" {
			key = song.Artwork
			if getImage != nil {
				bitmap = getImage(song.Artwork)
			}
		}
		state.update(c.Now(), key, bitmap, c.Preferences().ReduceMotion)
		box.Repaint()
	})
}

// RenderFullScreenLyric is the content between the immersive header
// and the shared player bar: cover and metadata left, full-height lyrics right.
func RenderFullScreenLyric(
	th *theme.Theme,
	eng *player.Engine,
	getParsed func() *lyric.ParsedLyric,
	getImage func(string) *ui.Bitmap,
	coverOffset float32,
	playback *PlayerBarState,
	sigs PlaybackSignals,
) {
	c := ui.Current()
	th = th.ForLyrics()
	sizeReader := c.Size()
	lyricTick := startLyricPacer(eng, playback, getParsed, sigs, false)

	root := ui.Row().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			w := sizeReader.Get().Width
			return s.Of(s.Padding(12, w*0.06, 20, w*0.06), s.Gap(w*0.04))
		}),
	)
	root.Children(func() {
		ui.Column().Style(s.Basis(0), s.Grow(2), s.MinWidth(0), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(lyricCoverInfoGap)).Children(func() {
			ui.Box().Key("lrc_cover_slot").Style(
				s.NoShrink(true),
				s.Y(-coverOffset),
				s.Dynamic(func() s.Attr {
					sz := sizeReader.Get()
					cs := LyricCoverBounds(sz.Width, sz.Height).W
					return s.Of(s.Width(cs), s.Height(cs))
				}),
			)
			ui.Column().Label("歌曲信息").Style(
				s.Height(lyricCoverInfoHeight), s.Align(s.Center), s.Gap(8), s.NoShrink(true),
				s.Dynamic(func() s.Attr {
					sz := sizeReader.Get()
					return s.Width(LyricCoverBounds(sz.Width, sz.Height).W)
				}),
			).Children(func() {
				ui.Text(func() string {
					if sigs.SongVer != nil {
						_ = sigs.SongVer.Get()
					}
					if song := eng.CurrentSong(); song != nil && song.Title != "" {
						return song.Title
					}
					return "暂无播放歌曲"
				}).Style(
					s.Width(s.Fill),
					s.FontSize(func() float32 {
						w := sizeReader.Get().Width
						return max(float32(24), min(w*0.026, float32(32)))
					}),
					s.LineHeight(1.2), s.FontWeight(s.Bold), s.TextAlign(s.Center), s.TextColor(th.TextMain), s.SingleLine(true), s.Ellipsis("…"),
				).ContentTransition(ui.ContentTransition{})

				ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(func() string {
						if sigs.SongVer != nil {
							_ = sigs.SongVer.Get()
						}
						artist := "未知歌手"
						if song := eng.CurrentSong(); song != nil && song.Artist != "" {
							artist = song.Artist
						}
						return "歌手：" + artist
					}).Style(s.Width(s.Fill), s.TextAlign(s.Center), s.FontSize(15), s.LineHeight(1.2), s.TextColor(th.TextSub), s.SingleLine(true), s.Ellipsis("…"))

					ui.Show(func() bool {
						if sigs.SongVer != nil {
							_ = sigs.SongVer.Get()
						}
						song := eng.CurrentSong()
						return song != nil && song.Album != ""
					}, func() {
						ui.Text(func() string {
							if sigs.SongVer != nil {
								_ = sigs.SongVer.Get()
							}
							if song := eng.CurrentSong(); song != nil {
								return "专辑：" + song.Album
							}
							return ""
						}).Style(s.Width(s.Fill), s.TextAlign(s.Center), s.FontSize(15), s.LineHeight(1.2), s.TextColor(th.TextSub), s.SingleLine(true), s.Ellipsis("…"))
					})
				})
			})
		})
		ui.Column().Label("歌词内容").Style(s.Basis(0), s.Grow(3), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
			ui.DynamicOn(func() *lyric.ParsedLyric {
				if sigs.LyricVer != nil {
					_ = sigs.LyricVer.Get()
				}
				return getParsed()
			}, func(parsed *lyric.ParsedLyric) {
				renderScrollableLyrics(eng, parsed, playback, sigs, lyricTick)
			})
		})
	})
}

// LyricCoverBounds is the cover's slot in the 40% left column, between
// the 72-DIP header and 96-DIP bar (body padding: 12 above, 20 below).
// Reserve the metadata beneath it so the travelling cover lands in this slot.
func LyricCoverBounds(w, h float32) ui.Rect {
	infoHeight := lyricCoverInfoGap + lyricCoverInfoHeight
	size := min(w*0.25, (h-168)*0.64, float32(420), max(0, h-200-infoHeight))
	return ui.Rect{X: w*0.228 - size/2, Y: h/2 - 16 - (size+infoHeight)/2, W: size, H: size}
}

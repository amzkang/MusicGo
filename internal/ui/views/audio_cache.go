package views

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/player"
	"musicgo/internal/store"
	"musicgo/internal/ui/theme"
)

func renderAudioCache(th *theme.Theme, state *SettingsViewState, eng *player.Engine, config *store.ConfigManager) {
	c := ui.Current()
	cache := eng.AudioCache()
	if cache == nil {
		return
	}
	pollTick := ui.NewSignal[uint64](0)
	currentLimit := ui.NewSignal(config.SettingsSnapshot().AudioCacheMB)

	ui.Watch(func() uint64 {
		_ = pollTick.Get()
		_ = state.uiVer.Get()
		stats := cache.Stats()
		if state.Busy() || !stats.Ready {
			return 1
		}
		if stats.Downloading {
			return 2
		}
		return 0
	}, func(mode, _ uint64) {
		var delay time.Duration
		switch mode {
		case 1:
			delay = 100 * time.Millisecond
		case 2:
			delay = 500 * time.Millisecond
		default:
			return
		}
		cancel := c.After(delay, func() {
			pollTick.Set(pollTick.Peek() + 1)
		})
		ui.OnCleanup(cancel)
	})

	isBusy := func() bool {
		_ = state.uiVer.Get()
		return state.Busy()
	}

	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text("音频缓存").Style(s.FontSize(14), s.TextColor(th.TextSub))
		for _, mb := range []int{0, 256, 512, 1024, 2048} {
			mb := mb
			label := "关闭"
			if mb > 0 {
				label = fmt.Sprintf("%d MiB", mb)
			}
			choiceButton(label, func() bool { return currentLimit.Get() == mb }).
				Key(fmt.Sprintf("audio_cache_%d", mb)).
				Disabled(isBusy).
				OnClick(func() {
					if currentLimit.Peek() == mb {
						return
					}
					currentLimit.Set(mb)
					_ = config.UpdateAsync(func(cfg *store.AppConfig) { cfg.AudioCacheMB = mb })
					state.SetBusy(true)
					go func() {
						cache.SetLimit(mb)
						c.Post(func() {
							state.SetBusy(false)
							pollTick.Set(pollTick.Peek() + 1)
						})
					}()
				})
		}
	})
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(func() string {
			_ = pollTick.Get()
			_ = state.uiVer.Get()
			stats := cache.Stats()
			return fmt.Sprintf("已用 %.1f MiB", float64(stats.UsedBytes)/(1<<20))
		}).Style(s.FontSize(12), s.TextColor(th.TextMuted))
		ui.Button("清理缓存").Key("audio_cache_clear").Disabled(isBusy).OnClick(func() {
			state.SetBusy(true)
			go func() {
				cache.Clear()
				c.Post(func() {
					state.SetBusy(false)
					pollTick.Set(pollTick.Peek() + 1)
				})
			}()
		})
	})
}

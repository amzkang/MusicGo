package components

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

// HeaderState holds state for header search and controls.
type HeaderState struct {
	Immersive          bool
	ImmersiveExtra     func()
	SearchQuery        *ui.Signal[string]
	SearchHistory      func() []string
	ClearSearchHistory func()
	OnClearHistory     func()
	CanGoBack          func() bool
	SettingsActive     func() bool
	DataVer            *ui.Signal[uint64]

	// Maximized tells whether the window fills the screen. The button that
	// maximizes it shows the glyph of the restored window while it does, so
	// that the user sees what the button will do.
	Maximized *ui.Signal[bool]
}

// AccountChip is the logged-in account the header shows next to the settings
// button; nil hides the chip.
type AccountChip struct {
	Platform string
	Nickname string
	Avatar   string
	Logo     string
	VipLabel string
}

// windowButtonGlyph is the quiet resting color of top-bar control icons.
func windowButtonGlyph(th *theme.Theme) s.Color {
	return th.TextSub
}

// windowButtonStyle keeps window controls quiet and borderless at rest,
// surfacing a soft circular hover plate and deeper press state.
func windowButtonStyle(th *theme.Theme) s.Attr {
	return s.Of(
		s.Background(s.Transparent),
		s.Hover(s.Background(th.HoverBg)),
		s.Pressed(s.Background(th.ActiveBg)),
	)
}

func windowCloseButtonStyle(th *theme.Theme) s.Attr {
	return s.Of(
		s.Background(s.Transparent),
		s.Hover(s.Background(th.Danger)),
		s.Pressed(s.Background(th.Danger.Mix(s.Hex("#000000"), 0.15))),
	)
}

// windowButtonSize is the diameter of the round plate of a window button.
const windowButtonSize = 28

// RenderHeader renders the modern native MyGo top bar.
func RenderHeader(
	th *theme.Theme,
	state *HeaderState,
	account func() *AccountChip,
	accountMenuOpen *ui.Signal[bool],
	accountMode func() bool,
	getImage func(string) *ui.Bitmap,
	onAccountMode func(useAccount bool),
	onAccountLogout func(),
	onSearch func(query string),
	onBack func(),
	onForward func(),
	onMinClick func(),
	onMaxClick func(),
	onCloseClick func(),
	onSettingsClick func(),
) {
	c := ui.Current()
	sizeReader := c.Size()
	header := ui.Row().Style(
		s.Width(s.Fill), s.Height(72), s.NoShrink(true),
		s.BorderWidth(0), s.BorderColor(th.Border),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			if state.Immersive {
				w := sizeReader.Get().Width
				return s.Padding(0, max(float32(24), w*0.045))
			}
			return s.Padding(0, 24)
		}),
	).DragWindow()
	if !state.Immersive {
		header.Draw(func(p *ui.Painter, r ui.Rect) { DrawGlass(p, r, th, th.HeaderBg) })
	}

	buttonSize, glyphSize := float32(windowButtonSize), float32(13)
	renderWindowControls := func() {
		winBtnAnim := ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}, Colors: true})
		glyphStyle := s.Of(s.Width(glyphSize), s.Height(glyphSize), s.TextColor(windowButtonGlyph(th)), s.GroupHover(s.TextColor(th.TextMain)))
		closeGlyphStyle := s.Of(s.Width(glyphSize), s.Height(glyphSize), s.TextColor(windowButtonGlyph(th)), s.GroupHover(s.TextColor(s.Hex("#ffffff"))))

		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			minBtn := ui.ButtonBase().Key("hdr_min_btn").Group().
				Style(s.Width(buttonSize), s.Height(buttonSize), s.Radius(buttonSize/2), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), windowButtonStyle(th), winBtnAnim).
				Label("最小化")
			Scales(minBtn, 1, 0.9)
			minBtn.Children(func() {
				ui.Icon(icons.WindowMinimize).Style(glyphStyle)
			})
			minBtn.OnClick(func() {
				if onMinClick != nil {
					onMinClick()
				}
			})

			maxBtn := ui.ButtonBase().Key("hdr_max_btn").Group().
				Style(s.Width(buttonSize), s.Height(buttonSize), s.Radius(buttonSize/2), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), windowButtonStyle(th), winBtnAnim).
				Label(func() string {
					if state.Maximized != nil && state.Maximized.Get() {
						return "还原"
					}
					return "最大化"
				})
			Scales(maxBtn, 1, 0.9)
			maxBtn.Children(func() {
				ui.Icon(func() *ui.SVG {
					if state.Maximized != nil && state.Maximized.Get() {
						return icons.WindowRestore
					}
					return icons.WindowMaximize
				}).Style(glyphStyle)
			})
			maxBtn.OnClick(func() {
				if onMaxClick != nil {
					onMaxClick()
				}
			})

			closeBtn := ui.ButtonBase().Key("hdr_close_btn").Group().
				Style(s.Width(buttonSize), s.Height(buttonSize), s.Radius(buttonSize/2), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), windowCloseButtonStyle(th), winBtnAnim).
				Label("关闭")
			Scales(closeBtn, 1, 0.9)
			closeBtn.Children(func() {
				ui.Icon(icons.WindowClose).Style(closeGlyphStyle)
			})
			closeBtn.OnClick(func() {
				if onCloseClick != nil {
					onCloseClick()
				}
			})
		})
	}

	header.Children(func() {
		if state.Immersive {
			winBtnAnim := ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}, Colors: true})
			collapse := ui.ButtonBase().Key("lyric_collapse").Group().Label("收起歌词").Tooltip("收起 (Esc)").
				Style(
					s.Width(34), s.Height(34), s.Radius(theme.RadiusPill),
					windowButtonStyle(th), winBtnAnim,
					s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				)
			Scales(collapse, 1, 0.92)
			collapse.Children(func() {
				ui.Icon(icons.ChevronDown).Style(s.Width(18), s.Height(18), s.TextColor(th.TextSub), s.GroupHover(s.TextColor(th.TextMain)))
			})
			collapse.OnClick(func() {
				if onBack != nil {
					onBack()
				}
			})
			ui.Spacer()
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				if state.ImmersiveExtra != nil {
					state.ImmersiveExtra()
				}
				renderWindowControls()
			})
			return
		}

		// Navigation Back / Forward Buttons — borderless at rest, soft hover glow.
		ui.Row().Style(s.Align(s.Center), s.Gap(theme.Space4)).Children(func() {
			backBtn := ui.ButtonBase().Key("nav_back").Group().
				Disabled(func() bool {
					if state.DataVer != nil {
						_ = state.DataVer.Get()
					}
					return onBack == nil || (state.CanGoBack != nil && !state.CanGoBack())
				}).
				Style(s.Width(34), s.Height(34), s.Radius(theme.RadiusPill), s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
				Label("后退").
				Tooltip("后退").
				Children(func() {
					ui.Icon(icons.ChevronLeft).Style(s.Width(16), s.Height(16), s.TextColor(th.TextSub), s.GroupHover(s.TextColor(th.TextMain)))
				}).
				OnClick(func() {
					if onBack != nil {
						onBack()
					}
				})
			HoverLights(backBtn, th)
			Scales(backBtn, 1, 0.94)

			if onForward != nil {
				fwdBtn := ui.ButtonBase().Key("nav_forward").Group().
					Style(s.Width(34), s.Height(34), s.Radius(theme.RadiusPill), s.Background(s.Transparent), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
					Label("前进").
					Tooltip("前进").
					Children(func() {
						ui.Icon(icons.ChevronRight).Style(s.Width(16), s.Height(16), s.TextColor(th.TextSub), s.GroupHover(s.TextColor(th.TextMain)))
					}).
					OnClick(func() {
						onForward()
					})
				HoverLights(fwdBtn, th)
				Scales(fwdBtn, 1, 0.94)
			}
		})

		ui.Box().Style(s.Width(theme.Space12), s.NoShrink(true))

		searchPlate := ui.Row().Label("全局搜索框").Style(
			s.Width(300), s.MinWidth(140), s.Shrink(1), s.Height(36), s.Radius(theme.RadiusPill),
			s.Background(th.HoverBg), s.BorderWidth(1), s.BorderColor(s.Transparent),
			s.FocusWithin(s.BorderColor(th.Primary.Alpha(0.45))),
			s.Padding(0, 14), s.Gap(theme.Space8), s.Align(s.Center),
		)
		searchPlate.Children(func() {
			ui.Icon(icons.Search).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(th.TextMuted))
			renderSearchInput(th, state, searchPlate, onSearch)
			ui.Show(func() bool {
				return state.SearchQuery != nil && state.SearchQuery.Get() != ""
			}, func() {
				clear := ui.ButtonBase().Key("clear_search").Label("清除搜索").
					Style(s.Width(18), s.Height(18), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))
				clear.Children(func() {
					ui.Icon(icons.Close).Style(s.Width(12), s.Height(12), s.TextColor(th.TextMuted))
				})
				clear.OnClick(func() {
					if state.SearchQuery != nil {
						state.SearchQuery.Set("")
					}
				})
			})
		})

		ui.Spacer()

		// Account chip / mode label
		ui.Dynamic(func() {
			if state.DataVer != nil {
				_ = state.DataVer.Get()
			}
			var acct *AccountChip
			if account != nil {
				acct = account()
			}
			if acct == nil {
				ui.Text("音源模式").Style(s.FontSize(12), s.TextColor(th.TextSub))
				ui.Box().Style(s.Width(10), s.NoShrink(true))
				return
			}
			chip := ui.ButtonBase().Key("header_account").Label("账号："+acct.Nickname).
				Style(
					s.Height(32), s.NoShrink(true), s.Radius(theme.RadiusPill), s.Padding(0, 11, 0, 6),
					s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(th.ActiveBg)),
					s.Dynamic(func() s.Attr {
						if accountMenuOpen != nil && accountMenuOpen.Get() {
							return s.Background(th.ActiveBg)
						}
						return s.Background(th.HoverBg)
					}),
				).Tooltip(acct.Platform)
			chip.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
					avatar := ui.Box().Style(
						s.Width(22), s.Height(22), s.NoShrink(true), s.Background(th.ActiveBg),
						s.Align(s.Center), s.Justify(s.Center),
						s.Dynamic(func() s.Attr {
							if getImage != nil && getImage(acct.Avatar) == nil && getImage(acct.Logo) != nil {
								return s.Radius(5.5)
							}
							return s.Radius(11)
						}),
					)
					avatar.Children(func() {
						ui.Dynamic(func() {
							if getImage != nil {
								if bm := getImage(acct.Avatar); bm != nil {
									ui.Image(bm).Fit(ui.Cover).Style(s.Width(22), s.Height(22), s.Radius(11))
									return
								}
								if bm := getImage(acct.Logo); bm != nil {
									ui.Image(bm).Fit(ui.Contain).Style(s.Width(22), s.Height(22), s.Radius(5.5))
									return
								}
							}
							ui.Icon(icons.Headphone).Style(s.Width(12), s.Height(12), s.TextColor(th.TextSub))
						})
					})
					label := "音源模式"
					if accountMode != nil && accountMode() {
						label = acct.Platform
					}
					ui.Text(label).Style(s.FontSize(12), s.TextColor(th.TextMain), s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(96))
					ui.Icon(icons.ChevronDown).Style(s.Width(10), s.Height(10), s.TextColor(th.TextMuted))
				})
			})
			chip.OnClick(func() {
				if accountMenuOpen != nil {
					accountMenuOpen.Set(!accountMenuOpen.Peek())
				}
			})
			renderAccountMenu(th, chip, acct, accountMenuOpen, accountMode, getImage, onAccountMode, onAccountLogout)
			ui.Box().Style(s.Width(10), s.NoShrink(true))
		})

		settings := ui.ButtonBase().Key("header_settings").Group().Label("偏好设置").
			Style(
				s.Width(32), s.Height(32), s.NoShrink(true), s.Radius(16),
				s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(th.HoverBg)),
				s.Pressed(s.Background(th.ActiveBg)),
				s.Dynamic(func() s.Attr {
					if state.SettingsActive != nil && state.SettingsActive() {
						return s.Background(th.ActiveBg)
					}
					return s.Background(s.Transparent)
				}),
			).Tooltip("偏好设置")
		Scales(settings, 1, 0.94)
		settings.Children(func() {
			ui.Icon(icons.Settings).Style(
				s.Width(17), s.Height(17),
				s.Dynamic(func() s.Attr {
					if state.SettingsActive != nil && state.SettingsActive() {
						return s.TextColor(th.TextMain)
					}
					return s.Of(s.TextColor(th.TextSub), s.GroupHover(s.TextColor(th.TextMain)))
				}),
			)
		})
		settings.OnClick(func() {
			if onSettingsClick != nil {
				onSettingsClick()
			}
		})
		ui.Box().Style(s.Width(14), s.NoShrink(true))

		// 3. Right: Window Controls
		renderWindowControls()
	})
}

// renderAccountMenu draws the popover the account chip opens: the profile,
// the library mode switch and the logout action.
func renderAccountMenu(
	th *theme.Theme,
	anchor ui.Element,
	account *AccountChip,
	open *ui.Signal[bool],
	mode func() bool,
	getImage func(string) *ui.Bitmap,
	onMode func(useAccount bool),
	onLogout func(),
) {
	c := ui.Current()
	if open == nil {
		return
	}
	sizeReader := c.Size()
	ui.PopoverBase(anchor, open, func(panel ui.Element) {
		panel.Label("账号菜单").Style(
			s.Margin(8, 0, 0, 0),
			s.Dynamic(func() s.Attr {
				return s.Width(min(252, sizeReader.Get().Width-24))
			}),
			s.Background(th.CardBg), s.BorderWidth(1), s.BorderColor(th.Border), s.Radius(16),
			s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, 0.18)}),
		)

		ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
				avatar := ui.Box().Style(
					s.Width(44), s.Height(44), s.NoShrink(true), s.Background(th.ActiveBg),
					s.Align(s.Center), s.Justify(s.Center),
					s.Dynamic(func() s.Attr {
						if getImage != nil && getImage(account.Avatar) == nil && getImage(account.Logo) != nil {
							return s.Radius(11)
						}
						return s.Radius(22)
					}),
				)
				avatar.Children(func() {
					ui.Dynamic(func() {
						if getImage != nil {
							if bm := getImage(account.Avatar); bm != nil {
								ui.Image(bm).Fit(ui.Cover).Style(s.Width(44), s.Height(44), s.Radius(22))
								return
							}
							if bm := getImage(account.Logo); bm != nil {
								ui.Image(bm).Fit(ui.Contain).Style(s.Width(44), s.Height(44), s.Radius(11))
								return
							}
						}
						ui.Icon(icons.Headphone).Style(s.Width(20), s.Height(20), s.TextColor(th.TextSub))
					})
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Text(account.Nickname).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(th.TextMain), s.SingleLine(true), s.Ellipsis("…"))
					ui.Text(account.Platform).Style(s.FontSize(11), s.TextColor(th.TextMuted), s.SingleLine(true), s.Ellipsis("…"))
					if account.VipLabel != "" {
						ui.Text(account.VipLabel).Style(s.FontSize(11), s.TextColor(th.TextSub), s.SingleLine(true), s.Ellipsis("…"))
					}
				})
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(th.Border))

			useAccount := mode != nil && mode()
			renderAccountModeRow(th, "acct_mode_local", "音源模式", !useAccount, func() {
				open.Set(false)
				if onMode != nil {
					onMode(false)
				}
			})
			renderAccountModeRow(th, "acct_mode_account", "平台登录："+account.Platform, useAccount, func() {
				open.Set(false)
				if onMode != nil {
					onMode(true)
				}
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.NoShrink(true), s.Background(th.Border))

			logout := ui.ButtonBase().Key("acct_logout").Label("退出登录").Style(
				s.Width(s.Fill), s.Height(34), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(th.HoverBg)),
			)
			logout.Children(func() {
				ui.Text("退出登录").Style(s.FontSize(12), s.TextColor(th.Danger))
			})
			logout.OnClick(func() {
				open.Set(false)
				if onLogout != nil {
					onLogout()
				}
			})
		})
	})
}

// renderAccountModeRow is one selectable row of the library mode switch.
func renderAccountModeRow(th *theme.Theme, key, label string, active bool, onClick func()) {
	row := ui.ButtonBase().Key(key).Label(label).Style(
		s.Width(s.Fill), s.Height(34), s.Radius(8), s.Padding(0, 10), s.Cursor(s.CursorPointer),
	)
	if active {
		row.Style(s.Background(th.ActiveBg))
	} else {
		row.Style(s.Hover(s.Background(th.HoverBg)))
	}
	row.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			color := th.TextMain
			if active {
				color = th.PrimaryText()
			}
			ui.Text(label).Style(s.FontSize(12), s.TextColor(color))
			ui.Spacer()
			if active {
				ui.Icon(icons.Check).Style(s.Width(14), s.Height(14), s.TextColor(th.PrimaryText()))
			}
		})
	})
	row.OnClick(func() {
		if !active && onClick != nil {
			onClick()
		}
	})
}

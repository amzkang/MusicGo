package views

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"musicgo/internal/download"
	"musicgo/internal/player"
	"musicgo/internal/plugin"
	"musicgo/internal/ui/anim"
	"musicgo/internal/ui/components"
	"musicgo/internal/ui/icons"
	"musicgo/internal/ui/theme"
)

// DownloadViewState holds the active tab for the download view.
type DownloadViewState struct {
	ActiveTab *ui.Signal[int] // 0: 正在下载, 1: 已下载
}

// NewDownloadViewState creates an initialized DownloadViewState.
func NewDownloadViewState() *DownloadViewState {
	return &DownloadViewState{ActiveTab: ui.NewSignal(0)}
}

// RenderDownload renders the download management page.
func RenderDownload(
	th *theme.Theme,
	state *DownloadViewState,
	dlMgr *download.Manager,
	eng *player.Engine,
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
	requestRedraw func(),
) {
	if state.ActiveTab == nil {
		state.ActiveTab = ui.NewSignal(0)
	}
	if dlMgr == nil {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text("下载服务未就绪").Style(s.FontSize(14), s.TextColor(th.TextMuted))
		})
		return
	}

	type dlSplit struct {
		active    []download.Task
		completed []download.Task
	}
	tasksMemo := ui.NewMemoFunc(func() dlSplit {
		if sigs.DataVer != nil {
			_ = sigs.DataVer.Get()
		}
		allTasks := dlMgr.Tasks()
		var out dlSplit
		for _, t := range allTasks {
			if t.Status == download.StatusCompleted {
				out.completed = append(out.completed, t)
			} else {
				out.active = append(out.active, t)
			}
		}
		return out
	}, nil)

	activeMemo := ui.NewMemoFunc(func() []download.Task { return tasksMemo.Get().active }, nil)
	completedMemo := ui.NewMemoFunc(func() []download.Task { return tasksMemo.Get().completed }, nil)

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), components.PagePaddingAttr(), s.Gap(14)).Children(func() {
		components.PageTitle(th, "下载管理")
		ui.Show(func() bool {
			if sigs.DataVer != nil {
				_ = sigs.DataVer.Get()
			}
			return dlMgr.PersistenceError() != ""
		}, func() {
			ui.Text(func() string {
				if sigs.DataVer != nil {
					_ = sigs.DataVer.Get()
				}
				return "下载记录保存失败: " + dlMgr.PersistenceError()
			}).Style(s.TextColor(th.Danger))
		})

		// Tab selector
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			renderTabsFunc(state.ActiveTab,
				func() string { return fmt.Sprintf("正在下载 (%d)", len(activeMemo.Get())) },
				func() string { return fmt.Sprintf("已下载 (%d)", len(completedMemo.Get())) },
			).Key("dl_tabs")
		})

		ui.DynamicOn(state.ActiveTab.Get, func(tab int) {
			ui.Box().Key(fmt.Sprintf("dl_panel_%d", tab)).
				Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), anim.Tab()).
				Children(func() {
					if tab == 0 {
						renderDownloadingTab(th, dlMgr, activeMemo)
					} else {
						renderDownloadedTab(th, state, dlMgr, eng, completedMemo, sigs, getImage)
					}
				})
		})
	})
}

func renderDownloadingTab(th *theme.Theme, dlMgr *download.Manager, tasksMemo *ui.Memo[[]download.Task]) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
		// Action bar
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(10)).Children(func() {
			components.Button("全部暂停").Key("dl_pause_all").OnClick(func() { dlMgr.PauseAll() })
			components.Button("全部继续").Key("dl_resume_all").OnClick(func() { dlMgr.ResumeAll() })
			components.Button("清空已完成").Key("dl_clear_comp").OnClick(func() { go dlMgr.ClearCompleted() })
			ui.Spacer()
			ui.Text(func() string { return fmt.Sprintf("共 %d 个任务", len(tasksMemo.Get())) }).Style(s.FontSize(12), s.TextColor(th.TextMuted))
		})

		ui.Show(func() bool { return len(tasksMemo.Get()) == 0 }, func() {
			components.EmptyState(th, icons.Download, "暂无正在下载的任务")
		}, func() {
			ui.List(tasksMemo, func(t download.Task) string { return t.ID }, func(t download.Task, _ ui.ListRow) {
				taskID := t.ID
				taskMemo := ui.NewMemoFunc(func() download.Task {
					for _, cur := range tasksMemo.Get() {
						if cur.ID == taskID {
							return cur
						}
					}
					return t
				}, nil)

				ui.Box().Key("dl_task_"+taskID).
					Style(s.Width(s.Fill), s.Background(th.CardBg), s.Radius(12), s.BorderWidth(1), s.BorderColor(th.Border), s.Padding(12, 16)).
					Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							// Row 1: Title, Artist, Status, Actions
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
									ui.Text(t.Song.Title).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(th.TextMain), s.SingleLine(true), s.Ellipsis("…")).Tooltip(t.Song.Title)
									ui.Text(t.Song.Artist).Style(s.FontSize(12), s.TextColor(th.TextSub), s.SingleLine(true), s.Ellipsis("…"))
								})

								ui.Spacer()

								// Task Controls
								ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
									ui.DynamicOn(func() download.DownloadStatus { return taskMemo.Get().Status }, func(st download.DownloadStatus) {
										if st == download.StatusDownloading {
											components.Button("暂停").Key("pause").OnClick(func() { dlMgr.PauseTask(taskID) })
										} else if st == download.StatusPaused || st == download.StatusFailed || st == download.StatusCanceled {
											components.PrimaryButton(th, "继续").Key("resume").OnClick(func() { dlMgr.ResumeTask(taskID) })
										}
									})
									components.IconButton(th, "删除下载任务", icons.Close, th.Danger).Key("delete").OnClick(func() {
										go dlMgr.DeleteTask(taskID, true)
									})
								})
							})

							// Row 2: Progress bar
							progBar := ui.Box().Style(s.Width(s.Fill), s.Height(6), s.Radius(3), s.Background(th.HoverBg))
							progBar.Draw(func(p *ui.Painter, r ui.Rect) {
								cur := taskMemo.Peek()
								progPct := max(float32(0), min(float32(1), float32(cur.Progress)))
								fillCol := th.Primary
								if cur.Status == download.StatusPaused {
									fillCol = th.TextMuted
								} else if cur.Status == download.StatusFailed {
									fillCol = th.Danger
								}
								p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * progPct, H: r.H}, fillCol, 3)
							})
							ui.Effect(func() {
								_ = taskMemo.Get()
								progBar.Repaint()
							})

							// Row 3: Status Details
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
								infoText := func() string {
									cur := taskMemo.Get()
									switch cur.Status {
									case download.StatusQueued:
										return "排队等待中..."
									case download.StatusDownloading:
										return fmt.Sprintf("%s / %s · %s/s (%.1f%%)",
											formatBytes(cur.DownloadedBytes),
											formatBytes(cur.TotalBytes),
											formatBytes(cur.Speed),
											cur.Progress*100,
										)
									case download.StatusPaused:
										return fmt.Sprintf("已暂停 (%s / %s)",
											formatBytes(cur.DownloadedBytes),
											formatBytes(cur.TotalBytes),
										)
									case download.StatusFailed:
										return fmt.Sprintf("下载失败: %s", cur.ErrorMsg)
									default:
										return cur.Status.String()
									}
								}
								ui.Text(infoText).Tooltip(infoText).Style(
									s.Grow(1), s.MinWidth(0), s.FontSize(12),
									s.TextColor(func() s.Color {
										if taskMemo.Get().Status == download.StatusFailed {
											return th.Danger
										}
										return th.TextSub
									}),
									s.SingleLine(true), s.Ellipsis("…"),
								)
								ui.Spacer()
								ui.Text(strings.ToUpper(t.Quality)).Style(s.FontSize(11), s.TextColor(th.TextMuted))
							})
						})
					})
			}).Scrollbars(false).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(8))
		})
	})
}

func renderDownloadedTab(
	th *theme.Theme,
	state *DownloadViewState,
	dlMgr *download.Manager,
	eng *player.Engine,
	tasksMemo *ui.Memo[[]download.Task],
	sigs components.PlaybackSignals,
	getImage func(string) *ui.Bitmap,
) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(12)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(10)).Children(func() {
			components.PrimaryButton(th, "播放全部").Key("dl_play_all").
				Disabled(func() bool {
					if eng == nil {
						return true
					}
					for _, task := range tasksMemo.Get() {
						if task.FileAvailable {
							return false
						}
					}
					return true
				}).
				OnClick(func() {
					if eng == nil {
						return
					}
					tasks := tasksMemo.Peek()
					songs := make([]plugin.MusicItem, 0, len(tasks))
					for _, task := range tasks {
						if !task.FileAvailable {
							continue
						}
						item := task.Song.Clone()
						item.Platform, item.URL = "local", task.FilePath
						songs = append(songs, item)
					}
					eng.SetQueue(songs, 0)
				})

			components.Button("打开下载目录").Key("dl_open_folder").
				Disabled(func() bool {
					tasks := tasksMemo.Get()
					return len(tasks) == 0 || getFileDir(tasks[0].FilePath) == ""
				}).
				OnClick(func() {
					tasks := tasksMemo.Peek()
					if len(tasks) > 0 {
						go openFolderInSystem(getFileDir(tasks[0].FilePath))
					}
				})

			ui.Spacer()
			ui.Text(func() string { return fmt.Sprintf("已下载 %d 首", len(tasksMemo.Get())) }).Style(s.FontSize(12), s.TextColor(th.TextMuted))
		})

		ui.Show(func() bool { return len(tasksMemo.Get()) == 0 }, func() {
			components.EmptyState(th, icons.Folder, "暂无已下载歌曲")
		}, func() {
			ui.List(tasksMemo, func(t download.Task) string { return t.ID }, func(task download.Task, r ui.ListRow) {
				var play func()
				if eng != nil && task.FileAvailable {
					play = func() {
						item := task.Song.Clone()
						item.Platform, item.URL = "local", task.FilePath
						eng.PlaySong(item)
					}
				}
				trailing := formatBytes(task.TotalBytes)
				if !task.FileAvailable {
					trailing = "文件缺失"
				}
				options := songRowOptions{
					IndexFn: r.Index,
					Current: func() bool {
						if sigs.SongVer != nil {
							_ = sigs.SongVer.Get()
						}
						if eng == nil {
							return false
						}
						cur := eng.CurrentSong()
						return cur != nil && cur.Platform == "local" && cur.URL == task.FilePath
					},
					TrailingText: trailing,
					Play:         play,
					Actions: func() {
						if task.FileAvailable {
							components.IconButton(th, "播放", icons.Play, th.PrimaryText()).Key("play").Disabled(eng == nil).OnClick(func() {
								if play != nil {
									play()
								}
							})
						} else {
							components.IconButton(th, "重新下载", icons.Download, th.PrimaryText()).Key("retry").OnClick(func() {
								dlMgr.ResumeTask(task.ID)
								state.ActiveTab.Set(0)
							})
						}
						components.IconButton(th, "删除下载文件", icons.Trash, th.Danger).Key("delete").OnClick(func() {
							go dlMgr.DeleteTask(task.ID, true)
						})
					},
				}
				renderSongRow(th, task.Song, options, getImage)
			}).Scrollbars(false).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		})
	})
}

func formatBytes(b int64) string {
	if b <= 0 {
		return "0 B"
	}
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

func getFileDir(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' || path[i] == '\\' {
			return path[:i]
		}
	}
	return path
}

func openFolderInSystem(dir string) {
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0755)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	_ = cmd.Start()
}

package tray

import (
	"context"
	"fmt"

	"github.com/getlantern/systray"

	"claude-guard/internal/checker"
	"claude-guard/internal/config"
	"claude-guard/internal/guard"
	"claude-guard/internal/launcher"
)

func Run(ctx context.Context, cancel context.CancelFunc, app *guard.App, webURL string) {
	onReady := func() {
		systray.SetIcon(IconIdle)
		systray.SetTitle("Claude Guard")
		systray.SetTooltip("Claude Guard - 检测中...")

		mStatus := systray.AddMenuItem("⚪ 正在检测...", "当前状态")
		mStatus.Disable()
		systray.AddSeparator()

		mOpenUI := systray.AddMenuItem("打开控制面板", "打开本地极简面板")
		mCheck := systray.AddMenuItem("立即体检", "重新检测当前网络环境")
		mLaunch := systray.AddMenuItem("安全启动 Claude Desktop", "体检通过才启动")
		systray.AddSeparator()

		mLockIP := systray.AddMenuItem("锁定当前 IP 为白名单", "防止节点漂移")
		mAlignTZ := systray.AddMenuItem("对齐节点时区", "同步系统时区到出口地区")
		mRestoreTZ := systray.AddMenuItem("恢复北京时间", "恢复 China Standard Time")
		systray.AddSeparator()

		mWatchdog := systray.AddMenuItemCheckbox("后台熔断守护", "高危自动强关 claude.exe", app.CfgMgr.Get().WatchdogEnabled)
		mAutoStart := systray.AddMenuItemCheckbox("开机静默自启", "Windows 登录后自动在托盘运行", app.IsAutoStartEnabled())
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("退出", "退出程序")

		app.SetOnUpdate(func(rep checker.Report) {
			ip := rep.DirectIP.IP
			cc := rep.DirectIP.CountryCode
			if ip == "" && rep.ProxyIP != nil {
				ip = rep.ProxyIP.IP
				cc = rep.ProxyIP.CountryCode
			}
			switch rep.Status {
			case checker.StatusSafe:
				systray.SetIcon(IconSafe)
				mStatus.SetTitle(fmt.Sprintf("🟢 安全 | %s (%s)", ip, cc))
				systray.SetTooltip(fmt.Sprintf("Claude Guard: 安全 | %s (%s)", ip, cc))
			case checker.StatusWarn:
				systray.SetIcon(IconWarn)
				mStatus.SetTitle(fmt.Sprintf("🟡 提醒 | %s (%s)", ip, cc))
				systray.SetTooltip(fmt.Sprintf("Claude Guard: 提醒 | %s (%s)", ip, cc))
			default:
				systray.SetIcon(IconDanger)
				mStatus.SetTitle(fmt.Sprintf("🔴 拦截 | %s (%s)", ip, cc))
				systray.SetTooltip("Claude Guard: " + rep.Summary)
			}
		})

		app.StartWatchdog(ctx)

		go func() {
			for {
				select {
				case <-ctx.Done():
					systray.Quit()
					return
				case <-mOpenUI.ClickedCh:
					_ = launcher.OpenURL(webURL)
				case <-mCheck.ClickedCh:
					go app.CheckNow(ctx)
				case <-mLaunch.ClickedCh:
					go func() { _ = app.LaunchClaude() }()
				case <-mLockIP.ClickedCh:
					go func() { _, _ = app.LockCurrentIP() }()
				case <-mAlignTZ.ClickedCh:
					go func() { _, _ = app.AlignTimezone() }()
				case <-mRestoreTZ.ClickedCh:
					go func() { _ = app.RestoreBeijingTZ() }()
				case <-mWatchdog.ClickedCh:
					enabled := !mWatchdog.Checked()
					if enabled {
						mWatchdog.Check()
					} else {
						mWatchdog.Uncheck()
					}
					_ = app.CfgMgr.Update(func(c *config.Config) { c.WatchdogEnabled = enabled })
				case <-mAutoStart.ClickedCh:
					enabled := !mAutoStart.Checked()
					if err := app.SetAutoStart(enabled); err == nil {
						if enabled {
							mAutoStart.Check()
						} else {
							mAutoStart.Uncheck()
						}
					}
				case <-mQuit.ClickedCh:
					cancel()
					systray.Quit()
					return
				}
			}
		}()
	}

	systray.Run(onReady, func() { cancel() })
}

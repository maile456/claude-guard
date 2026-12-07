package guard

import (
	"context"
	"fmt"
	"sync"
	"time"

	"claude-guard/internal/checker"
	"claude-guard/internal/config"
	"claude-guard/internal/launcher"
	"claude-guard/internal/tz"
)

type App struct {
	CfgMgr *config.Manager

	mu       sync.RWMutex
	report   checker.Report
	hasCheck bool
	onUpdate func(checker.Report)
}

func New(cfgMgr *config.Manager) *App {
	return &App{CfgMgr: cfgMgr}
}

func (a *App) SetOnUpdate(fn func(checker.Report)) {
	a.mu.Lock()
	a.onUpdate = fn
	a.mu.Unlock()
}

func (a *App) LatestReport() (checker.Report, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.report, a.hasCheck
}

func (a *App) CheckNow(ctx context.Context) checker.Report {
	cfg := a.CfgMgr.Get()
	rep := checker.Run(ctx, cfg)

	a.mu.Lock()
	a.report = rep
	a.hasCheck = true
	cb := a.onUpdate
	a.mu.Unlock()

	if cfg.WatchdogEnabled && rep.Status == checker.StatusDanger && rep.ClaudeRunning {
		_ = launcher.KillClaudeDesktop()
	}

	if cb != nil {
		cb(rep)
	}
	return rep
}

func (a *App) StartWatchdog(ctx context.Context) {
	go func() {
		a.CheckNow(ctx)
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if a.CfgMgr.Get().WatchdogEnabled {
					a.CheckNow(ctx)
				}
			}
		}
	}()
}

func (a *App) LockCurrentIP() (string, error) {
	rep, ok := a.LatestReport()
	if !ok {
		rep = a.CheckNow(context.Background())
	}
	ip := rep.DirectIP.IP
	if ip == "" && rep.ProxyIP != nil {
		ip = rep.ProxyIP.IP
	}
	if ip == "" {
		return "", fmt.Errorf("无法获取当前出口 IP")
	}
	if err := a.CfgMgr.Update(func(c *config.Config) { c.AllowedIP = ip }); err != nil {
		return "", err
	}
	go a.CheckNow(context.Background())
	return ip, nil
}

func (a *App) AlignTimezone() (string, error) {
	rep, ok := a.LatestReport()
	if !ok {
		rep = a.CheckNow(context.Background())
	}
	if rep.ExpectedWinTZ == "" {
		return "", fmt.Errorf("无法匹配当前节点时区")
	}
	if err := tz.Set(rep.ExpectedWinTZ); err != nil {
		return "", err
	}
	go a.CheckNow(context.Background())
	return rep.ExpectedWinTZ, nil
}

func (a *App) RestoreBeijingTZ() error {
	if err := tz.RestoreBeijing(); err != nil {
		return err
	}
	go a.CheckNow(context.Background())
	return nil
}

func (a *App) LaunchClaude() error {
	rep := a.CheckNow(context.Background())
	return launcher.LaunchClaudeDesktop(a.CfgMgr.Get(), rep)
}

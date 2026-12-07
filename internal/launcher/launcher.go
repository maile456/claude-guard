package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"claude-guard/internal/checker"
	"claude-guard/internal/config"
)

func LaunchClaudeDesktop(cfg config.Config, rep checker.Report) error {
	if rep.Status == checker.StatusDanger {
		return fmt.Errorf("熔断拦截：%s，已拒绝启动 Claude Desktop", rep.Summary)
	}
	if cfg.ClaudeDesktopPath == "" {
		return fmt.Errorf("未配置 Claude Desktop 路径")
	}
	if strings.HasPrefix(strings.ToLower(cfg.ClaudeDesktopPath), "shell:") {
		return exec.Command("explorer.exe", cfg.ClaudeDesktopPath).Start()
	}
	if _, err := os.Stat(cfg.ClaudeDesktopPath); err != nil {
		return fmt.Errorf("找不到 claude.exe (%s)", cfg.ClaudeDesktopPath)
	}
	return exec.Command(cfg.ClaudeDesktopPath).Start()
}

func KillClaudeDesktop() error {
	cmd := exec.Command("taskkill", "/IM", "claude.exe", "/F")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "not found") || strings.Contains(string(out), "没有找到") {
			return nil
		}
		return fmt.Errorf("taskkill failed: %w", err)
	}
	return nil
}

func OpenURL(u string) error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"claude-guard/internal/checker"
	"claude-guard/internal/config"
	"claude-guard/internal/guard"
	"claude-guard/internal/launcher"
	"claude-guard/internal/server"
	"claude-guard/internal/tray"
)

func main() {
	checkOnly := flag.Bool("check", false, "仅在终端执行一次环境体检并退出")
	silent := flag.Bool("silent", false, "启动托盘时不自动打开控制面板网页")
	flag.Parse()

	exePath, _ := os.Executable()
	cfgPath := filepath.Join(filepath.Dir(exePath), "config.json")
	if wd, err := os.Getwd(); err == nil {
		if _, err := os.Stat(filepath.Join(wd, "go.mod")); err == nil {
			cfgPath = filepath.Join(wd, "config.json")
		}
	}

	cfgMgr, err := config.NewManager(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		os.Exit(1)
	}

	if *checkOnly {
		rep := checker.Run(context.Background(), cfgMgr.Get())
		out, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Println(string(out))
		if rep.Status == checker.StatusDanger {
			os.Exit(2)
		}
		return
	}

	// Single-instance check: if already running, just open the existing dashboard and exit.
	webURL := fmt.Sprintf("http://127.0.0.1:%d", cfgMgr.Get().WebPort)
	if isAlreadyRunning(webURL) {
		if !*silent {
			_ = launcher.OpenURL(webURL)
		}
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	app := guard.New(cfgMgr, exePath)
	_, webURL = server.Start(ctx, app, cfgMgr.Get().WebPort)

	if !*silent {
		_ = launcher.OpenURL(webURL)
	}

	tray.Run(ctx, cancel, app, webURL)
}

func isAlreadyRunning(webURL string) bool {
	client := &http.Client{Timeout: 400 * time.Millisecond}
	resp, err := client.Get(webURL + "/api/ping")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

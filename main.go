package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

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
	// When running via `go run`, store config.json in working directory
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

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	app := guard.New(cfgMgr)
	_, webURL := server.Start(ctx, app, cfgMgr.Get().WebPort)

	if !*silent {
		_ = launcher.OpenURL(webURL)
	}

	tray.Run(ctx, cancel, app, webURL)
}

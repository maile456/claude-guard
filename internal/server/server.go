package server

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"

	"claude-guard/internal/config"
	"claude-guard/internal/guard"
)

//go:embed web/*
var webFS embed.FS

func Start(ctx context.Context, app *guard.App, port int) (*http.Server, string) {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(sub)))

	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"app": "claude-guard"})
	})

	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		rep, ok := app.LatestReport()
		if !ok {
			rep = app.CheckNow(r.Context())
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"report":     rep,
			"config":     app.CfgMgr.Get(),
			"auto_start": app.IsAutoStartEnabled(),
		})
	})

	mux.HandleFunc("/api/autostart", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Enabled bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := app.SetAutoStart(body.Enabled); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		msg := "已关闭开机自启"
		if body.Enabled {
			msg = "已开启开机静默自启"
		}
		writeJSON(w, http.StatusOK, map[string]any{"enabled": body.Enabled, "message": msg})
	})

	mux.HandleFunc("/api/check", func(w http.ResponseWriter, r *http.Request) {
		rep := app.CheckNow(r.Context())
		writeJSON(w, http.StatusOK, map[string]any{"report": rep})
	})

	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		var incoming config.Config
		if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := app.CfgMgr.Update(func(c *config.Config) {
			c.AllowedIP = incoming.AllowedIP
			c.WatchdogEnabled = incoming.WatchdogEnabled
			if incoming.ClaudeDesktopPath != "" {
				c.ClaudeDesktopPath = incoming.ClaudeDesktopPath
			}
		}); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		rep := app.CheckNow(r.Context())
		writeJSON(w, http.StatusOK, map[string]any{"config": app.CfgMgr.Get(), "report": rep})
	})

	mux.HandleFunc("/api/whitelist/lock-current", func(w http.ResponseWriter, r *http.Request) {
		ip, err := app.LockCurrentIP()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "已锁定白名单 IP: " + ip})
	})

	mux.HandleFunc("/api/tz/align", func(w http.ResponseWriter, r *http.Request) {
		winTZ, err := app.AlignTimezone()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "已对齐时区: " + winTZ})
	})

	mux.HandleFunc("/api/tz/restore", func(w http.ResponseWriter, r *http.Request) {
		if err := app.RestoreBeijingTZ(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "已恢复北京时间"})
	})

	mux.HandleFunc("/api/launch/claude", func(w http.ResponseWriter, r *http.Request) {
		if err := app.LaunchClaude(); err != nil {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"message": "体检通过，已启动 Claude Desktop"})
	})

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	srv := &http.Server{Addr: addr, Handler: mux}
	go func() { _ = srv.ListenAndServe() }()
	go func() {
		<-ctx.Done()
		_ = srv.Shutdown(context.Background())
	}()
	return srv, "http://" + addr
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

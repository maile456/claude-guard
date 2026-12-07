package config

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

type Config struct {
	AllowedIP         string `json:"allowed_ip"`
	WatchdogEnabled   bool   `json:"watchdog_enabled"`
	ClaudeDesktopPath string `json:"claude_desktop_path"`
	WebPort           int    `json:"web_port"`
}

type Manager struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

func DefaultConfig() Config {
	return Config{
		AllowedIP:         "",
		WatchdogEnabled:   true,
		ClaudeDesktopPath: detectClaudeDesktop(),
		WebPort:           18999,
	}
}

func NewManager(path string) (*Manager, error) {
	m := &Manager{
		path: path,
		cfg:  DefaultConfig(),
	}
	if err := m.Load(); err != nil {
		if os.IsNotExist(err) {
			_ = m.Save()
			return m, nil
		}
		return m, err
	}
	return m, nil
}

func (m *Manager) Get() Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}

func (m *Manager) Update(fn func(*Config)) error {
	m.mu.Lock()
	fn(&m.cfg)
	if m.cfg.WebPort <= 0 {
		m.cfg.WebPort = 18999
	}
	m.mu.Unlock()
	return m.Save()
}

func (m *Manager) Load() error {
	data, err := os.ReadFile(m.path)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	def := DefaultConfig()
	if err := json.Unmarshal(data, &def); err != nil {
		return err
	}
	if def.ClaudeDesktopPath == "" {
		def.ClaudeDesktopPath = detectClaudeDesktop()
	}
	if def.WebPort <= 0 {
		def.WebPort = 18999
	}
	m.cfg = def
	return nil
}

func (m *Manager) Save() error {
	m.mu.RLock()
	data, err := json.MarshalIndent(m.cfg, "", "  ")
	m.mu.RUnlock()
	if err != nil {
		return err
	}
	if dir := filepath.Dir(m.path); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0755)
	}
	return os.WriteFile(m.path, data, 0644)
}

func detectClaudeDesktop() string {
	localAppData := os.Getenv("LOCALAPPDATA")
	candidates := []string{
		filepath.Join(localAppData, "AnthropicClaude", "claude.exe"),
		filepath.Join(localAppData, "Programs", "claude-desktop", "Claude.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Claude", "Claude.exe"),
	}
	for _, p := range candidates {
		if p != "" {
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	matches, _ := filepath.Glob(filepath.Join(localAppData, "AnthropicClaude", "app-*", "claude.exe"))
	if len(matches) > 0 {
		return matches[len(matches)-1]
	}
	// Check Microsoft Store / MSIX installed Claude Desktop via AppID (version-proof)
	cmd := exec.Command("powershell", "-NoProfile", "-Command",
		"(Get-StartApps | Where-Object { $_.Name -eq 'Claude' } | Select-Object -First 1 -ExpandProperty AppID)")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.Output(); err == nil {
		appID := strings.TrimSpace(string(out))
		if appID != "" {
			return `shell:AppsFolder\` + appID
		}
	}
	return ""
}

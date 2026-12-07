package winutil

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

const runRegPath = `Software\Microsoft\Windows\CurrentVersion\Run`
const runValueName = "ClaudeGuard"

// IsAutoStartEnabled checks whether ClaudeGuard is registered in HKCU Run key.
func IsAutoStartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runRegPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetStringValue(runValueName)
	return err == nil && strings.TrimSpace(val) != ""
}

// SetAutoStart enables or disables silent auto-start at Windows login (no admin required).
func SetAutoStart(enable bool, exePath string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runRegPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enable {
		err := k.DeleteValue(runValueName)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	cmdLine := fmt.Sprintf(`"%s" --silent`, exePath)
	return k.SetStringValue(runValueName, cmdLine)
}

// Notify displays a native Windows balloon notification asynchronously without console flash.
func Notify(title, message string, isError bool) {
	icon := "Info"
	if isError {
		icon = "Error"
	}
	esc := func(s string) string {
		s = strings.ReplaceAll(s, "'", "''")
		s = strings.ReplaceAll(s, "\r", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		return s
	}
	ps := fmt.Sprintf(
		`Add-Type -AssemblyName System.Windows.Forms; `+
			`$n = New-Object System.Windows.Forms.NotifyIcon; `+
			`$n.Icon = [System.Drawing.SystemIcons]::Shield; `+
			`$n.Visible = $true; `+
			`$n.ShowBalloonTip(5000, '%s', '%s', [System.Windows.Forms.ToolTipIcon]::%s); `+
			`Start-Sleep -Seconds 6; $n.Dispose()`,
		esc(title), esc(message), icon,
	)
	go func() {
		cmd := exec.Command("powershell", "-NoProfile", "-WindowStyle", "Hidden", "-Command", ps)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = cmd.Run()
	}()
}

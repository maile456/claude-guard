package tz

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

// IANA timezone -> Windows TimeZone ID mapping
var ianaToWindows = map[string]string{
	// US & Canada
	"America/Los_Angeles":  "Pacific Standard Time",
	"America/Vancouver":    "Pacific Standard Time",
	"America/Denver":       "Mountain Standard Time",
	"America/Phoenix":      "US Mountain Standard Time",
	"America/Salt_Lake_City": "Mountain Standard Time",
	"America/Chicago":      "Central Standard Time",
	"America/Dallas":       "Central Standard Time",
	"America/New_York":     "Eastern Standard Time",
	"America/Toronto":      "Eastern Standard Time",
	"America/Detroit":      "Eastern Standard Time",
	"America/Miami":        "Eastern Standard Time",
	"America/Anchorage":    "Alaskan Standard Time",
	"Pacific/Honolulu":     "Hawaiian Standard Time",

	// Asia-Pacific
	"Asia/Tokyo":        "Tokyo Standard Time",
	"Asia/Seoul":        "Korea Standard Time",
	"Asia/Singapore":    "Singapore Standard Time",
	"Asia/Taipei":       "Taipei Standard Time",
	"Asia/Shanghai":     "China Standard Time",
	"Asia/Hong_Kong":    "China Standard Time",
	"Australia/Sydney":  "AUS Eastern Standard Time",
	"Australia/Melbourne": "AUS Eastern Standard Time",
	"Pacific/Auckland":  "New Zealand Standard Time",

	// Europe
	"Europe/London":    "GMT Standard Time",
	"Europe/Dublin":    "GMT Standard Time",
	"Europe/Berlin":    "W. Europe Standard Time",
	"Europe/Frankfurt": "W. Europe Standard Time",
	"Europe/Amsterdam": "W. Europe Standard Time",
	"Europe/Zurich":    "W. Europe Standard Time",
	"Europe/Paris":     "Romance Standard Time",
	"Europe/Madrid":    "Romance Standard Time",
	"Europe/Stockholm": "W. Europe Standard Time",
	"Europe/Warsaw":    "Central European Standard Time",
}

func runHidden(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func GetCurrent() (string, error) {
	out, err := runHidden("tzutil", "/g")
	if err != nil {
		return "", fmt.Errorf("tzutil /g failed: %w (%s)", err, out)
	}
	return strings.TrimSpace(out), nil
}

func Set(winTZ string) error {
	if winTZ == "" {
		return fmt.Errorf("empty windows timezone id")
	}
	out, err := runHidden("tzutil", "/s", winTZ)
	if err != nil {
		return fmt.Errorf("tzutil /s %q failed: %w (%s)", winTZ, err, out)
	}
	return nil
}

func RestoreBeijing() error {
	return Set("China Standard Time")
}

func IANAToWindows(iana string) (string, bool) {
	if id, ok := ianaToWindows[iana]; ok {
		return id, true
	}
	// Fallback prefix matching
	switch {
	case strings.HasPrefix(iana, "America/"):
		return "Eastern Standard Time", false
	case strings.HasPrefix(iana, "Europe/"):
		return "W. Europe Standard Time", false
	}
	return "", false
}

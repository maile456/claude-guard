package checker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows/registry"

	"claude-guard/internal/config"
	"claude-guard/internal/tz"
)

type Status string

const (
	StatusSafe   Status = "SAFE"
	StatusWarn   Status = "WARN"
	StatusDanger Status = "DANGER"
)

type IPInfo struct {
	IP          string `json:"ip"`
	Country     string `json:"country"`
	CountryCode string `json:"country_code"`
	City        string `json:"city"`
	Timezone    string `json:"timezone"`
	AS          string `json:"as"`
	Proxy       bool   `json:"proxy"`
	Hosting     bool   `json:"hosting"`
	Error       string `json:"error,omitempty"`
}

type ClaudeTrace struct {
	IP        string `json:"ip"`
	Loc       string `json:"loc"`
	Colo      string `json:"colo"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

type Issue struct {
	Level  string `json:"level"` // "danger", "warn", "ok"
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

type Report struct {
	CheckedAt       string      `json:"checked_at"`
	Status          Status      `json:"status"`
	Summary         string      `json:"summary"`
	SystemProxyOn   bool        `json:"system_proxy_on"`
	SystemProxyAddr string      `json:"system_proxy_addr"`
	DirectIP        IPInfo      `json:"direct_ip"`
	ProxyIP         *IPInfo     `json:"proxy_ip,omitempty"`
	ClaudeTrace     ClaudeTrace `json:"claude_trace"`
	IPv6Reachable   bool        `json:"ipv6_reachable"`
	CurrentWinTZ    string      `json:"current_win_tz"`
	ExpectedWinTZ   string      `json:"expected_win_tz"`
	TimezoneMatched bool        `json:"timezone_matched"`
	VPNClients      []string    `json:"vpn_clients"`
	ClaudeRunning   bool        `json:"claude_running"`
	Issues          []Issue     `json:"issues"`
}

var restrictedCountries = map[string]bool{
	"CN": true, "HK": true, "MO": true,
	"RU": true, "BY": true, "IR": true,
	"KP": true, "SY": true, "CU": true, "VE": true,
}

func Run(ctx context.Context, cfg config.Config) Report {
	rep := Report{
		CheckedAt: time.Now().Format("15:04:05"),
	}

	rep.SystemProxyOn, rep.SystemProxyAddr = readSystemProxy()

	var wg sync.WaitGroup
	wg.Add(4)

	go func() {
		defer wg.Done()
		rep.DirectIP = fetchIPAPI(ctx, "")
	}()

	go func() {
		defer wg.Done()
		if rep.SystemProxyOn && rep.SystemProxyAddr != "" {
			info := fetchIPAPI(ctx, rep.SystemProxyAddr)
			rep.ProxyIP = &info
		}
	}()

	go func() {
		defer wg.Done()
		p := ""
		if rep.SystemProxyOn && rep.SystemProxyAddr != "" {
			p = rep.SystemProxyAddr
		}
		rep.ClaudeTrace = fetchClaudeTrace(ctx, p)
	}()

	go func() {
		defer wg.Done()
		rep.IPv6Reachable = checkIPv6()
	}()

	if curTZ, err := tz.GetCurrent(); err == nil {
		rep.CurrentWinTZ = curTZ
	}
	rep.VPNClients, rep.ClaudeRunning = inspectProcesses()

	wg.Wait()

	primary := rep.DirectIP
	if primary.IP == "" && rep.ProxyIP != nil && rep.ProxyIP.IP != "" {
		primary = *rep.ProxyIP
	}

	if primary.Timezone != "" {
		if winTZ, ok := tz.IANAToWindows(primary.Timezone); ok {
			rep.ExpectedWinTZ = winTZ
			rep.TimezoneMatched = strings.EqualFold(rep.CurrentWinTZ, winTZ)
		}
	}

	evaluate(&rep, primary, cfg)
	return rep
}

func evaluate(rep *Report, primary IPInfo, cfg config.Config) {
	danger, warn := 0, 0
	add := func(level, title, detail string) {
		if level == "danger" {
			danger++
		} else if level == "warn" {
			warn++
		}
		rep.Issues = append(rep.Issues, Issue{Level: level, Title: title, Detail: detail})
	}

	if primary.IP == "" {
		add("danger", "无法获取出口 IP", "网络不通或代理异常，禁止启动 Claude")
		rep.Status = StatusDanger
		rep.Summary = "网络异常：无法获取出口 IP"
		return
	}

	// 1. Claude.ai direct trace
	if rep.ClaudeTrace.Error != "" {
		add("warn", "claude.ai 探测失败", rep.ClaudeTrace.Error)
	} else if restrictedCountries[rep.ClaudeTrace.Loc] {
		add("danger", "Claude 侧识别为受限地区", fmt.Sprintf("%s (%s · 节点 %s)", rep.ClaudeTrace.IP, rep.ClaudeTrace.Loc, rep.ClaudeTrace.Colo))
	} else if rep.ClaudeTrace.IP != "" && rep.ClaudeTrace.IP != primary.IP {
		add("danger", "Claude 分流出口不一致", fmt.Sprintf("claude.ai=%s (%s)，系统出口=%s", rep.ClaudeTrace.IP, rep.ClaudeTrace.Loc, primary.IP))
	} else {
		add("ok", "Claude 出口正常", fmt.Sprintf("%s · %s（CF %s · %dms）", rep.ClaudeTrace.IP, rep.ClaudeTrace.Loc, rep.ClaudeTrace.Colo, rep.ClaudeTrace.LatencyMs))
	}

	// 2. Region & whitelist IP
	if restrictedCountries[primary.CountryCode] {
		add("danger", "命中受限地区", fmt.Sprintf("%s 位于 %s (%s)", primary.IP, primary.Country, primary.CountryCode))
	} else if wl := strings.TrimSpace(cfg.AllowedIP); wl != "" && wl != primary.IP {
		add("danger", "IP 漂移（不在白名单）", fmt.Sprintf("当前 %s，白名单锁定为 %s", primary.IP, wl))
	} else if wl != "" {
		add("ok", "白名单 IP 匹配", fmt.Sprintf("%s（%s · %s）", primary.IP, primary.Country, primary.City))
	} else {
		add("ok", "地区合规", fmt.Sprintf("%s（%s · %s）", primary.IP, primary.Country, primary.City))
	}

	// 3. Dual-channel consistency
	if rep.SystemProxyOn && rep.ProxyIP != nil {
		if rep.ProxyIP.Error != "" {
			add("danger", "系统代理异常", fmt.Sprintf("%s: %s", rep.SystemProxyAddr, rep.ProxyIP.Error))
		} else if rep.DirectIP.IP != "" && rep.ProxyIP.IP != rep.DirectIP.IP {
			add("danger", "双通道出口不一致", fmt.Sprintf("TUN=%s，系统代理=%s", rep.DirectIP.IP, rep.ProxyIP.IP))
		} else {
			add("ok", "双通道一致", fmt.Sprintf("TUN 与系统代理 (%s) 均为 %s", rep.SystemProxyAddr, primary.IP))
		}
	}

	// 4. Proxy / Hosting
	if primary.Proxy {
		add("danger", "IP 被标为代理 (proxy=true)", primary.AS)
	} else if primary.Hosting {
		add("warn", "IP 为机房段 (hosting=true)", primary.AS)
	} else {
		add("ok", "IP 属性干净", fmt.Sprintf("proxy=false, hosting=false (%s)", primary.AS))
	}

	// 5. Multi-proxy conflict
	if len(rep.VPNClients) > 1 {
		add("warn", "多个代理软件同时运行", strings.Join(rep.VPNClients, " + ")+"，建议只保留一个")
	}

	// 6. IPv6
	if rep.IPv6Reachable {
		add("warn", "IPv6 处于连通状态", "存在通过 IPv6 泄漏真实地址的风险")
	} else {
		add("ok", "IPv6 已隔离", "不可达，无泄漏风险")
	}

	// 7. Timezone
	if rep.ExpectedWinTZ != "" {
		if rep.TimezoneMatched {
			add("ok", "时区已对齐", rep.CurrentWinTZ)
		} else {
			add("warn", "时区未对齐", fmt.Sprintf("当前 %s，建议对齐为 %s", rep.CurrentWinTZ, rep.ExpectedWinTZ))
		}
	}

	switch {
	case danger > 0:
		rep.Status = StatusDanger
		rep.Summary = fmt.Sprintf("高危拦截：%d 项风险（%s · %s）", danger, primary.IP, primary.CountryCode)
	case warn > 0:
		rep.Status = StatusWarn
		rep.Summary = fmt.Sprintf("存在 %d 项提醒（%s · %s）", warn, primary.IP, primary.CountryCode)
	default:
		rep.Status = StatusSafe
		rep.Summary = fmt.Sprintf("环境安全（%s · %s %s）", primary.IP, primary.CountryCode, primary.City)
	}
}

func readSystemProxy() (bool, string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return false, ""
	}
	defer k.Close()
	enable, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil || enable == 0 {
		return false, ""
	}
	server, _, err := k.GetStringValue("ProxyServer")
	if err != nil {
		return true, ""
	}
	return true, strings.TrimSpace(server)
}

func makeHTTPClient(proxyAddr string) *http.Client {
	tr := &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 4 * time.Second}).DialContext,
		TLSHandshakeTimeout: 4 * time.Second,
	}
	if proxyAddr == "" {
		tr.Proxy = nil
	} else {
		raw := proxyAddr
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		if u, err := url.Parse(raw); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{Transport: tr, Timeout: 6 * time.Second}
}

func fetchIPAPI(ctx context.Context, proxyAddr string) IPInfo {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://ip-api.com/json/?fields=status,message,country,countryCode,city,timezone,as,proxy,hosting,query", nil)
	if err != nil {
		return IPInfo{Error: err.Error()}
	}
	resp, err := makeHTTPClient(proxyAddr).Do(req)
	if err != nil {
		return IPInfo{Error: err.Error()}
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return IPInfo{Error: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	var r struct {
		Status      string `json:"status"`
		Message     string `json:"message"`
		Country     string `json:"country"`
		CountryCode string `json:"countryCode"`
		City        string `json:"city"`
		Timezone    string `json:"timezone"`
		AS          string `json:"as"`
		Proxy       bool   `json:"proxy"`
		Hosting     bool   `json:"hosting"`
		Query       string `json:"query"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return IPInfo{Error: err.Error()}
	}
	if r.Status != "success" {
		return IPInfo{Error: r.Message}
	}
	return IPInfo{
		IP:          r.Query,
		Country:     r.Country,
		CountryCode: r.CountryCode,
		City:        r.City,
		Timezone:    r.Timezone,
		AS:          r.AS,
		Proxy:       r.Proxy,
		Hosting:     r.Hosting,
	}
}

func fetchClaudeTrace(ctx context.Context, proxyAddr string) ClaudeTrace {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://claude.ai/cdn-cgi/trace", nil)
	if err != nil {
		return ClaudeTrace{Error: err.Error()}
	}
	resp, err := makeHTTPClient(proxyAddr).Do(req)
	if err != nil {
		return ClaudeTrace{Error: err.Error()}
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ClaudeTrace{Error: err.Error()}
	}
	ct := ClaudeTrace{LatencyMs: time.Since(start).Milliseconds()}
	for _, line := range strings.Split(string(body), "\n") {
		kv := strings.SplitN(strings.TrimSpace(line), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch kv[0] {
		case "ip":
			ct.IP = kv[1]
		case "loc":
			ct.Loc = kv[1]
		case "colo":
			ct.Colo = kv[1]
		}
	}
	if ct.IP == "" {
		ct.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return ct
}

func checkIPv6() bool {
	conn, err := net.DialTimeout("tcp6", "[2606:4700:4700::1111]:443", 1500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func inspectProcesses() (vpnClients []string, claudeRunning bool) {
	cmd := exec.Command("tasklist", "/FO", "CSV", "/NH")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	found := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Split(strings.TrimSpace(line), ",")
		if len(fields) == 0 {
			continue
		}
		name := strings.ToLower(strings.Trim(fields[0], `"`))
		switch {
		case name == "claude.exe":
			claudeRunning = true
		case name == "clash-verge-service.exe":
			// Idle Windows helper service when Clash Verge is closed; not proxying traffic
		case strings.Contains(name, "clash") || strings.Contains(name, "mihomo"):
			found["Clash"] = true
		case strings.Contains(name, "now加速") || strings.Contains(name, "skycore"):
			found["Now加速"] = true
		case strings.Contains(name, "v2rayn"):
			found["v2rayN"] = true
		case strings.Contains(name, "nekoray") || strings.Contains(name, "nekobox"):
			found["NekoBox"] = true
		}
	}
	for k := range found {
		vpnClients = append(vpnClients, k)
	}
	return vpnClients, claudeRunning
}

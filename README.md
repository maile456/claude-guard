# Claude Guard

> 极简、轻量、单文件零依赖的 Windows 系统托盘 + 本地 Web 控制面板工具，为 **Claude Desktop** 提供网络环境体检、白名单 IP 锁死、高危自动熔断与一键时区对齐。

[![Go](https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/Platform-Windows-0078D6?logo=windows&logoColor=white)]()
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

## 为什么做这个工具？

日常在 Windows 上使用 Claude Desktop 时，最容易触发风控的往往不是技术问题，而是**手滑与网络冲突**：
- 节点掉线自动切回国内 / 香港等受限地区
- 同时开了 Clash 和其他加速器导致代理打架（系统代理与 TUN 出口分裂）
- 节点名写着“美国家宽”，实际被识别为 `proxy=true` 或机房段
- 系统时区与出口地区不匹配

**Claude Guard** 编译为单个 ~7.5 MB 的可执行文件（纯 Go、无 CGO、无外部前端构建依赖），常驻右下角托盘，帮你把这些高频坑一次性兜住。

## 核心功能

- **极速核心体检（~1.2s）**
  - 直测 `https://claude.ai/cdn-cgi/trace`，直接观测 Claude / Cloudflare 看到的真实出口 IP、国家与 CF 节点
  - 双通道出口一致性对比（Windows 系统代理 vs TUN / 直连出口）
  - IP 归属地与属性检测（受限地区拦截、`proxy` / `hosting` 标记）
  - 多代理客户端冲突检测（Clash / Now加速 / v2rayN / NekoBox，自动忽略空转的 `clash-verge-service`）
  - IPv6 隔离检测与 Windows 系统时区匹配检测
- **白名单 IP 锁死 + Fail-Closed 后台熔断守护**
  - 一键锁定当前出口 IP 为唯一白名单
  - 后台每 30 秒自动巡检：一旦检测到 IP 漂移、掉入受限地区或代理异常，托盘立即变红并**自动强制关闭运行中的 `claude.exe`**
- **安全启动 Claude Desktop**
  - 启动前先做一次实时体检，高危状态直接拦截
  - 同时兼容 **Microsoft Store / MSIX 版（`shell:AppsFolder\...`）** 与传统 `.exe` 安装路径
- **一键时区对齐 / 恢复北京时间**
  - 一键将 Windows 时区对齐到当前出口节点所在地区，不用时一键恢复北京时间（`China Standard Time`）
- **无感守护体验**
  - **单实例防重复启动**：后台已在运行时再次双击，直接唤起本地控制面板
  - **Windows 系统通知**：触发高危告警或自动熔断关闭 `claude.exe` 时，右下角立即弹出系统通知
  - **一键开机静默自启**：支持通过当前用户注册表开启/关闭开机静默运行（无需管理员权限）
- **单屏极简本地控制面板**
  - 内嵌于二进制中（`//go:embed`），仅监听 `127.0.0.1:18999`，断网也可正常打开

## 快速开始

### 方式一：直接下载（推荐）

前往 [Releases](https://github.com/maile456/claude-guard/releases) 页面下载最新编译好的 `claude-guard.exe`，双击即可运行（无需安装 Go 或任何依赖）。

### 方式二：从源码编译（Windows）

需要 Go 1.25+：

```powershell
$env:CGO_ENABLED="0"
go build -ldflags="-s -w -H windowsgui" -o claude-guard.exe .
```

### 2. 运行方式

- **双击 `claude-guard.exe`**：右下角出现托盘圆点（🟢 安全 / 🟡 提醒 / 🔴 拦截），并自动打开控制面板 `http://127.0.0.1:18999`。
- **静默启动**（不自动打开网页）：
  ```powershell
  .\claude-guard.exe --silent
  ```
- **命令行单次体检**（适合脚本集成，高危返回退出码 `2`）：
  ```powershell
  go run . --check
  ```

## 免责声明

本项目仅用于个人网络环境诊断、代理一致性排查与本地客户端守护，请遵守 Anthropic 及相关服务商的使用条款。

## License

[MIT](LICENSE)

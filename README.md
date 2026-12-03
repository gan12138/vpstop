# chachanide

極致輕量的 Linux / VPS 統一進程與服務 TUI 管理工具（零背景常駐，關閉即 0 佔用）。

> **English summary below** — [Jump to English README](#english-overview)

[![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/Platform-Linux%20(amd64%2Farm64)%20%7C%20Windows%20Demo-blue)](#快速安裝與部署)

自動檢測並統一管理本機的 **`tmux`**、**`screen`**、**`systemd`**（系統 + 使用者服務）、**`forever`**、**`pm2`**、**`docker`** 以及未納管的監聽埠口進程（如 `nohup` 與原生背景程式）。

## 介面預覽

```text
  chachanide   [演示] tokyo-vps-01  CPU 4.8%  記憶體 214.0M/512.0M  負載 0.18  運行 19d06h
 全部(8)   tmux(2)   screen(1)   systemd(1)   forever(1)   pm2(1)   docker(1)   獨立埠口(1)
╭──────────────────────────────────────────────────────────────────────────────────────────────────╮
│   名稱 / 執行指令                       管理器           狀態       CPU%  記憶體 監聽埠口        │
│ > work (python3) - python3 /srv/bot/tg… tmux work:0.0    運行中     0.9%   34.0M -               │
│   work/shell (zsh) - -zsh               tmux work:1.0    閒置       0.0%    5.0M -               │
│   rss_sync (node) - node /opt/rss-dige… screen           運行中     0.4%   41.0M -               │
│   caddy - /usr/bin/caddy run --environ… systemd          運行中     0.2%   22.0M :80,:443        │
│   webhook.js - /usr/bin/node /srv/hook… forever[0]       運行中     0.6%   38.0M :9000           │
│   shortlink-api - node /srv/shortlink/… pm2#0            運行中     1.1%   49.0M :3000           │
│   memos - neosmemo/memos:stable (./mem… docker           運行中        -       - :5230           │
│   miniserve - nohup ./miniserve -p 808… listening        運行中     0.1%    9.0M :8088           │
╰──────────────────────────────────────────────────────────────────────────────────────────────────╯
╭──────────────────────────────────────────────────────────────────────────────────────────────────╮
│ PID: 1842 | 運行時間: 6d04h | 原始狀態: detached | 工作目錄: /srv/bot                            │
│ 完整指令: python3 /srv/bot/tg_monitor.py --interval 30 | 編輯目標: /srv/bot/tg_monitor.py        │
│ 16:22:01 [INFO] Checked 4 targets, 0 changes                                                     │
│ 16:22:31 [INFO] Price drop detected on RTX-5070 -> pushed to Telegram                            │
│ 16:23:01 [INFO] Heartbeat OK (latency 42ms)                                                      │
╰──────────────────────────────────────────────────────────────────────────────────────────────────╯
 [Enter]跳轉 [e]編輯 [l]日誌 [c]目錄終端 [s]停止 [R]重啟 [Tab]分類 [/]搜尋 [r]刷新 [d]檢測 [L]中/英 [?]說明 [q]退出
```

## 核心特性

- **零常駐、極低資源佔用**：Go 單一靜態執行檔（零外部依賴），關閉即 0 CPU / 0 RAM；基礎進程、記憶體與監聽埠口直讀 `/proc`，Docker 直連 Unix Socket，對 Node.js 工具（`forever` / `pm2`）採用 45 秒快取 + `/proc` 即時刷新策略，不打滿 1C512M 小雞 CPU。
- **六大工具自動檢測**：啟動時自動偵測主機已安裝且運行中的管理器，僅啟用實際存在的模組，並避免意外喚起未啟動的 PM2 daemon。
- **深入透視進程樹**：不只顯示 `tmux` / `screen` 的 session 名稱，還會透過 `/proc` 進程樹追查每個視窗裡**真正在執行的前台程式、工作目錄、編輯目標腳本與監聽埠口**。
- **無縫互動操作**：跳轉進入 `tmux` / `screen` / `docker exec`、呼叫 `$EDITOR` 編輯設定檔、追蹤即時日誌或開啟工作目錄終端，結束後自動回到 `chachanide` 介面。
- **內建繁體中文 / English 雙語**：預設繁體中文，啟動可用 `--lang en` 或介面內隨時按 `L` 切換。

## 快速安裝與部署

### 方式一：從 GitHub Releases 下載預編譯執行檔（推薦）

在 Linux VPS 上執行：

```bash
# 自動偵測架構（amd64 / arm64）並安裝到 /usr/local/bin/chachanide
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
curl -fsSL "https://github.com/gan12138/vpstop/releases/latest/download/chachanide-linux-${ARCH}" \
  -o /usr/local/bin/chachanide
chmod +x /usr/local/bin/chachanide
```

### 方式二：從原始碼自行編譯

需要 Go 1.24+：

```bash
# Linux 本機編譯
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o chachanide .

# Windows PowerShell 交叉編譯 Linux / Windows 執行檔
.\build.ps1        # 僅編譯 linux/amd64
.\build.ps1 -All   # 編譯 linux/amd64、linux/arm64、windows/amd64
```

## 使用方式

```bash
# 1. 打開半圖形化統一管理介面（建議在 VPS 上以 root 執行以完整讀取 /proc 埠口與 cwd）
chachanide

# 2. 快速純文字檢測模式（查看已安裝管理器與運行中的服務）
chachanide --check

# 3. 任何系統（含 Windows / macOS）使用內建模擬資料預覽介面
chachanide --demo

# 4. 指定介面語言與 /proc 刷新間隔
chachanide --lang en --interval 3s
```

### 快捷鍵一覽

| 快捷鍵 | 功能 |
| --- | --- |
| `↑` / `↓` 或 `j` / `k` | 上下選取項目（`g` / `G` 跳至首/尾項） |
| `Tab` / `Shift+Tab` 或 `←` `→` | 切換管理器分類頁籤 |
| `/` | 即時關鍵字搜尋（比對名稱、指令、埠口、工作目錄） |
| `Enter` / `a` | 無縫跳轉進入 `tmux`（已在 tmux 內自動用 `switch-client`）、`screen`、`docker exec` 或即時日誌 |
| `e` | 以 `$VISUAL` / `$EDITOR`（預設 `nano`/`vim`/`vi`）編輯腳本、systemd unit（存檔自動 `daemon-reload`）或 `docker-compose.yml` |
| `l` | 全螢幕追蹤即時日誌（`journalctl -f` / `tail -f` / `docker logs -f` / `tmux capture-pane`） |
| `c` | 直接在選取進程的工作目錄（CWD）打開互動 Shell |
| `s` / `R` | 停止或重啟選取服務（執行前彈出二次確認視窗防誤觸） |
| `r` | 強制刷新所有已檢測管理器（包含快取中的 `forever` / `pm2`） |
| `d` | 檢視六大管理器自動檢測與錯誤診斷彈窗 |
| `L` | 即時切換中文 / English 介面 |
| `?` | 開啟快捷鍵說明 |
| `q` / `Ctrl-C` | 退出程式 |

## 權限說明

- 以 `root` 執行可完整讀取所有使用者的 `/proc/<pid>/fd`（監聽埠口）與 `/proc/<pid>/cwd`，並管理系統級 `systemd` unit 與 `/var/run/docker.sock`。
- 以一般使用者執行仍可正常使用，但受 Linux `/proc` 權限限制，僅能解析自身 UID 進程的監聽埠口與工作目錄；支援 `systemctl --user` 與 rootless Docker（`$XDG_RUNTIME_DIR/docker.sock`）。

---

## English Overview

**chachanide** is an ultra-lightweight, zero-daemon TUI process & service manager for Linux VPS hosts.

- **Unified visibility** across `tmux`, `screen`, `systemd` (system & user units), `forever`, `pm2`, `docker`, and unclaimed listening-port processes.
- **VPS-friendly low overhead**: single static Go binary, reads `/proc` directly, queries Docker over its Unix socket, and caches slow Node.js supervisors (`forever` / `pm2`) while hydrating live CPU/RAM/ports from `/proc`.
- **Interactive workflow**: attach seamlessly (`Enter`), edit scripts/systemd units/compose files (`e`), stream logs (`l`), open a shell in the process CWD (`c`), or stop/restart with confirmation (`s` / `R`).
- **Try anywhere**: run `chachanide --demo --lang en` on Linux or Windows to preview the interface with built-in sample data.

## License

[MIT License](LICENSE)

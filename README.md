# chachanide

極致輕量的 Linux / VPS 統一進程管理與雙欄檔案管理 TUI 工具（零背景常駐，關閉即 0 佔用）。

> **English summary below** — [Jump to English README](#english-overview)

[![Go](https://img.shields.io/badge/Go-1.24+-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/Platform-Linux%20(amd64%2Farm64)%20%7C%20Windows%20Demo-blue)](#快速安裝與一鍵更新)

自動檢測並統一管理本機的 **`tmux`**、**`screen`**、**`systemd`**（系統 + 使用者服務）、**`forever`**、**`pm2`**、**`docker`** 以及未納管的監聽埠口進程（如 `nohup` 與原生背景程式）；同時內建**類 Windows 雙欄 TUI 檔案管理器與底部終端指令會話框**，可在瀏覽操作檔案的同時直接下指令並雙向同步工作目錄。

## 介面預覽

### 1. 進程與服務統一管理

```text
  chachanide   [演示] tokyo-vps-01  CPU 4.8%  記憶體 214.0M/512.0M  負載 0.18  運行 19d06h
 全部(8)   tmux(2)   screen(1)   systemd(1)   forever(1)   pm2(1)   docker(1)   獨立埠口(1)   [F]檔案
╭──────────────────────────────────────────────────────────────────────────────────────────────────╮
│   名稱 / 執行指令                       管理器           狀態       CPU%  記憶體 監聽埠口        │
│ > work (python3) - python3 /srv/bot/tg.. tmux work:0.0   運行中     0.9%   34.0M -               │
│   work/shell (zsh) - -zsh               tmux work:1.0    閒置       0.0%    5.0M -               │
│   rss_sync (node) - node /opt/rss-dige.. screen          運行中     0.4%   41.0M -               │
│   caddy - /usr/bin/caddy run --environ.. systemd         運行中     0.2%   22.0M :80,:443        │
│   webhook.js - /usr/bin/node /srv/hook.. forever[0]      運行中     0.6%   38.0M :9000           │
│   shortlink-api - node /srv/shortlink/.. pm2#0           運行中     1.1%   49.0M :3000           │
│   memos - neosmemo/memos:stable (./mem.. docker          運行中        -       - :5230           │
│   miniserve - nohup ./miniserve -p 808.. listening       運行中     0.1%    9.0M :8088           │
╰──────────────────────────────────────────────────────────────────────────────────────────────────╯
╭──────────────────────────────────────────────────────────────────────────────────────────────────╮
│ PID: 1842 | 運行時間: 6d04h | 原始狀態: detached | 工作目錄: /srv/bot                            │
│ 完整指令: python3 /srv/bot/tg_monitor.py --interval 30 | 編輯目標: /srv/bot/tg_monitor.py        │
│ 16:22:01 [INFO] Checked 4 targets, 0 changes                                                     │
│ 16:22:31 [INFO] Price drop detected on RTX-5070 -> pushed to Telegram                            │
│ 16:23:01 [INFO] Heartbeat OK (latency 42ms)                                                      │
╰──────────────────────────────────────────────────────────────────────────────────────────────────╯
 [Enter]跳轉 [e]編輯 [l]日誌 [c]目錄終端 [f]檔案 [s]停止 [R]重啟 [Tab]分類 [/]搜尋 [r]刷新 [d]檢測 [L]中/英 [?]說明 [q]退出
```

### 2. 雙欄檔案管理器 + 底部終端會話框（按 `f` / `F` 進入）

```text
  chachanide   tokyo-vps-01  CPU 4.8%  記憶體 214.0M/512.0M  負載 0.18  運行 19d06h
 全部(8)   tmux(2)   screen(1)   systemd(1)   ...   [F]檔案
╭─ 導覽樹 ─────────────╮╭─ /srv/bot (6 項) ───────────────────────────────────────────────────────╮
│ * ~ Home             ││   名稱                                      大小 權限       修改時間    │
│ * /                  ││ > + ..                                         - drwxr-xr-x -           │
│ - /                  ││   + logs                                       - drwxr-xr-x 12-03 21:40 │
│   + etc              ││     config.yaml                             1.8K -rw------- 12-01 09:30 │
│   - srv              ││   * run.sh                                  420B -rwxr-xr-x 11-28 14:22 │
│     > bot            ││     tg_monitor.py                          14.2K -rw-r--r-- 12-02 18:15 │
╰──────────────────────╯╰─────────────────────────────────────────────────────────────────────────╯
╭─────────────────────────────────────────────────────────────────────────────────────────────────╮
│ 終端會話 (/srv/bot)                                                                             │
│ $ git status -s                                                                                 │
│  M tg_monitor.py                                                                                │
│ tokyo-vps-01:bot $ _                                                                            │
╰─────────────────────────────────────────────────────────────────────────────────────────────────╯
 [清單] [Tab]切焦點 [Enter]開啟/編輯 [:]輸指令 [y/x/p]複製/剪下/貼上 [F2]重命名 [n/N]新建(n/N) [Del]刪除 [F]進程管理
```

## 核心特性

- **零常駐、極低資源佔用**：Go 單一靜態執行檔（零外部依賴），關閉即 0 CPU / 0 RAM；基礎進程、記憶體與監聽埠口直讀 `/proc`，Docker 直連 Unix Socket，對 Node.js 工具（`forever` / `pm2`）採用 45 秒快取 + `/proc` 即時刷新策略，不打滿 1C512M 小雞 CPU。
- **六大工具自動檢測**：啟動時自動偵測主機已安裝且運行中的管理器，僅啟用實際存在的模組，並避免意外喚起未啟動的 PM2 daemon。
- **深入透視進程樹**：不只顯示 `tmux` / `screen` 的 session 名稱，還會透過 `/proc` 進程樹追查每個視窗裡**真正在執行的前台程式、工作目錄、編輯目標腳本與監聽埠口**。
- **類 Windows 雙欄檔案管理器 + 底部終端會話框**：
  - 左欄常用捷徑與**按需懶載入目錄樹**（不做全盤掃描），右欄檔案詳細清單（支援過濾、複製/剪下/貼上、重命名、新建、刪除確認與 `$EDITOR` 直接編輯），可由選中進程按 `f` 直接跳入其工作目錄（`CWD`）。
  - 底部內建輕量終端會話框：**`cd` 與上方目錄雙向即時同步**、支援指令歷史（`Up`/`Down`）、`Tab` 路徑補全、300 行環狀輸出緩衝（防記憶體暴漲），執行 `vim`/`htop`/`tmux` 等互動程式自動交接終端；並支援滑鼠點擊切換焦點與滾輪捲動。
- **無縫互動操作**：跳轉進入 `tmux` / `screen` / `docker exec`、呼叫 `$EDITOR` 編輯設定檔、追蹤即時日誌或開啟工作目錄終端，結束後自動回到 `chachanide` 介面。
- **內建繁體中文 / English 雙語**：預設繁體中文，啟動可用 `--lang en` 或介面內隨時按 `L` 切換。

## 快速安裝與一鍵更新

### 方式一：一鍵安裝 / 一鍵更新腳本（推薦）

在 Linux VPS 上直接執行以下指令，即可自動完成安裝；**日後再次執行同一條指令即可一鍵更新至最新版**：

```bash
curl -fsSL https://raw.githubusercontent.com/gan12138/vpstop/main/update.sh | bash
```

若系統只有 `wget`：

```bash
wget -qO- https://raw.githubusercontent.com/gan12138/vpstop/main/update.sh | bash
```

進階參數：

```bash
# 免 root / sudo，安裝或更新至 ~/.local/bin/chachanide
curl -fsSL https://raw.githubusercontent.com/gan12138/vpstop/main/update.sh | bash -s -- --user

# 強制重新下載覆蓋（即使已是最新版本）
curl -fsSL https://raw.githubusercontent.com/gan12138/vpstop/main/update.sh | bash -s -- --force

# 指定安裝特定版本
curl -fsSL https://raw.githubusercontent.com/gan12138/vpstop/main/update.sh | bash -s -- --version v0.2.0
```

> `update.sh` 會自動偵測 `amd64` / `arm64` 架構、比對已安裝版本與最新 GitHub Release、透過 `checksums.txt` 驗證 SHA-256 校驗碼，並以原子替換寫入 `/usr/local/bin/chachanide`（無權限時自動提示或切至 `~/.local/bin`）。

### 方式二：手動從 GitHub Releases 下載

```bash
# Linux（自動偵測 amd64 / arm64）
ARCH=$(uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
curl -fsSL "https://github.com/gan12138/vpstop/releases/latest/download/chachanide-linux-${ARCH}" \
  -o /usr/local/bin/chachanide
chmod +x /usr/local/bin/chachanide
```

Windows 使用者可於 [Releases](https://github.com/gan12138/vpstop/releases/latest) 下載 `chachanide-windows-amd64.exe`。

### 方式三：從原始碼自行編譯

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

### 快捷鍵一覽（進程管理模式）

| 快捷鍵 | 功能 |
| --- | --- |
| `↑` / `↓` 或 `j` / `k` | 上下選取項目（`g` / `G` 跳至首/尾項） |
| `Tab` / `Shift+Tab` 或 `←` `→` | 切換管理器分類頁籤 |
| `/` | 即時關鍵字搜尋（比對名稱、指令、埠口、工作目錄） |
| `Enter` / `a` | 無縫跳轉進入 `tmux`（已在 tmux 內自動用 `switch-client`）、`screen`、`docker exec` 或即時日誌 |
| `e` | 以 `$VISUAL` / `$EDITOR`（預設 `nano`/`vim`/`vi`）編輯腳本、systemd unit（存檔自動 `daemon-reload`）或 `docker-compose.yml` |
| `l` | 全螢幕追蹤即時日誌（`journalctl -f` / `tail -f` / `docker logs -f` / `tmux capture-pane`） |
| `c` | 直接在選取進程的工作目錄（CWD）打開互動 Shell |
| `f` / `F` | 打開雙欄檔案管理器 + 底部終端會話框（`f` 直接進入選取進程的 CWD，`F` 切換模式） |
| `s` / `R` | 停止或重啟選取服務（執行前彈出二次確認視窗防誤觸） |
| `r` | 強制刷新所有已檢測管理器（包含快取中的 `forever` / `pm2`） |
| `d` | 檢視六大管理器自動檢測與錯誤診斷彈窗 |
| `L` | 即時切換中文 / English 介面 |
| `?` | 開啟快捷鍵說明 |
| `q` / `Ctrl-C` | 退出程式 |

### 快捷鍵一覽（雙欄檔案管理器與底部會話框）

| 快捷鍵 | 功能 |
| --- | --- |
| `Tab` / `Shift+Tab` | 在「檔案清單 → 導覽樹 → 底部終端會話框」之間循環切換焦點（亦支援滑鼠點擊與滾輪） |
| `:` / `Esc` | 按 `:` 立即跳至底部輸入指令；在指令框按 `Esc` 退回檔案清單 |
| `Enter` / `Backspace` | 進入資料夾或用 `$EDITOR` 編輯檔案 / 返回上一層目錄 |
| `y` / `x` (`Ctrl+X`) / `p` (`Ctrl+V`) | 複製、剪下、貼上檔案或資料夾（支援跨磁碟移動與 32KB 串流複製） |
| `F2` / `r` | 重新命名選取的檔案或資料夾 |
| `n` / `N` | 在目前目錄新建檔案（`n`）或新建資料夾（`N`） |
| `Del` / `d` | 刪除選取項目（附二次確認彈窗） |
| `/` | 即時過濾目前資料夾內項目 |
| `Tab`（指令框內） | 當前目錄路徑自動補全；`↑`/`↓` 瀏覽指令歷史；`Ctrl+L` 清空輸出；`Ctrl+C` 中斷執行中指令 |
| `F` | 切換回進程管理介面 |

## 權限說明

- 以 `root` 執行可完整讀取所有使用者的 `/proc/<pid>/fd`（監聽埠口）與 `/proc/<pid>/cwd`，並管理系統級 `systemd` unit 與 `/var/run/docker.sock`。
- 以一般使用者執行仍可正常使用，但受 Linux `/proc` 權限限制，僅能解析自身 UID 進程的監聽埠口與工作目錄；支援 `systemctl --user` 與 rootless Docker（`$XDG_RUNTIME_DIR/docker.sock`）。

---

## English Overview

**chachanide** is an ultra-lightweight, zero-daemon TUI process manager and dual-pane file explorer for Linux VPS hosts.

- **Unified process visibility** across `tmux`, `screen`, `systemd` (system & user units), `forever`, `pm2`, `docker`, and unclaimed listening-port processes.
- **Dual-pane TUI file manager + bottom terminal session box** (`f` / `F`): lazy-loaded folder tree + file list with copy/cut/paste/rename/new/delete and `$EDITOR` integration, paired with a bottom command runner featuring bidirectional `cd` sync, `Tab` path completion, command history, 300-line ring buffer, and `tea.ExecProcess` handoff for fullscreen programs (`vim`, `htop`, `tmux`).
- **VPS-friendly low overhead**: single static Go binary, reads `/proc` directly, queries Docker over its Unix socket, and caches slow Node.js supervisors (`forever` / `pm2`) while hydrating live CPU/RAM/ports from `/proc`.
- **One-click install & update (Linux)**:
  ```bash
  curl -fsSL https://raw.githubusercontent.com/gan12138/vpstop/main/update.sh | bash
  ```
- **Try anywhere**: run `chachanide --demo --lang en` on Linux or Windows to preview the interface with built-in sample data.

## License

[MIT License](LICENSE)

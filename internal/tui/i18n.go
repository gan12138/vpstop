package tui

import (
	"strings"

	"chachanide/internal/model"
)

// Lang selects the UI language ("zh" or "en").
type Lang string

const (
	LangZH Lang = "zh"
	LangEN Lang = "en"
)

// ParseLang normalizes a user-provided language string (defaults to zh).
func ParseLang(s string) Lang {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "en", "english":
		return LangEN
	default:
		return LangZH
	}
}

type Messages struct {
	DemoTag            string
	HostCPU            string
	HostRAM            string
	HostLoad           string
	HostUp             string
	DetectedFmt        string
	TabAll             string
	TabPorts           string
	ColName            string
	ColManager         string
	ColState           string
	ColCPU             string
	ColMem             string
	ColPorts           string
	Scanning           string
	EmptyList          string
	NoSelected         string
	MetaPID            string
	MetaUp             string
	MetaStatus         string
	MetaCWD            string
	MetaCmd            string
	MetaEdit           string
	NoPreview          string
	TooSmall           string
	KeyJump            string
	KeyEdit            string
	KeyLogs            string
	KeyShell           string
	KeyStop            string
	KeyRestart         string
	KeyFilter          string
	KeySearch          string
	KeyRefresh         string
	KeyDetect          string
	KeyLang            string
	KeyHelp            string
	KeyQuit            string
	ConfirmStopTitle   string
	ConfirmStopHint    string
	ConfirmRstTitle    string
	ConfirmRstHint     string
	ModalTarget        string
	ModalCmd           string
	DiagTitle          string
	DiagItemsFmt       string
	DiagCloseHint      string
	HelpTitle          string
	HelpLines          []string
	HelpCloseHint      string
	MsgCancelled       string
	MsgRefreshing      string
	MsgLangSwitched    string
	MsgStopUnsupported string
	MsgRstUnsupported  string
	MsgDemoAttachFmt   string
	MsgDemoLogsFmt     string
	MsgDemoEditFmt     string
	MsgDemoNoEditFmt   string
	MsgDemoShellFmt    string
	MsgDemoActionFmt   string
	MsgNoAttachHintFmt string
	MsgNoAttachFmt     string
	MsgNoLogsFmt       string
	MsgNoEditFmt       string
	MsgNoCWDFmt        string
	MsgReturnedFmt     string
	MsgReturnedErrFmt  string
	MsgClosedLogsFmt   string
	MsgEditedFmt       string
	MsgReturnedShell   string
	MsgActionOKFmt     string
	MsgActionFailFmt   string
	WordStop           string
	WordRestart        string
	StatusRunning      string
	StatusIdle         string
	StatusStopped      string
	StatusFailed       string
	StatusUnknown      string

	// File manager & terminal session box
	TabFiles           string
	FilesTreeTitle     string
	FilesListTitleFmt  string
	FilesColName       string
	FilesColSize       string
	FilesColPerm       string
	FilesColMod        string
	FilesEmptyDir      string
	FilesShellTitleFmt string
	FilesShellRunning  string
	FilesShellEmpty    string
	FilesKeyFocus      string
	FilesFocusList     string
	FilesFocusTree     string
	FilesFocusShell    string
	FilesKeyOpen       string
	FilesKeyCmd        string
	FilesKeyRename     string
	FilesKeyNew        string
	FilesKeyDel        string
	FilesKeyCopy       string
	FilesKeyCut        string
	FilesKeyPaste      string
	FilesKeyBack       string
	FilesPromptRename  string
	FilesPromptNewFile string
	FilesPromptNewDir  string
	FilesPromptHint    string
	FilesConfirmDel    string
	FilesConfirmDelYes string
	FilesCopiedFmt     string
	FilesCutFmt        string
	FilesPastedFmt     string
	FilesRenamedFmt    string
	FilesCreatedFmt    string
	FilesDeletedFmt    string
	FilesErrFmt        string
	FilesClipEmpty     string
	KeyFiles           string
}

var msgZH = Messages{
	DemoTag:            "[演示]",
	HostCPU:            "CPU",
	HostRAM:            "記憶體",
	HostLoad:           "負載",
	HostUp:             "運行",
	DetectedFmt:        "已檢測 %d/6 管理器 [d]",
	TabAll:             "全部",
	TabPorts:           "獨立埠口",
	ColName:            "名稱 / 執行指令",
	ColManager:         "管理器",
	ColState:           "狀態",
	ColCPU:             "CPU%",
	ColMem:             "記憶體",
	ColPorts:           "監聽埠口",
	Scanning:           "  正在掃描 /proc 並自動檢測 tmux/screen/systemd/forever/pm2/docker...",
	EmptyList:          "  找不到符合條件的進程或服務，可按 [d] 查看各管理器自動檢測結果。",
	NoSelected:         "尚未選取任何項目",
	MetaPID:            "PID",
	MetaUp:             "運行時間",
	MetaStatus:         "原始狀態",
	MetaCWD:            "工作目錄",
	MetaCmd:            "完整指令",
	MetaEdit:           "編輯目標",
	NoPreview:          "（尚無即時日誌或終端預覽輸出）",
	TooSmall:           "終端視窗過小（最小需 40x14），請放大視窗或按 q 退出。",
	KeyJump:            "跳轉",
	KeyEdit:            "編輯",
	KeyLogs:            "日誌",
	KeyShell:           "目錄終端",
	KeyStop:            "停止",
	KeyRestart:         "重啟",
	KeyFilter:          "分類",
	KeySearch:          "搜尋",
	KeyRefresh:         "刷新",
	KeyDetect:          "檢測",
	KeyLang:            "中/英",
	KeyHelp:            "說明",
	KeyQuit:            "退出",
	ConfirmStopTitle:   "確認停止服務",
	ConfirmStopHint:    "按 [y] 確認「停止」，按 [n] 或 [Esc] 取消。",
	ConfirmRstTitle:    "確認重啟服務",
	ConfirmRstHint:     "按 [y] 確認「重啟」，按 [n] 或 [Esc] 取消。",
	ModalTarget:        "目標",
	ModalCmd:           "指令",
	DiagTitle:          "本機六大管理器自動檢測結果",
	DiagItemsFmt:       "項目:%-3d",
	DiagCloseHint:      "按 [Esc] 或 [d] 關閉",
	HelpTitle:          "chachanide - 超輕量 VPS 統一進程管理介面",
	HelpLines: []string{
		"  Up/Down 或 j/k 上下選取服務或進程",
		"  Tab / Left/Right 切換管理器分類（全部 / tmux / screen / systemd / forever / pm2 / docker）",
		"  /              即時關鍵字搜尋（支援名稱、指令、埠口、工作目錄）",
		"  Enter / a      無縫跳轉進入 tmux、screen、docker exec 或即時日誌，離開自動返回",
		"  e              用 $EDITOR 編輯腳本、systemd unit（自動 daemon-reload）或 compose 檔",
		"  l              全螢幕追蹤即時日誌（journalctl -f / tail -f / docker logs / tmux）",
		"  c              直接在該進程的工作目錄（CWD）打開互動終端",
		"  f / F          打開雙欄檔案管理器 + 底部指令會話框（f 從選中進程目錄進入）",
		"  s / R          停止或重啟選取項目（執行前會彈窗確認防誤觸）",
		"  r              強制全面刷新（包含快取中的 forever / pm2）",
		"  d              檢視六大管理器的自動檢測與錯誤診斷資訊",
		"  L              即時切換介面語言（中文 / English）",
		"  q / Ctrl-C     退出（關閉後 0 CPU / 0 記憶體佔用）",
	},
	HelpCloseHint:      "按 [Esc] 或 [?] 關閉",
	MsgCancelled:       "已取消操作",
	MsgRefreshing:      "正在強制刷新所有已檢測的管理器...",
	MsgLangSwitched:    "已切換為繁體中文介面（按 L 可切換英文）",
	MsgStopUnsupported: "此項目不支援停止操作：",
	MsgRstUnsupported:  "此項目不支援重啟操作：",
	MsgDemoAttachFmt:   "[演示] 實際在 VPS 上會跳轉進入：%s (%s)",
	MsgDemoLogsFmt:     "[演示] 實際在 VPS 上會全螢幕追蹤日誌：%s",
	MsgDemoEditFmt:     "[演示] 實際在 VPS 上會用 $EDITOR 打開：%s",
	MsgDemoNoEditFmt:   "[演示] %s 沒有偵測到可編輯的腳本或設定檔",
	MsgDemoShellFmt:    "[演示] 實際在 VPS 上會在目錄開啟終端：%s",
	MsgDemoActionFmt:   "[演示] 已模擬「%s」操作：%s (%s)",
	MsgNoAttachHintFmt: "%s 無互動介面可跳轉，可按 [c] 進入目錄 %s",
	MsgNoAttachFmt:     "%s 不支援跳轉進入",
	MsgNoLogsFmt:       "%s 沒有即時日誌串流",
	MsgNoEditFmt:       "未偵測到 %s 的可編輯腳本或設定檔",
	MsgNoCWDFmt:        "無法取得 %s 的工作目錄",
	MsgReturnedFmt:     "已從 %s 返回管理介面",
	MsgReturnedErrFmt:  "外部指令結束並回傳錯誤：%v",
	MsgClosedLogsFmt:   "已關閉 %s 的即時日誌",
	MsgEditedFmt:       "編輯完成：%s",
	MsgReturnedShell:   "已從目錄終端返回：",
	MsgActionOKFmt:     "%s %s 成功",
	MsgActionFailFmt:   "%s %s 失敗：%v",
	WordStop:           "停止",
	WordRestart:        "重啟",
	StatusRunning:      "運行中",
	StatusIdle:         "閒置",
	StatusStopped:      "已停止",
	StatusFailed:       "異常",
	StatusUnknown:      "未知",
	TabFiles:           "檔案",
	FilesTreeTitle:     "導覽樹",
	FilesListTitleFmt:  "%s (%d 項)",
	FilesColName:       "名稱",
	FilesColSize:       "大小",
	FilesColPerm:       "權限",
	FilesColMod:        "修改時間",
	FilesEmptyDir:      "  (此資料夾為空或無符合項目)",
	FilesShellTitleFmt: "終端會話 (%s)",
	FilesShellRunning:  " [執行中... Ctrl+C 中斷]",
	FilesShellEmpty:    "輸入指令並按 Enter 執行（支援 cd 連動上方目錄、Tab 路徑補全、Up/Down 歷史）",
	FilesKeyFocus:      "切焦點",
	FilesFocusList:     "清單",
	FilesFocusTree:     "導覽樹",
	FilesFocusShell:    "終端",
	FilesKeyOpen:       "開啟/編輯",
	FilesKeyCmd:        "輸指令",
	FilesKeyRename:     "重命名",
	FilesKeyNew:        "新建(n/N)",
	FilesKeyDel:        "刪除",
	FilesKeyCopy:       "複製",
	FilesKeyCut:        "剪下",
	FilesKeyPaste:      "貼上",
	FilesKeyBack:       "進程管理",
	FilesPromptRename:  "重新命名為：",
	FilesPromptNewFile: "新建檔案名稱：",
	FilesPromptNewDir:  "新建資料夾名稱：",
	FilesPromptHint:    "按 [Enter] 確認，[Esc] 取消",
	FilesConfirmDel:    "確認永久刪除？",
	FilesConfirmDelYes: "按 [y] 確認刪除，[n] 或 [Esc] 取消",
	FilesCopiedFmt:     "已複製：%s（按 Ctrl+V 貼上）",
	FilesCutFmt:        "已剪下：%s（按 Ctrl+V 移動）",
	FilesPastedFmt:     "已完成貼上：%s",
	FilesRenamedFmt:    "已重新命名為：%s",
	FilesCreatedFmt:    "已建立：%s",
	FilesDeletedFmt:    "已刪除：%s",
	FilesErrFmt:        "檔案操作失敗：%v",
	FilesClipEmpty:     "剪貼簿是空的（請先 Ctrl+C 複製或 Ctrl+X 剪下）",
	KeyFiles:           "檔案",
}

var msgEN = Messages{
	DemoTag:            "[DEMO]",
	HostCPU:            "CPU",
	HostRAM:            "RAM",
	HostLoad:           "Load",
	HostUp:             "Up",
	DetectedFmt:        "Detected %d/6 managers [d]",
	TabAll:             "all",
	TabPorts:           "ports",
	ColName:            "NAME / COMMAND",
	ColManager:         "MANAGER",
	ColState:           "STATE",
	ColCPU:             "CPU%",
	ColMem:             "MEM",
	ColPorts:           "PORTS",
	Scanning:           "  Scanning /proc and auto-detecting tmux/screen/systemd/forever/pm2/docker...",
	EmptyList:          "  No matching processes or services found. Press [d] to inspect detected managers.",
	NoSelected:         "No item selected",
	MetaPID:            "PID",
	MetaUp:             "Up",
	MetaStatus:         "Status",
	MetaCWD:            "CWD",
	MetaCmd:            "Cmd",
	MetaEdit:           "Edit Target",
	NoPreview:          "(no live preview output)",
	TooSmall:           "Terminal too small for chachanide (min 40x14). Resize or press q to quit.",
	KeyJump:            "Jump",
	KeyEdit:            "Edit",
	KeyLogs:            "Logs",
	KeyShell:           "Shell",
	KeyStop:            "Stop",
	KeyRestart:         "Restart",
	KeyFilter:          "Filter",
	KeySearch:          "Search",
	KeyRefresh:         "Refresh",
	KeyDetect:          "Detect",
	KeyLang:            "Lang",
	KeyHelp:            "Help",
	KeyQuit:            "Quit",
	ConfirmStopTitle:   "Confirm STOP",
	ConfirmStopHint:    "Press [y] to confirm STOP, or [n]/[Esc] to cancel.",
	ConfirmRstTitle:    "Confirm RESTART",
	ConfirmRstHint:     "Press [y] to confirm RESTART, or [n]/[Esc] to cancel.",
	ModalTarget:        "Target",
	ModalCmd:           "Command",
	DiagTitle:          "Auto-Detected Managers on This Host",
	DiagItemsFmt:       "items:%-3d",
	DiagCloseHint:      "Press [Esc] or [d] to close",
	HelpTitle:          "chachanide - Unified Low-Overhead VPS Manager",
	HelpLines: []string{
		"  Up/Down or j/k Move selection",
		"  Tab / Left/Right Switch manager category tab",
		"  /              Live search by name, command, port, or directory",
		"  Enter / a      Attach/Jump into tmux, screen, docker exec, or live logs",
		"  e              Edit script / systemd unit / compose file in $EDITOR",
		"  l              Open fullscreen live logs (tail -f / journalctl -f / docker logs)",
		"  c              Open interactive shell in the process working directory (CWD)",
		"  f / F          Open dual-pane file manager + bottom command box (f uses item CWD)",
		"  s / R          Stop or Restart selected item (asks confirmation first)",
		"  r              Force refresh all providers (including cached forever/pm2)",
		"  d              Show auto-detection diagnostics for all 6 managers",
		"  L              Toggle UI language (Chinese / English)",
		"  q / Ctrl-C     Quit (0 CPU / 0 RAM when closed)",
	},
	HelpCloseHint:      "Press [Esc] or [?] to close",
	MsgCancelled:       "Action cancelled",
	MsgRefreshing:      "Refreshing all detected managers...",
	MsgLangSwitched:    "Switched UI to English (press L for Chinese)",
	MsgStopUnsupported: "Stop not supported for ",
	MsgRstUnsupported:  "Restart not supported for ",
	MsgDemoAttachFmt:   "[DEMO] Would attach/jump into %s (%s)",
	MsgDemoLogsFmt:     "[DEMO] Would open live logs for %s",
	MsgDemoEditFmt:     "[DEMO] Would open $EDITOR on %s",
	MsgDemoNoEditFmt:   "[DEMO] No editable script or config detected for %s",
	MsgDemoShellFmt:    "[DEMO] Would open shell in %s",
	MsgDemoActionFmt:   "[DEMO] Simulated %s on %s (%s)",
	MsgNoAttachHintFmt: "No direct attach for %s; press [c] to open shell in %s",
	MsgNoAttachFmt:     "Attach not available for %s",
	MsgNoLogsFmt:       "No live log stream for %s",
	MsgNoEditFmt:       "No script/config file detected for %s",
	MsgNoCWDFmt:        "Working directory unknown for %s",
	MsgReturnedFmt:     "Returned from %s",
	MsgReturnedErrFmt:  "Returned with error: %v",
	MsgClosedLogsFmt:   "Closed logs for %s",
	MsgEditedFmt:       "Finished editing %s",
	MsgReturnedShell:   "Returned from shell in ",
	MsgActionOKFmt:     "%s %s succeeded",
	MsgActionFailFmt:   "%s %s failed: %v",
	WordStop:           "Stop",
	WordRestart:        "Restart",
	StatusRunning:      "RUNNING",
	StatusIdle:         "IDLE",
	StatusStopped:      "STOPPED",
	StatusFailed:       "FAILED",
	StatusUnknown:      "UNKNOWN",
	TabFiles:           "files",
	FilesTreeTitle:     "Folders",
	FilesListTitleFmt:  "%s (%d items)",
	FilesColName:       "NAME",
	FilesColSize:       "SIZE",
	FilesColPerm:       "PERM",
	FilesColMod:        "MODIFIED",
	FilesEmptyDir:      "  (empty directory or no match)",
	FilesShellTitleFmt: "Terminal Session (%s)",
	FilesShellRunning:  " [running... Ctrl+C to stop]",
	FilesShellEmpty:    "Type command + Enter (supports cd sync, Tab path complete, Up/Down history)",
	FilesKeyFocus:      "Focus",
	FilesFocusList:     "List",
	FilesFocusTree:     "Tree",
	FilesFocusShell:    "Shell",
	FilesKeyOpen:       "Open/Edit",
	FilesKeyCmd:        "Cmd",
	FilesKeyRename:     "Rename",
	FilesKeyNew:        "New(n/N)",
	FilesKeyDel:        "Delete",
	FilesKeyCopy:       "Copy",
	FilesKeyCut:        "Cut",
	FilesKeyPaste:      "Paste",
	FilesKeyBack:       "Processes",
	FilesPromptRename:  "Rename to:",
	FilesPromptNewFile: "New file name:",
	FilesPromptNewDir:  "New folder name:",
	FilesPromptHint:    "Press [Enter] to confirm, [Esc] to cancel",
	FilesConfirmDel:    "Confirm permanent delete?",
	FilesConfirmDelYes: "Press [y] to delete, [n] or [Esc] to cancel",
	FilesCopiedFmt:     "Copied: %s (press Ctrl+V to paste)",
	FilesCutFmt:        "Cut: %s (press Ctrl+V to move)",
	FilesPastedFmt:     "Pasted: %s",
	FilesRenamedFmt:    "Renamed to: %s",
	FilesCreatedFmt:    "Created: %s",
	FilesDeletedFmt:    "Deleted: %s",
	FilesErrFmt:        "File operation failed: %v",
	FilesClipEmpty:     "Clipboard is empty (use Ctrl+C to copy or Ctrl+X to cut first)",
	KeyFiles:           "Files",
}

func getMessages(lang Lang) Messages {
	if lang == LangEN {
		return msgEN
	}
	return msgZH
}

func (m Messages) StatusLabel(st model.Status) string {
	switch st {
	case model.StatusRunning:
		return m.StatusRunning
	case model.StatusSleeping:
		return m.StatusIdle
	case model.StatusStopped:
		return m.StatusStopped
	case model.StatusFailed:
		return m.StatusFailed
	default:
		return m.StatusUnknown
	}
}

func (m Messages) TabLabel(tab string) string {
	switch tab {
	case "all":
		return m.TabAll
	case "files":
		return m.TabFiles
	case string(model.ProviderStandalone):
		return m.TabPorts
	default:
		return tab
	}
}

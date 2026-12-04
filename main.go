package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"chachanide/internal/model"
	"chachanide/internal/provider"
	"chachanide/internal/tui"
)

var version = "0.2.0"

func main() {
	demo := flag.Bool("demo", false, "以內建六大管理器模擬資料啟動演示（Windows/Linux 皆可用）")
	check := flag.Bool("check", false, "自動檢測本機管理器並輸出純文字摘要後立即退出")
	interval := flag.Duration("interval", 2*time.Second, "/proc 指標刷新間隔（例如 2s、5s）")
	langFlag := flag.String("lang", "zh", "介面語言：zh（中文，預設）或 en（English）")
	showVer := flag.Bool("version", false, "顯示版本號並退出")
	flag.Parse()

	if *showVer {
		fmt.Printf("chachanide v%s\n", version)
		return
	}

	lang := tui.ParseLang(*langFlag)
	reg := provider.NewRegistry(*demo)

	if *check {
		runCheckMode(reg, lang)
		return
	}

	app := tui.NewApp(reg, *demo, *interval, lang)
	prog := tea.NewProgram(app, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := prog.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "chachanide error: %v\n", err)
		os.Exit(1)
	}
}

func runCheckMode(reg *provider.Registry, lang tui.Lang) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	items, host, diags := reg.Refresh(ctx, true)

	if lang == tui.LangEN {
		fmt.Printf("chachanide v%s — Host: %s | CPU: %.1f%% | RAM: %s/%s | Load: %.2f\n\n",
			version, host.Hostname, host.CPUPercent,
			model.FormatBytes(host.MemUsedBytes), model.FormatBytes(host.MemTotalByte), host.Load1)
		fmt.Println("Detected Managers:")
	} else {
		fmt.Printf("chachanide v%s — 主機: %s | CPU: %.1f%% | 記憶體: %s/%s | 負載: %.2f\n\n",
			version, host.Hostname, host.CPUPercent,
			model.FormatBytes(host.MemUsedBytes), model.FormatBytes(host.MemTotalByte), host.Load1)
		fmt.Println("自動檢測到的管理器：")
	}

	for _, d := range diags {
		mark := "[--]"
		if d.Available {
			mark = "[OK]"
		}
		if lang == tui.LangEN {
			fmt.Printf("  %s %-9s (%d items)  %s\n", mark, string(d.Type), d.ItemCount, d.Detail)
		} else {
			fmt.Printf("  %s %-9s (%d 項)  %s\n", mark, string(d.Type), d.ItemCount, d.Detail)
		}
	}

	if len(items) == 0 {
		if lang == tui.LangEN {
			fmt.Println("\nNo managed processes or listening services found.")
		} else {
			fmt.Println("\n目前未發現正在運行的受管服務或監聽進程。")
		}
		return
	}

	if lang == tui.LangEN {
		fmt.Printf("\nRunning & Managed Items (%d):\n", len(items))
		fmt.Printf("  %-28s %-15s %-8s %6s %7s  %s\n", "NAME", "MANAGER", "STATE", "CPU%", "MEM", "PORTS")
	} else {
		fmt.Printf("\n目前運行中的項目（共 %d 項）：\n", len(items))
		fmt.Printf("  %-28s %-15s %-8s %6s %7s  %s\n", "NAME", "MANAGER", "STATE", "CPU%", "MEM", "PORTS")
	}
	for _, it := range items {
		ports := "-"
		if len(it.Ports) > 0 {
			ports = strings.Join(it.Ports, ",")
		}
		name := it.Name
		if runes := []rune(name); len(runes) > 28 {
			name = string(runes[:27]) + "…"
		}
		fmt.Printf("  %-28s %-15s %-8s %5.1f%% %7s  %s\n",
			name, it.SubLabel, it.Status, it.CPUPercent, model.FormatBytes(it.MemoryBytes), ports)
	}
}

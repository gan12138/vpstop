package tui

import (
	"github.com/charmbracelet/lipgloss"

	"chachanide/internal/model"
)

var (
	colorPrimary = lipgloss.Color("#7AA2F7")
	colorAccent  = lipgloss.Color("#BB9AF7")
	colorGreen   = lipgloss.Color("#9ECE6A")
	colorYellow  = lipgloss.Color("#E0AF68")
	colorRed     = lipgloss.Color("#F7768E")
	colorCyan    = lipgloss.Color("#7DCFFF")
	colorMuted   = lipgloss.Color("#6B7280")
	colorBorder  = lipgloss.Color("#3B4261")
	colorBgSel   = lipgloss.Color("#283457")
	colorText    = lipgloss.Color("#C0CAF5")

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#1A1B26")).
			Background(colorPrimary).
			Padding(0, 1)

	hostStatStyle = lipgloss.NewStyle().
			Foreground(colorText)

	mutedStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	tabActiveStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#1A1B26")).
			Background(colorAccent).
			Padding(0, 1)

	tabInactiveStyle = lipgloss.NewStyle().
				Foreground(colorText).
				Padding(0, 1)

	headerRowStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorCyan)

	selectedRowStyle = lipgloss.NewStyle().
				Bold(true).
				Background(colorBgSel).
				Foreground(lipgloss.Color("#FFFFFF"))

	panelBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorBorder).
				Padding(0, 1)

	modalBorderStyle = lipgloss.NewStyle().
				Border(lipgloss.DoubleBorder()).
				BorderForeground(colorAccent).
				Padding(1, 2)

	statusMsgStyle = lipgloss.NewStyle().
			Foreground(colorYellow).
			Bold(true)

	helpKeyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorCyan)
)

func statusStyle(st model.Status) lipgloss.Style {
	switch st {
	case model.StatusRunning:
		return lipgloss.NewStyle().Foreground(colorGreen).Bold(true)
	case model.StatusSleeping:
		return lipgloss.NewStyle().Foreground(colorYellow)
	case model.StatusFailed:
		return lipgloss.NewStyle().Foreground(colorRed).Bold(true)
	case model.StatusStopped:
		return lipgloss.NewStyle().Foreground(colorMuted)
	default:
		return lipgloss.NewStyle().Foreground(colorText)
	}
}

func providerBadgeStyle(pt model.ProviderType) lipgloss.Style {
	switch pt {
	case model.ProviderTmux:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#9ECE6A"))
	case model.ProviderScreen:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#73DACA"))
	case model.ProviderSystemd:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#7AA2F7"))
	case model.ProviderForever:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#E0AF68"))
	case model.ProviderPM2:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#BB9AF7"))
	case model.ProviderDocker:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#2AC3DE"))
	default:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#F7768E"))
	}
}

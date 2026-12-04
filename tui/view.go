package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func (m Model) View() string {
	if m.err != nil {
		return ErrorStyle.Render(fmt.Sprintf("Error: %v\n\nPress q to quit", m.err))
	}

	var b strings.Builder

	b.WriteString(AppTitleStyle.Render("SOLO.ro CLI"))
	b.WriteString("\n\n")

	tabs := m.renderTabs()
	quit := SummaryLabelStyle.Render(quitLabel)
	if gap := m.width - lipgloss.Width(tabs) - lipgloss.Width(quit) - 1; gap > 0 {
		tabs += strings.Repeat(" ", gap) + quit
	}
	b.WriteString(tabs)
	b.WriteString("\n\n")

	if m.loading {
		b.WriteString(m.spinner.View())
		b.WriteString(LoadingStyle.Render(" Loading..."))
		b.WriteString("\n")
	} else {
		switch {
		case m.detailOpen && m.isListTab():
			b.WriteString(m.renderDetail())
		case m.activeTab == TabDashboard:
			b.WriteString(m.renderDashboard())
		case m.activeTab == TabRevenues:
			b.WriteString(m.renderRevenues())
		case m.activeTab == TabExpenses:
			b.WriteString(m.renderExpenses())
		case m.activeTab == TabQueue:
			b.WriteString(m.renderQueue())
		case m.activeTab == TabEFactura:
			b.WriteString(m.renderEFactura())
		case m.activeTab == TabTaxes:
			b.WriteString(m.renderTaxesViewport())
		case m.activeTab == TabChart:
			b.WriteString(m.renderChart())
		}
	}

	helpText := "←/→ tabs • ↑/↓ navigate • enter details • / search • r refresh • q quit"
	switch {
	case m.detailOpen && m.isListTab():
		helpText = "↑/↓ browse items • enter/esc close • q quit"
	case m.searching:
		helpText = "type to filter live • enter done • esc clear"
	case m.activeTab == TabQueue:
		helpText = "←/→ tabs • ↑/↓ navigate • enter details • / search • d delete • r refresh • q quit"
	case m.activeTab == TabDashboard, m.activeTab == TabChart:
		helpText = "←/→ tabs • [ and ] switch year • r refresh • q quit"
	case m.activeTab == TabTaxes:
		helpText = "←/→ tabs • ↑/↓ scroll • [ and ] switch year • r refresh • q quit"
	}
	if m.debugMouse && m.lastMouse != "" {
		helpText = m.lastMouse
	}
	help := HelpStyle.Render(helpText)
	if m.confirmDelete != nil {
		help = HelpStyle.Foreground(warningColor).Render(m.deletePrompt())
	} else if m.notice != "" {
		help = HelpStyle.Foreground(warningColor).Render(truncate(m.notice, max(4, m.width-1)))
	}

	content := b.String()
	if m.height > 0 {
		padding := m.height - lipgloss.Height(content) - lipgloss.Height(help) + 1
		if padding < 1 {
			padding = 1
		}
		content += strings.Repeat("\n", padding)
	} else {
		content += "\n\n"
	}

	return content + help
}

func (m Model) deletePrompt() string {
	name := m.confirmDelete.Name()
	const frame = "Delete ? y/n"
	if avail := m.width - len(frame) - 1; m.width > 0 && avail >= 4 {
		name = truncate(name, avail)
	}
	return fmt.Sprintf("Delete %s? y/n", name)
}

var tabOrder = []Tab{TabDashboard, TabRevenues, TabExpenses, TabEFactura, TabQueue, TabTaxes, TabChart}

func (m Model) renderTabs() string {
	var parts []string

	for _, tab := range tabOrder {
		if tab == m.activeTab {
			parts = append(parts, ActiveTabStyle.Render(tab.String()))
		} else {
			parts = append(parts, InactiveTabStyle.Render(tab.String()))
		}
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-3]) + "..."
}

func padTruncate(s string, width int) string {
	r := []rune(s)
	if len(r) > width {
		return truncate(s, width)
	}
	return s + strings.Repeat(" ", width-len(r))
}

const marqueeHoldTicks = 4

func marquee(s string, width, offset int) string {
	r := []rune(s)
	if len(r) <= width {
		return padTruncate(s, width)
	}
	offset -= marqueeHoldTicks
	if offset < 0 {
		offset = 0
	}
	r = append(r, []rune("   ")...)
	start := offset % len(r)
	out := make([]rune, 0, width)
	for i := 0; i < width; i++ {
		out = append(out, r[(start+i)%len(r)])
	}
	return string(out)
}

func (m Model) cell(s string, width int, focused bool) string {
	if focused {
		return marquee(s, width, m.marqueeOffset)
	}
	return padTruncate(s, width)
}

func (m Model) tabViewportSize() int {
	size := m.viewportSize - m.rejectedBlockHeight()
	if size < 1 {
		return 1
	}
	return size
}

func (m Model) renderList(total int, header string, row func(i int) string) string {
	var b strings.Builder
	size := m.tabViewportSize()

	_, available, more := m.listCounts(m.activeTab)
	showing := fmt.Sprintf("Showing %d-%d of %d", m.viewportOffset+1, min(m.viewportOffset+size, total), available)
	if more && available == total {
		showing += "+"
	}
	b.WriteString(m.searchAndShowingLine(showing))
	b.WriteString("\n\n")

	b.WriteString(TableHeaderStyle.Render(header))
	b.WriteString("\n")

	endIdx := min(m.viewportOffset+size, total)
	for i := m.viewportOffset; i < endIdx; i++ {
		if i == m.cursor {
			b.WriteString(TableSelectedStyle.Render(row(i)))
		} else {
			b.WriteString(TableRowStyle.Render(row(i)))
		}
		b.WriteString("\n")
	}

	return strings.TrimSuffix(b.String(), "\n")
}

func (m Model) renderSearchBar() string {
	label := SummaryLabelStyle.Render("Search: ")
	switch {
	case m.searching:
		return label + TableRowStyle.Render(m.searchInput+"█")
	case m.searchQuery != "":
		return label + TableRowStyle.Render(m.searchQuery) + SummaryLabelStyle.Render("  (esc to clear)")
	default:
		return label + SummaryLabelStyle.Render("press / or click here to filter")
	}
}

func (m Model) searchAndShowingLine(showing string) string {
	search := m.renderSearchBar()
	gap := m.width - lipgloss.Width(search) - len(showing) - 1
	if gap < 2 {
		return search
	}
	return search + strings.Repeat(" ", gap) + SummaryLabelStyle.Render(showing)
}

func (m Model) emptyList(message string) string {
	return m.renderSearchBar() + "\n\n" + message
}

const quitLabel = "QUIT"

func (m Model) bodyHeight() int {
	h := m.height - 6
	if h < 5 {
		h = 5
	}
	return h
}

func (m Model) fillWidth(used, minWidth int) int {
	avail := m.width - used - 1
	if avail < minWidth {
		return minWidth
	}
	return avail
}

func WarningStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color("#F59E0B"))
}

func InfoStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color("#3B82F6"))
}

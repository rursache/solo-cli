package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"solo-cli/client"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestTabsRenderWithinWidth(t *testing.T) {
	const width, height = 120, 40

	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	m = updated.(Model)

	for tab := TabDashboard; tab < tabCount; tab++ {
		m.activeTab = tab
		t.Run(tab.String(), func(t *testing.T) {
			view := m.View()
			if view == "" {
				t.Fatal("empty view")
			}
			for _, line := range strings.Split(view, "\n") {
				if w := lipgloss.Width(line); w > width {
					t.Errorf("line exceeds width %d (got %d): %q", width, w, line)
				}
			}
		})
	}
}

func TestTableRowsFillWidth(t *testing.T) {
	const width = 100

	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: 40})
	m = updated.(Model)

	for _, tab := range []Tab{TabRevenues, TabExpenses, TabEFactura, TabQueue} {
		m.activeTab = tab
		t.Run(tab.String(), func(t *testing.T) {
			view := m.View()
			maxW := 0
			for _, line := range strings.Split(view, "\n") {
				if w := lipgloss.Width(line); w > maxW {
					maxW = w
				}
			}
			if maxW < width-1 {
				t.Errorf("widest line is %d, want %d (fill column not stretching)", maxW, width-1)
			}
		})
	}
}

func TestViewportAdaptsToHeight(t *testing.T) {
	for _, height := range []int{28, 35, 50} {
		m := NewDemoModel()
		updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: height})
		m = updated.(Model)

		want := height - 10
		if want < 3 {
			want = 3
		}
		if m.viewportSize != want {
			t.Errorf("height %d: viewportSize = %d, want %d", height, m.viewportSize, want)
		}

		for tab := TabDashboard; tab < tabCount; tab++ {
			m.activeTab = tab
			view := m.View()
			lines := strings.Split(view, "\n")
			if len(lines) > height {
				t.Errorf("height %d, tab %s: view has %d lines, must fit %d", height, tab, len(lines), height)
			}
			if last := lines[len(lines)-1]; !strings.Contains(last, "quit") {
				t.Errorf("height %d, tab %s: last line is not the help bar: %q", height, tab, last)
			}
			if len(lines) != height {
				t.Errorf("height %d, tab %s: view has %d lines, help not pinned to bottom", height, tab, len(lines))
			}
		}
	}
}

func TestExpensesViewportShrinksForRejected(t *testing.T) {
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(Model)

	m.activeTab = TabExpenses
	if m.rejected == nil || len(m.rejected.Items) == 0 {
		t.Skip("demo data has no rejected expenses")
	}
	want := m.viewportSize - len(m.rejected.Items) - 2
	if got := m.tabViewportSize(); got != want {
		t.Errorf("tabViewportSize = %d, want %d", got, want)
	}
}

func TestTaxesViewportUsesFullHeight(t *testing.T) {
	const height = 24

	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: height})
	m = updated.(Model)
	m.activeTab = TabTaxes

	lines := strings.Split(m.View(), "\n")
	hintIdx := -1
	for i, line := range lines {
		if strings.Contains(line, "scroll to see more") {
			hintIdx = i
		}
	}
	if hintIdx == -1 {
		t.Fatal("taxes content not scrollable at height 24, cannot verify gap")
	}
	if gap := len(lines) - 1 - hintIdx; gap > 3 {
		t.Errorf("%d rows between scroll hint and help bar, want at most 3 (dead space)", gap)
	}
}

func keyMsg(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestYearSwitcher(t *testing.T) {
	m := NewDemoModel()
	m.demoMode = false
	m.year, m.maxYear = 2026, 2026
	m.activeTab = TabDashboard

	updated, cmd := m.Update(keyMsg("["))
	m = updated.(Model)
	if m.year != 2025 {
		t.Errorf("year after [ = %d, want 2025", m.year)
	}
	if cmd == nil {
		t.Error("[ must trigger a summary refetch")
	}

	updated, cmd = m.Update(keyMsg("]"))
	m = updated.(Model)
	if m.year != 2026 {
		t.Errorf("year after ] = %d, want 2026", m.year)
	}

	updated, cmd = m.Update(keyMsg("]"))
	m = updated.(Model)
	if m.year != 2026 || cmd != nil {
		t.Errorf("year went past maxYear: %d (cmd %v)", m.year, cmd)
	}

	m.activeTab = TabRevenues
	updated, cmd = m.Update(keyMsg("["))
	m = updated.(Model)
	if m.year != 2026 || cmd != nil {
		t.Errorf("year switch must be ignored on list tabs: %d", m.year)
	}

	m.activeTab = TabDashboard
	m.demoMode = true
	updated, _ = m.Update(keyMsg("["))
	m = updated.(Model)
	if m.year != 2026 {
		t.Errorf("year switch must be ignored in demo mode: %d", m.year)
	}
}

func TestClickableYears(t *testing.T) {
	m := NewDemoModel()
	m.demoMode = false
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = updated.(Model)
	m.activeTab = TabDashboard
	m.year, m.maxYear = 2026, 2026
	m.summary.Year = 2026

	view := m.View()
	for _, yr := range []string{"2026", "2025", "2024", "2023"} {
		if !strings.Contains(view, yr) {
			t.Fatalf("year row missing %s", yr)
		}
	}

	lines := strings.Split(view, "\n")
	clickX, clickY := -1, -1
	for i, line := range lines {
		plain := stripANSI(line)
		if strings.Contains(plain, "Year:") {
			idx := strings.Index(plain, "2024")
			clickX = len([]rune(plain[:idx])) + 1
			clickY = i
			break
		}
	}
	if clickY == -1 {
		t.Fatal("year row not found in view")
	}

	updated, cmd := m.Update(tea.MouseMsg{X: clickX, Y: clickY, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m = updated.(Model)
	if m.year != 2024 {
		t.Fatalf("year after click = %d, want 2024", m.year)
	}
	if cmd == nil {
		t.Fatal("year click must refetch the summary")
	}

	m.summary.Year = 2024
	updated, cmd = m.Update(tea.MouseMsg{X: clickX, Y: clickY, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m = updated.(Model)
	if m.year != 2024 || cmd != nil {
		t.Error("clicking the selected year must be a no-op")
	}
}

func TestYearSwitcherFullFlow(t *testing.T) {
	m := NewDemoModel()
	m.demoMode = false
	m.activeTab = TabDashboard
	m.year, m.maxYear = 0, 0

	updated, _ := m.Update(summaryMsg(&client.Summary{Year: 2026, TotalRevenues: 1000}))
	m = updated.(Model)

	updated, cmd := m.Update(keyMsg("["))
	m = updated.(Model)
	if m.year != 2025 || cmd == nil {
		t.Fatalf("[ after first summary: year %d, cmd %v", m.year, cmd)
	}

	updated, _ = m.Update(summaryMsg(&client.Summary{Year: 2025}))
	m = updated.(Model)
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = updated.(Model)
	if view := m.View(); !strings.Contains(view, "0.00") {
		t.Error("no-data year must render zero totals")
	}
}

func stripANSI(s string) string {
	var out []rune
	inEscape := false
	for _, r := range s {
		switch {
		case r == '\x1b':
			inEscape = true
		case inEscape && (r == 'm'):
			inEscape = false
		case !inEscape:
			out = append(out, r)
		}
	}
	return string(out)
}

func TestSummarySetsYearBounds(t *testing.T) {
	m := NewDemoModel()
	m.summary = nil
	m.year, m.maxYear = 0, 0

	updated, _ := m.Update(summaryMsg(&client.Summary{Year: 2026, TotalRevenues: 1000}))
	m = updated.(Model)
	if m.year != 2026 || m.maxYear != 2026 {
		t.Fatalf("after first summary: year %d maxYear %d, want 2026/2026", m.year, m.maxYear)
	}

	m.year = 2024
	updated, _ = m.Update(summaryMsg(&client.Summary{Year: 2024, TotalRevenues: 500}))
	m = updated.(Model)
	if m.year != 2024 || m.maxYear != 2026 {
		t.Errorf("after year switch: year %d maxYear %d, want 2024/2026", m.year, m.maxYear)
	}

	updated, _ = m.Update(summaryMsg(&client.Summary{Year: 2025, TotalRevenues: 777}))
	m = updated.(Model)
	if m.summary.Year != 2024 {
		t.Errorf("stale summary for %d replaced the selected year 2024", m.summary.Year)
	}
}

func TestSearchSpaceKey(t *testing.T) {
	m := NewDemoModel()
	m.demoMode = false
	m.activeTab = TabRevenues

	updated, _ := m.Update(keyMsg("/"))
	m = updated.(Model)
	updated, _ = m.Update(keyMsg("a"))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	m = updated.(Model)
	updated, _ = m.Update(keyMsg("b"))
	m = updated.(Model)

	if m.searchInput != "a b" {
		t.Errorf("searchInput = %q, want %q (space typed once)", m.searchInput, "a b")
	}
}

func TestListPaging(t *testing.T) {
	m := NewDemoModel()
	m.demoMode = false
	m.activeTab = TabRevenues
	m.rejectedRevenues = nil
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 18})
	m = updated.(Model)

	total := 50
	m.revenues.Items = m.revenues.Items[:1]
	for len(m.revenues.Items) < 20 {
		m.revenues.Items = append(m.revenues.Items, m.revenues.Items[0])
	}
	m.revenues.TotalResults = &total

	view := m.View()
	if !strings.Contains(view, "of 50") {
		t.Error("status line does not show the server-reported total")
	}
	for _, line := range strings.Split(view, "\n") {
		plain := stripANSI(line)
		if strings.Contains(plain, "Search:") {
			if !strings.Contains(plain, "of 50") {
				t.Error("search bar and result counter are not on the same line")
			}
			break
		}
	}

	updated, cmd := m.Update(keyMsg("j"))
	m = updated.(Model)
	if cmd != nil {
		t.Fatal("fetch triggered too early")
	}

	m.cursor = 11
	updated, cmd = m.Update(keyMsg("j"))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("no next-page fetch near the end of loaded items")
	}
	if !m.fetchingMore {
		t.Fatal("fetchingMore not set")
	}

	updated, cmd = m.Update(keyMsg("k"))
	m = updated.(Model)
	updated, cmd = m.Update(keyMsg("j"))
	m = updated.(Model)
	if cmd != nil {
		t.Error("duplicate page fetch while one is in flight")
	}

	page := &client.RevenueListResponse{
		Items:        []client.Revenue{{SerialCode: "STALE", ClientName: "Old Search"}},
		TotalResults: &total,
	}
	updated, _ = m.Update(revenuesPageMsg{resp: page, gen: m.listGen - 1})
	m = updated.(Model)
	if len(m.revenues.Items) != 20 {
		t.Errorf("stale page was appended: %d items", len(m.revenues.Items))
	}

	page = &client.RevenueListResponse{
		Items:        []client.Revenue{{SerialCode: "PAGE-2", ClientName: "Second Page"}},
		TotalResults: &total,
	}
	updated, _ = m.Update(revenuesPageMsg{resp: page, gen: m.listGen})
	m = updated.(Model)
	if len(m.revenues.Items) != 21 {
		t.Errorf("items after page = %d, want 21 (appended)", len(m.revenues.Items))
	}
	if m.fetchingMore {
		t.Error("fetchingMore not cleared after the page arrived")
	}
	if m.revenues.Items[20].SerialCode != "PAGE-2" {
		t.Errorf("page items not appended at the end: %+v", m.revenues.Items[20])
	}

	m.fetchingMore = true
	gen := m.listGen
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(Model)
	if m.fetchingMore {
		t.Error("fetchingMore must reset on tab switch")
	}
	if m.listGen == gen {
		t.Error("tab switch must bump the list generation")
	}
}

func TestSearchFlow(t *testing.T) {
	m := NewDemoModel()
	m.demoMode = false
	m.activeTab = TabRevenues

	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(Model)
	if view := m.View(); !strings.Contains(view, "Search: ") {
		t.Fatal("search bar not visible when idle")
	}

	updated, _ = m.Update(keyMsg("/"))
	m = updated.(Model)
	if !m.searching {
		t.Fatal("/ must enter search mode")
	}

	for _, ch := range []string{"a", "q", "h"} {
		updated, cmd := m.Update(keyMsg(ch))
		m = updated.(Model)
		if cmd == nil {
			t.Fatalf("typing %q must schedule a debounce tick", ch)
		}
	}
	if m.searchInput != "aqh" {
		t.Fatalf("searchInput = %q, want aqh", m.searchInput)
	}
	if m.activeTab != TabRevenues {
		t.Fatal("typing h in search mode must not switch tabs")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	m = updated.(Model)
	if m.searchInput != "aq" {
		t.Errorf("after backspace: %q, want aq", m.searchInput)
	}
	if view := m.View(); !strings.Contains(view, "aq█") {
		t.Error("search input not rendered")
	}

	updated, cmd := m.Update(searchDebounceMsg{seq: m.searchSeq - 1})
	m = updated.(Model)
	if m.searchQuery != "" || cmd != nil {
		t.Fatalf("stale debounce applied: query %q", m.searchQuery)
	}

	updated, cmd = m.Update(searchDebounceMsg{seq: m.searchSeq})
	m = updated.(Model)
	if m.searchQuery != "aq" || !m.searching {
		t.Fatalf("live apply failed: query %q searching %v", m.searchQuery, m.searching)
	}
	if cmd == nil {
		t.Fatal("live apply must refetch the active list")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.searching || m.searchQuery != "aq" {
		t.Fatalf("after enter: searching=%v query=%q", m.searching, m.searchQuery)
	}
	if view := m.View(); !strings.Contains(view, "esc to clear") {
		t.Error("applied filter not shown in the search bar")
	}

	updated, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.searchQuery != "" || cmd == nil {
		t.Errorf("esc must clear the filter and refetch (query %q)", m.searchQuery)
	}

	updated, _ = m.Update(keyMsg("/"))
	m = updated.(Model)
	updated, _ = m.Update(keyMsg("x"))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(Model)
	if m.searchQuery != "" {
		t.Errorf("tab switch must clear the search query, got %q", m.searchQuery)
	}
}

func TestQuitButton(t *testing.T) {
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(Model)

	lines := strings.Split(m.View(), "\n")
	if strings.Contains(lines[0], "quit") {
		t.Fatal("quit button must not be on the top row (overlay titlebars eat clicks there)")
	}
	if !strings.Contains(lines[tabsRowY], quitLabel) {
		t.Fatal("quit button not on the tabs row")
	}

	_, cmd := m.Update(tea.MouseMsg{X: 95, Y: tabsRowY, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if cmd == nil {
		t.Fatal("clicking the quit button must return a command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("quit button click must produce tea.QuitMsg")
	}

	updated, cmd = m.Update(tea.MouseMsg{X: 16, Y: tabsRowY, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m = updated.(Model)
	if cmd != nil {
		t.Error("clicking a tab must not quit")
	}
	if m.activeTab != TabRevenues {
		t.Errorf("tab click on the shared row broken, activeTab %s", m.activeTab)
	}
}

func TestSearchBarClick(t *testing.T) {
	m := NewDemoModel()
	m.demoMode = false
	m.activeTab = TabRevenues
	m.searchQuery = "apple"
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(Model)

	updated, _ = m.Update(tea.MouseMsg{X: 10, Y: searchBarRowY + m.listChromeShift(), Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m = updated.(Model)
	if !m.searching {
		t.Fatal("clicking the search bar must focus it")
	}
	if m.searchInput != "apple" {
		t.Errorf("searchInput = %q, want prefilled apple", m.searchInput)
	}
}

func TestDashboardShowsCompanyDetails(t *testing.T) {
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = updated.(Model)
	m.activeTab = TabDashboard

	view := m.View()
	demoNet := m.summary.TotalRevenues - m.summary.TotalDeductibleExpenses
	for _, want := range []string{
		"Str. Tehnologiei 42",
		"CAEN principal: 6201",
		"CAEN secundare: 6202, 6311",
		"Net Income:",
		fmt.Sprintf("%.2f", demoNet),
	} {
		if !strings.Contains(view, want) {
			t.Errorf("dashboard missing %q", want)
		}
	}
}

func TestDetailModal(t *testing.T) {
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(Model)
	m.activeTab = TabRevenues

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if !m.detailOpen {
		t.Fatal("enter must open the detail modal")
	}

	view := m.View()
	first := m.revenues.Items[0]
	if !strings.Contains(view, first.SerialCode) || !strings.Contains(view, first.ClientName) {
		t.Errorf("modal missing fields of the selected row")
	}
	if !strings.Contains(view, "Issued:") || !strings.Contains(view, "Paid:") {
		t.Error("modal missing field labels")
	}

	lines := strings.Split(view, "\n")
	if len(lines) != 30 {
		t.Errorf("modal view has %d lines, want 30", len(lines))
	}

	updated, _ = m.Update(keyMsg("j"))
	m = updated.(Model)
	if !m.detailOpen {
		t.Fatal("browsing must keep the modal open")
	}
	if view := m.View(); !strings.Contains(view, m.revenues.Items[1].SerialCode) {
		t.Error("modal did not follow the cursor")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.detailOpen {
		t.Fatal("esc must close the modal")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	updated, _ = m.Update(tea.MouseMsg{X: 50, Y: 15, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m = updated.(Model)
	if m.detailOpen {
		t.Error("click must close the modal")
	}

	m.activeTab = TabDashboard
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.detailOpen {
		t.Error("enter on the dashboard must not open a modal")
	}
}

func TestChartTab(t *testing.T) {
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(Model)
	m.activeTab = TabChart

	view := m.View()
	if !strings.Contains(view, "Monthly Revenues") {
		t.Fatal("chart title missing")
	}
	for _, label := range []string{"Ian", "Feb", "Dec"} {
		if !strings.Contains(view, label) {
			t.Errorf("month row %s missing", label)
		}
	}
	if !strings.Contains(view, "█") {
		t.Error("no bars rendered for months with revenue")
	}
	if !strings.Contains(view, "Total: ") {
		t.Error("total line missing")
	}

	year := m.summary.Year
	m.revenues.Items = m.revenues.Items[:0]
	local := client.LocalAmount{Total: 5000}
	m.revenues.Items = append(m.revenues.Items,
		client.Revenue{IssueDate: fmt.Sprintf("%d-03-10T00:00:00+02:00", year), Total: 1000, InvoiceLocalAmount: &local},
		client.Revenue{IssueDate: fmt.Sprintf("%d-03-20", year), Total: 200},
		client.Revenue{IssueDate: fmt.Sprintf("%d-03-20", year-1), Total: 99999},
	)
	months := m.monthlyRevenues(year)
	if months[2] != 5200 {
		t.Errorf("March total = %.2f, want 5200 (local RON amount + plain total)", months[2])
	}
	for i, v := range months {
		if i != 2 && v != 0 {
			t.Errorf("month %d has %f, want 0", i+1, v)
		}
	}

	m.year = year - 5
	if view := m.View(); !strings.Contains(view, fmt.Sprintf("No invoices issued in %d", year-5)) {
		t.Error("empty year notice missing")
	}
}

func TestDashboardCAENMarquees(t *testing.T) {
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 50, Height: 40})
	m = updated.(Model)
	m.activeTab = TabDashboard

	before := m.View()
	if !strings.Contains(before, "CAEN principal: 6201") {
		t.Fatal("principal line not at start position before the hold ends")
	}

	m.marqueeOffset = marqueeHoldTicks + 10
	after := m.View()
	if strings.Contains(after, "CAEN principal: 6201") {
		t.Error("principal value did not slide after the marquee hold")
	}
	if !strings.Contains(after, "CAEN principal: ") {
		t.Error("the CAEN principal label must not scroll away")
	}
}

func TestFullViewportStaysWithinHeight(t *testing.T) {
	const height = 30

	m := NewDemoModel()
	for len(m.revenues.Items) < 100 {
		m.revenues.Items = append(m.revenues.Items, m.revenues.Items...)
	}
	for len(m.expenses.Items) < 100 {
		m.expenses.Items = append(m.expenses.Items, m.expenses.Items...)
	}
	for len(m.efactura.Items) < 100 {
		m.efactura.Items = append(m.efactura.Items, m.efactura.Items...)
	}
	for len(m.queue.Items) < 100 {
		m.queue.Items = append(m.queue.Items, m.queue.Items...)
	}

	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: height})
	m = updated.(Model)

	for _, tab := range []Tab{TabRevenues, TabExpenses, TabEFactura, TabQueue} {
		m.activeTab = tab
		lines := strings.Split(m.View(), "\n")
		if len(lines) != height {
			t.Errorf("tab %s: view has %d lines, want exactly %d", tab, len(lines), height)
		}
		if !strings.Contains(lines[0], "SOLO.ro CLI") {
			t.Errorf("tab %s: title missing from first line: %q", tab, lines[0])
		}
		if !strings.Contains(lines[len(lines)-1], "quit") {
			t.Errorf("tab %s: help bar missing from last line", tab)
		}
	}
}

func TestMouseNavigation(t *testing.T) {
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = updated.(Model)

	x := 0
	for _, tab := range tabOrder {
		w := lipgloss.Width(InactiveTabStyle.Render(tab.String()))
		if tab == m.activeTab {
			w = lipgloss.Width(ActiveTabStyle.Render(tab.String()))
		}
		if tab == TabExpenses {
			break
		}
		x += w
	}
	updated, _ = m.Update(tea.MouseMsg{X: x + 2, Y: tabsRowY, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m = updated.(Model)
	if m.activeTab != TabExpenses {
		t.Fatalf("activeTab = %s, want Expenses after tab click", m.activeTab)
	}

	rowStart := listRowsStartY
	if m.rejected != nil && len(m.rejected.Items) > 0 {
		rowStart += len(m.rejected.Items) + 2
	}
	updated, _ = m.Update(tea.MouseMsg{X: 5, Y: rowStart + 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m = updated.(Model)
	if m.cursor != 2 {
		t.Errorf("cursor = %d, want 2 after row click", m.cursor)
	}

	updated, _ = m.Update(tea.MouseMsg{X: 5, Y: 39, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m = updated.(Model)
	if m.cursor != 2 {
		t.Errorf("cursor = %d, want unchanged 2 after dead-space click", m.cursor)
	}

	updated, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	m = updated.(Model)
	if m.cursor != 3 {
		t.Errorf("cursor = %d, want 3 after wheel down", m.cursor)
	}
	updated, _ = m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelUp})
	m = updated.(Model)
	if m.cursor != 2 {
		t.Errorf("cursor = %d, want 2 after wheel up", m.cursor)
	}
}

func TestMarquee(t *testing.T) {
	if got := marquee("abc", 5, 99); got != "abc  " {
		t.Errorf("fitting string = %q, want padded", got)
	}

	long := "abcdefghij"
	if got := marquee(long, 6, 0); got != "abcdef" {
		t.Errorf("offset 0 = %q, want %q", got, "abcdef")
	}
	if got := marquee(long, 6, marqueeHoldTicks); got != "abcdef" {
		t.Errorf("offset at hold end = %q, want still %q", got, "abcdef")
	}
	if got := marquee(long, 6, marqueeHoldTicks+1); got != "bcdefg" {
		t.Errorf("first slide = %q, want %q", got, "bcdefg")
	}
	if got := marquee(long, 6, marqueeHoldTicks+13); got != "abcdef" {
		t.Errorf("full cycle = %q, want %q", got, "abcdef")
	}
	for off := 0; off < 30; off++ {
		if w := len([]rune(marquee(long, 6, off))); w != 6 {
			t.Fatalf("offset %d: width %d, want 6", off, w)
		}
	}
}

func TestPadTruncate(t *testing.T) {
	if got := padTruncate("abc", 6); got != "abc   " {
		t.Errorf("pad: %q", got)
	}
	if got := padTruncate("abcdefghij", 6); got != "abc..." {
		t.Errorf("truncate: %q", got)
	}
	if got := padTruncate("PLĂMĂDEALĂ", 12); lipgloss.Width(got) != 12 {
		t.Errorf("diacritics width = %d, want 12 (%q)", lipgloss.Width(got), got)
	}
}

func TestDemoRefreshAndDeleteDoNotPanic(t *testing.T) {
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m = updated.(Model)

	updated, cmd := m.Update(keyMsg("r"))
	m = updated.(Model)
	if cmd != nil {
		t.Fatal("r in demo mode must be a no-op")
	}
	if m.loading {
		t.Fatal("r in demo mode must not show the loading state")
	}

	m.activeTab = TabQueue
	m.cursor = len(m.queue.Items) - 1
	last := m.queue.Items[m.cursor]
	before := len(m.queue.Items)

	m = deleteQueued(t, m)
	if len(m.queue.Items) != before-1 {
		t.Fatalf("queue has %d items after delete, want %d", len(m.queue.Items), before-1)
	}
	for _, q := range m.queue.Items {
		if q.DocumentUniqueCode == last.DocumentUniqueCode {
			t.Fatalf("deleted document %s still in the queue", last.DocumentUniqueCode)
		}
	}
	if *m.queue.TotalResults != before-1 {
		t.Errorf("TotalResults = %d, want %d", *m.queue.TotalResults, before-1)
	}
	if m.cursor != len(m.queue.Items)-1 {
		t.Errorf("cursor = %d, want clamped to %d", m.cursor, len(m.queue.Items)-1)
	}
	if m.loading {
		t.Error("loading must clear after a demo delete")
	}
	if view := m.View(); strings.Contains(view, last.Name()) {
		t.Error("deleted document still rendered")
	}
}

func deleteQueued(t *testing.T, m Model) Model {
	t.Helper()
	updated, cmd := m.Update(keyMsg("d"))
	m = updated.(Model)
	if cmd != nil || m.confirmDelete == nil {
		t.Fatal("d on the queue must ask for confirmation first")
	}
	updated, cmd = m.Update(keyMsg("y"))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("y must return the delete command")
	}
	updated, cmd = m.Update(cmd())
	m = updated.(Model)
	if cmd != nil {
		t.Fatal("demo delete must not refetch the queue")
	}
	return m
}

func TestQueueDeleteConfirmation(t *testing.T) {
	const height = 30
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: height})
	m = updated.(Model)
	m.activeTab = TabQueue
	m.cursor = 1
	target := m.queue.Items[1]
	before := len(m.queue.Items)

	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	m = updated.(Model)
	if cmd != nil || m.confirmDelete != nil {
		t.Fatal("backspace must not start a delete")
	}

	updated, cmd = m.Update(keyMsg("d"))
	m = updated.(Model)
	if cmd != nil {
		t.Fatal("d must not delete before confirmation")
	}
	lines := strings.Split(m.View(), "\n")
	if len(lines) != height {
		t.Errorf("view has %d lines while confirming, want %d", len(lines), height)
	}
	want := "Delete " + target.Name() + "? y/n"
	if last := stripANSI(lines[len(lines)-1]); last != want {
		t.Errorf("help row = %q, want %q", last, want)
	}

	for _, k := range []tea.KeyMsg{keyMsg("n"), keyMsg("q"), {Type: tea.KeyEsc}, keyMsg("d")} {
		if m.confirmDelete == nil {
			updated, _ = m.Update(keyMsg("d"))
			m = updated.(Model)
		}
		updated, cmd = m.Update(k)
		m = updated.(Model)
		if cmd != nil || m.confirmDelete != nil {
			t.Errorf("key %q must cancel without a command", k.String())
		}
		if len(m.queue.Items) != before {
			t.Fatalf("key %q deleted a document", k.String())
		}
	}
	if view := m.View(); strings.Contains(view, "? y/n") {
		t.Error("prompt still shown after cancel")
	}

	updated, _ = m.Update(keyMsg("d"))
	m = updated.(Model)
	updated, _ = m.Update(tea.MouseMsg{X: 5, Y: listRowsStartY, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m = updated.(Model)
	if m.confirmDelete != nil || m.cursor != 1 {
		t.Errorf("click must only cancel the prompt (confirm %v, cursor %d)", m.confirmDelete, m.cursor)
	}

	m = deleteQueued(t, m)
	if len(m.queue.Items) != before-1 {
		t.Fatalf("queue has %d items after y, want %d", len(m.queue.Items), before-1)
	}
	for _, q := range m.queue.Items {
		if q.DocumentUniqueCode == target.DocumentUniqueCode {
			t.Errorf("confirmed document %s not deleted", target.DocumentUniqueCode)
		}
	}

	updated, _ = m.Update(tea.WindowSizeMsg{Width: 30, Height: height})
	m = updated.(Model)
	updated, _ = m.Update(keyMsg("d"))
	m = updated.(Model)
	lines = strings.Split(m.View(), "\n")
	if w := lipgloss.Width(lines[len(lines)-1]); w > 30 {
		t.Errorf("prompt is %d wide, must fit 30", w)
	}
}

func TestRejectedWarningBlocks(t *testing.T) {
	const height = 30
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: height})
	m = updated.(Model)

	for _, tc := range []struct {
		tab     Tab
		heading string
		count   int
	}{
		{TabRevenues, "rejected revenue document(s)", len(m.rejectedRevenues.Items)},
		{TabExpenses, "rejected expense document(s)", len(m.rejected.Items)},
	} {
		t.Run(tc.tab.String(), func(t *testing.T) {
			m := m
			m.activeTab = tc.tab
			shift := tc.count + 2
			if m.listChromeShift() != shift {
				t.Fatalf("listChromeShift = %d, want %d", m.listChromeShift(), shift)
			}
			if got := m.tabViewportSize(); got != m.viewportSize-shift {
				t.Errorf("tabViewportSize = %d, want %d", got, m.viewportSize-shift)
			}

			lines := strings.Split(m.View(), "\n")
			if len(lines) != height {
				t.Fatalf("view has %d lines, want %d", len(lines), height)
			}
			if !strings.Contains(lines[searchBarRowY], tc.heading) {
				t.Errorf("warning heading not on the first body row: %q", lines[searchBarRowY])
			}
			if !strings.Contains(lines[searchBarRowY+shift], "Search:") {
				t.Errorf("search bar not shifted by the block: %q", lines[searchBarRowY+shift])
			}
			start := listRowsStartY + shift
			updated, _ := m.Update(tea.MouseMsg{X: 5, Y: start + 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
			if got := updated.(Model).cursor; got != 2 {
				t.Errorf("cursor = %d after clicking the third row, want 2", got)
			}
			updated, _ = m.Update(tea.MouseMsg{X: 5, Y: start - 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
			if got := updated.(Model).cursor; got != 0 {
				t.Errorf("click on the header moved the cursor to %d", got)
			}
		})
	}

	m.activeTab = TabRevenues
	m.rejectedRevenues = &client.RejectedRevenueResponse{}
	if m.listChromeShift() != 0 || m.tabViewportSize() != m.viewportSize {
		t.Error("empty rejected list must not shift the revenues list")
	}
	if strings.Contains(m.View(), "rejected") {
		t.Error("warning shown without rejected documents")
	}

	m.rejectedRevenues = &client.RejectedRevenueResponse{}
	for i := 0; i < 10; i++ {
		m.rejectedRevenues.Items = append(m.rejectedRevenues.Items, client.RejectedRevenue{Id: i, DocumentName: fmt.Sprintf("doc_%d.pdf", i), Reason: "Ilizibil"})
	}
	want := maxRejectedShown + 3
	if m.listChromeShift() != want {
		t.Errorf("capped block height = %d, want %d", m.listChromeShift(), want)
	}
	lines := strings.Split(m.View(), "\n")
	if len(lines) != height {
		t.Errorf("capped view has %d lines, want %d", len(lines), height)
	}
	if !strings.Contains(m.View(), "and 7 more") {
		t.Error("overflow line missing")
	}
	if !strings.Contains(lines[searchBarRowY+want], "Search:") {
		t.Errorf("search bar not right below the capped block: %q", lines[searchBarRowY+want])
	}
}

func TestDashboardNotices(t *testing.T) {
	declYear := fmt.Sprintf("Declaratia Unica %d", time.Now().Year()-1)
	for _, size := range []struct{ w, h int }{{120, 40}, {100, 28}} {
		m := NewDemoModel()
		updated, _ := m.Update(tea.WindowSizeMsg{Width: size.w, Height: size.h})
		m = updated.(Model)

		view := m.View()
		for _, want := range []string{declYear, "Filed at ANAF by SOLO", "Deadline: 25 May", "● Close to the VAT threshold", "● CAEN code update"} {
			if !strings.Contains(view, want) {
				t.Errorf("%dx%d: dashboard missing %q", size.w, size.h, want)
			}
		}
		lines := strings.Split(view, "\n")
		if len(lines) != size.h {
			t.Errorf("%dx%d: view has %d lines, want %d", size.w, size.h, len(lines), size.h)
		}
		for _, line := range lines {
			if w := lipgloss.Width(line); w > size.w {
				t.Errorf("%dx%d: line exceeds width (%d): %q", size.w, size.h, w, stripANSI(line))
			}
		}
		for _, line := range lines {
			plain := stripANSI(line)
			if strings.Contains(plain, "Year:") && !strings.Contains(plain, declYear) {
				t.Errorf("%dx%d: notices panel not beside the summary box: %q", size.w, size.h, plain)
			}
		}
	}
}

func TestDashboardNoticesNarrow(t *testing.T) {
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 50, Height: 40})
	m = updated.(Model)
	view := m.View()
	if !strings.Contains(view, "● Close to the VAT") {
		t.Fatal("stacked notices missing on a tall narrow terminal")
	}
	for _, line := range strings.Split(view, "\n") {
		plain := stripANSI(line)
		if strings.Contains(plain, "Year:") && strings.Contains(plain, "Declaratia") {
			t.Error("notices must stack below the box when narrow")
		}
		if strings.Contains(plain, "●") && lipgloss.Width(line) > 50 {
			t.Errorf("alert line exceeds width: %q", plain)
		}
	}

	updated, _ = m.Update(tea.WindowSizeMsg{Width: 50, Height: 28})
	m = updated.(Model)
	view = m.View()
	if strings.Contains(view, "Declaratia") {
		t.Error("stacked notices must be dropped when they do not fit")
	}
	if lines := strings.Split(view, "\n"); len(lines) != 28 {
		t.Errorf("view has %d lines, want 28", len(lines))
	}
}

func TestDashboardNoticesBestEffort(t *testing.T) {
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = updated.(Model)

	updated, _ = m.Update(alertsMsg(nil))
	m = updated.(Model)
	updated, _ = m.Update(declarationMsg(nil))
	m = updated.(Model)
	if m.err != nil {
		t.Fatalf("missing notices set an error: %v", m.err)
	}
	view := m.View()
	if strings.Contains(view, "Declaratia") || strings.Contains(view, "●") {
		t.Error("notices panel shown without alerts or declaration")
	}

	critical := (&client.PowerOfAttorneyStatus{Status: "Pending", RejectionReasonCode: "BadId"}).Alert()
	updated, _ = m.Update(alertsMsg([]client.Alert{*critical}))
	m = updated.(Model)
	if got := m.renderNotices(60); !strings.HasPrefix(stripANSI(got), "● Power of attorney rejected") {
		t.Errorf("alerts only panel = %q", stripANSI(got))
	}

	updated, _ = m.Update(declarationMsg(&client.TaxDeclarationDashboard{FiscalYear: 2025}))
	m = updated.(Model)
	if strings.Contains(m.View(), "Declaratia") {
		t.Error("declaration without a status must stay hidden")
	}
	updated, _ = m.Update(declarationMsg(&client.TaxDeclarationDashboard{FiscalYear: 2025, DeclarationStatus: client.DeclarationNone}))
	m = updated.(Model)
	view = m.View()
	if !strings.Contains(view, "Declaratia Unica 2025") || !strings.Contains(view, "Not started") || !strings.Contains(view, "25 May 2026") {
		t.Error("declaration status line missing")
	}
}

func TestTaxesSOLOEstimate(t *testing.T) {
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = updated.(Model)
	m.activeTab = TabTaxes

	content := stripANSI(m.renderTaxes())
	for _, want := range []string{fmt.Sprintf("SOLO estimate (%d)", m.summary.Year), "CAS: ", "CASS: ", "Income Tax: ", "Matches the local breakdown"} {
		if !strings.Contains(content, want) {
			t.Errorf("estimate box missing %q", want)
		}
	}

	for i := 0; i < m.taxesLines; i++ {
		updated, _ = m.Update(keyMsg("j"))
		m = updated.(Model)
	}
	lines := strings.Split(m.View(), "\n")
	if len(lines) != 24 {
		t.Errorf("scrolled view has %d lines, want 24", len(lines))
	}
	if !strings.Contains(stripANSI(m.View()), "Matches the local breakdown") {
		t.Error("estimate box not reachable by scrolling")
	}

	other := 1234.0
	m.taxEstimate.IncomeTax = &other
	content = stripANSI(m.renderTaxes())
	if !strings.Contains(content, "Income Tax: 1234.00 RON (local ") || !strings.Contains(content, "Differs from the local breakdown") {
		t.Errorf("differing line not flagged:\n%s", content)
	}

	m.taxEstimate = &client.TaxEstimate{FiscalYear: m.summary.Year}
	if content = stripANSI(m.renderTaxes()); !strings.Contains(content, "SOLO has no estimate for this year") {
		t.Error("empty estimate notice missing")
	}

	m.taxEstimate = nil
	if strings.Contains(m.renderTaxes(), "SOLO estimate") {
		t.Error("box shown without an estimate")
	}
	m.taxEstimate = client.GetDemoTaxEstimate(m.summary.Year - 1)
	m.estimateYear = m.summary.Year - 1
	if strings.Contains(m.renderTaxes(), "SOLO estimate") {
		t.Error("box shown for another year's estimate")
	}
}

func TestTaxEstimateYearFlow(t *testing.T) {
	m := NewDemoModel()
	m.demoMode = false
	m.activeTab = TabTaxes
	m.year, m.maxYear, m.estimateYear = 0, 0, 0
	m.taxEstimate = nil

	updated, cmd := m.Update(summaryMsg(&client.Summary{Year: 2026, TotalRevenues: 1000}))
	m = updated.(Model)
	if cmd == nil || m.estimateYear != 2026 {
		t.Fatalf("first summary must request the 2026 estimate (cmd %v, estimateYear %d)", cmd, m.estimateYear)
	}
	est2026 := client.GetDemoTaxEstimate(2026)
	updated, _ = m.Update(taxEstimateMsg{2026, est2026})
	m = updated.(Model)
	if m.taxEstimate != est2026 {
		t.Fatal("estimate for the displayed year not stored")
	}

	updated, cmd = m.Update(summaryMsg(&client.Summary{Year: 2026, TotalRevenues: 1000}))
	m = updated.(Model)
	if cmd != nil {
		t.Error("summary for an already estimated year must not refetch the estimate")
	}

	updated, cmd = m.Update(keyMsg("["))
	m = updated.(Model)
	if cmd == nil || m.year != 2025 || m.estimateYear != 2025 || m.taxEstimate != nil {
		t.Fatalf("[ must refetch the estimate (year %d, estimateYear %d, estimate %v)", m.year, m.estimateYear, m.taxEstimate)
	}
	updated, cmd = m.Update(summaryMsg(&client.Summary{Year: 2025}))
	m = updated.(Model)
	if cmd != nil {
		t.Error("summary after a year switch requested a duplicate estimate")
	}

	updated, _ = m.Update(taxEstimateMsg{2026, est2026})
	m = updated.(Model)
	if m.taxEstimate != nil {
		t.Fatal("stale 2026 estimate landed while 2025 is displayed")
	}
	if strings.Contains(m.renderTaxes(), "SOLO estimate") {
		t.Error("stale estimate rendered")
	}

	updated, _ = m.Update(taxEstimateMsg{year: 2025})
	m = updated.(Model)
	if m.err != nil || m.taxEstimate != nil {
		t.Errorf("failed estimate must hide the box quietly (err %v)", m.err)
	}
	est2025 := client.GetDemoTaxEstimate(2025)
	updated, _ = m.Update(taxEstimateMsg{2025, est2025})
	m = updated.(Model)
	if m.taxEstimate != est2025 || !strings.Contains(m.renderTaxes(), "SOLO estimate (2025)") {
		t.Error("estimate for the displayed year not shown")
	}

	updated, _ = m.Update(keyMsg("r"))
	m = updated.(Model)
	updated, cmd = m.Update(summaryMsg(&client.Summary{Year: 2025}))
	m = updated.(Model)
	if cmd == nil {
		t.Error("summary after a refresh must refetch the estimate")
	}
}

func TestListPagingWithoutReliableTotal(t *testing.T) {
	m := NewDemoModel()
	m.demoMode = false
	m.pageSize = 20
	m.rejected = &client.RejectedDocumentResponse{}
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 18})
	m = updated.(Model)

	page := func(n int) []client.Expense {
		items := make([]client.Expense, n)
		for i := range items {
			items[i] = client.Expense{SupplierName: fmt.Sprintf("Supplier %d", i), Total: 10}
		}
		return items
	}
	updated, _ = m.Update(expensesMsg(&client.ExpenseListResponse{Items: page(20)}))
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = updated.(Model)
	if m.activeTab != TabExpenses {
		t.Fatalf("active tab %v", m.activeTab)
	}
	if view := stripANSI(m.View()); !strings.Contains(view, "of 20+") {
		t.Error("a full page with a null total must show that more may follow")
	}

	m.cursor = 15
	updated, cmd := m.Update(keyMsg("j"))
	m = updated.(Model)
	if cmd == nil || !m.fetchingMore {
		t.Fatal("no next-page fetch after a full page with a null total")
	}
	updated, _ = m.Update(expensesPageMsg{resp: &client.ExpenseListResponse{Items: page(5)}, gen: m.listGen})
	m = updated.(Model)
	if view := stripANSI(m.View()); !strings.Contains(view, "of 25") || strings.Contains(view, "of 25+") {
		t.Error("a short page must end the list")
	}
	m.cursor = 23
	if _, cmd = m.Update(keyMsg("j")); cmd != nil {
		t.Error("fetch after the short last page")
	}

	full := 20
	updated, _ = m.Update(efacturaMsg(&client.EFacturaListResponse{Items: make([]client.EFactura, 20), TotalResults: &full}))
	m = updated.(Model)
	if _, _, more := m.listCounts(TabEFactura); !more {
		t.Error("e-Factura TotalResults equal to the page length must not end the list")
	}

	updated, _ = m.Update(revenuesMsg(&client.RevenueListResponse{Items: make([]client.Revenue, 20)}))
	m = updated.(Model)
	if cmd := m.setTab(TabChart); cmd == nil {
		t.Error("the Chart tab must load the next revenue page when the total is null")
	}
}

func TestQueueRefusesEFacturaDelete(t *testing.T) {
	const height = 30
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: height})
	m = updated.(Model)
	m.activeTab = TabQueue
	m.cursor = -1
	for i, q := range m.queue.Items {
		if q.IsEFactura() {
			m.cursor = i
			break
		}
	}
	if m.cursor < 0 {
		t.Fatal("demo queue needs an e-Factura document")
	}
	before := len(m.queue.Items)

	updated, cmd := m.Update(keyMsg("d"))
	m = updated.(Model)
	if cmd != nil || m.confirmDelete != nil {
		t.Fatal("d on an e-Factura document must not ask to delete it")
	}
	lines := strings.Split(m.View(), "\n")
	if len(lines) != height || !strings.Contains(stripANSI(lines[len(lines)-1]), "e-Factura documents cannot be deleted") {
		t.Errorf("help row must explain the refusal: %q", stripANSI(lines[len(lines)-1]))
	}
	updated, _ = m.Update(keyMsg("y"))
	m = updated.(Model)
	if len(m.queue.Items) != before || m.notice != "" {
		t.Errorf("y after the notice must not delete (items %d, notice %q)", len(m.queue.Items), m.notice)
	}
}

func TestExpenseAndQueueDetails(t *testing.T) {
	m := NewDemoModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	m = updated.(Model)

	m.activeTab = TabExpenses
	for i, e := range m.expenses.Items {
		if e.Amortization != nil {
			m.cursor = i
		}
	}
	_, fields := m.detailFields()
	got := map[string]string{}
	for _, f := range fields {
		got[f.label] = f.value
	}
	if !strings.HasPrefix(got["Amortization"], "36 months") || got["Deductible"] != "0.00 RON" || !strings.HasPrefix(got["Document"], "findoc_") {
		t.Errorf("expense detail = %v", got)
	}
	if view := stripANSI(m.renderExpenses()); !strings.Contains(view, "Deduct") || !strings.Contains(view, "Amort") || !strings.Contains(view, "50%") {
		t.Errorf("expenses tab misses the deductibility column:\n%s", view)
	}

	m.activeTab = TabQueue
	for i, q := range m.queue.Items {
		if q.IsEFactura() {
			m.cursor = i
		}
	}
	_, fields = m.detailFields()
	got = map[string]string{}
	for _, f := range fields {
		got[f.label] = f.value
	}
	if got["Source"] != "e-Factura" || got["Party"] == "" || got["Total"] == "" || got["Estimated ready"] == "" {
		t.Errorf("queue detail = %v", got)
	}
}

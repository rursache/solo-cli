package tui

import (
	"time"

	"solo-cli/client"

	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) fetchSummary() tea.Msg {
	summary, err := m.client.GetSummaryForYear(m.year)
	if err != nil {
		return errMsg(err)
	}
	return summaryMsg(summary)
}

func (m Model) fetchCompany() tea.Msg {
	if m.client.CompanyID == "" {
		return companyMsg(nil)
	}
	company, err := m.client.GetCompanyInfo(m.client.CompanyID)
	if err != nil {
		return companyMsg(nil)
	}
	return companyMsg(company)
}

func (m Model) fetchCAEN() tea.Msg {
	if m.client.CompanyID == "" {
		return caenMsg(nil)
	}
	codes, err := m.client.GetCAENCodes(m.client.CompanyID)
	if err != nil {
		return caenMsg(nil)
	}
	return caenMsg(codes)
}

func (m Model) fetchTaxEstimate(year int) tea.Cmd {
	c := m.client
	return func() tea.Msg {
		est, err := c.GetTaxEstimate(year)
		if err != nil {
			return taxEstimateMsg{year: year}
		}
		return taxEstimateMsg{year, est}
	}
}

func (m *Model) fetchYear() tea.Cmd {
	m.taxEstimate = nil
	m.estimateYear = m.year
	return tea.Batch(m.fetchSummary, m.fetchTaxEstimate(m.year))
}

func (m Model) fetchAlerts() tea.Msg {
	return alertsMsg(m.client.GetAlerts().Active())
}

func (m Model) fetchDeclaration() tea.Msg {
	year := time.Now().Year() - 1
	d, err := m.client.GetTaxDeclarationDashboard(year)
	if err != nil {
		return declarationMsg(nil)
	}
	if d.FiscalYear == 0 {
		d.FiscalYear = year
	}
	return declarationMsg(d)
}

func (m Model) searchFor(tab Tab) string {
	if m.activeTab == tab {
		return m.searchQuery
	}
	return ""
}

func (m Model) fetchRevenues() tea.Msg {
	revenues, err := m.client.ListRevenues(0, m.pageSize, m.searchFor(TabRevenues))
	if err != nil {
		return errMsg(err)
	}
	return revenuesMsg(revenues)
}

func (m Model) fetchExpenses() tea.Msg {
	expenses, err := m.client.ListExpenses(0, m.pageSize, m.searchFor(TabExpenses), client.ExpenseFilter{})
	if err != nil {
		return errMsg(err)
	}
	return expensesMsg(expenses)
}

func (m Model) fetchRejected() tea.Msg {
	rejected, err := m.client.ListRejectedDocuments(0, m.pageSize)
	if err != nil {
		return rejectedMsg(&client.RejectedDocumentResponse{Items: []client.RejectedDocument{}})
	}
	return rejectedMsg(rejected)
}

func (m Model) fetchRejectedRevenues() tea.Msg {
	rejected, err := m.client.ListRejectedRevenues(0, m.pageSize)
	if err != nil {
		return rejectedRevenuesMsg(&client.RejectedRevenueResponse{Items: []client.RejectedRevenue{}})
	}
	return rejectedRevenuesMsg(rejected)
}

func (m Model) fetchQueue() tea.Msg {
	queue, err := m.client.ListProcessingDocuments(0, m.pageSize, m.searchFor(TabQueue))
	if err != nil {
		return errMsg(err)
	}
	return queueMsg(queue)
}

func (m Model) fetchEFactura() tea.Msg {
	efactura, err := m.client.ListEFactura(0, m.pageSize, m.searchFor(TabEFactura))
	if err != nil {
		return errMsg(err)
	}
	return efacturaMsg(efactura)
}

func (m Model) fetchActiveList() tea.Cmd {
	switch m.activeTab {
	case TabRevenues:
		return m.fetchRevenues
	case TabExpenses:
		return m.fetchExpenses
	case TabEFactura:
		return m.fetchEFactura
	case TabQueue:
		return m.fetchQueue
	}
	return nil
}

func (m *Model) notePage(tab Tab, n int) {
	m.listMore[tab] = n >= m.pageSize
}

func (m Model) listState(tab Tab) (int, *int) {
	var loaded int
	var total *int
	switch tab {
	case TabRevenues:
		if m.revenues != nil {
			loaded, total = len(m.revenues.Items), m.revenues.TotalResults
		}
	case TabExpenses:
		if m.expenses != nil {
			loaded, total = len(m.expenses.Items), m.expenses.TotalResults
		}
	case TabEFactura:
		if m.efactura != nil {
			loaded, total = len(m.efactura.Items), m.efactura.TotalResults
		}
	case TabQueue:
		if m.queue != nil {
			loaded, total = len(m.queue.Items), m.queue.TotalResults
		}
	}
	if tab == TabEFactura {
		total = nil
	}
	return loaded, total
}

func (m Model) listCounts(tab Tab) (loaded, total int, more bool) {
	loaded, t := m.listState(tab)
	if t != nil {
		return loaded, max(*t, loaded), *t > loaded
	}
	return loaded, loaded, m.listMore[tab]
}

func (m *Model) fetchRestOfRevenues() tea.Cmd {
	if m.demoMode || m.fetchingMore || m.revenues == nil {
		return nil
	}
	loaded, _, more := m.listCounts(TabRevenues)
	if !more {
		return nil
	}
	m.fetchingMore = true

	offset, pageSize, c, gen := loaded, m.pageSize, m.client, m.listGen
	return func() tea.Msg {
		resp, err := c.ListRevenues(offset, pageSize, "")
		if err != nil {
			return errMsg(err)
		}
		return revenuesPageMsg{resp, gen}
	}
}

func (m *Model) maybeFetchMore() tea.Cmd {
	if m.fetchingMore || m.demoMode || !m.isListTab() {
		return nil
	}
	loaded, _, more := m.listCounts(m.activeTab)
	if !more || m.cursor < loaded-m.tabViewportSize() {
		return nil
	}
	m.fetchingMore = true

	offset, pageSize, gen := loaded, m.pageSize, m.listGen
	c, tab, search := m.client, m.activeTab, m.searchQuery
	switch tab {
	case TabRevenues:
		return func() tea.Msg {
			resp, err := c.ListRevenues(offset, pageSize, search)
			if err != nil {
				return errMsg(err)
			}
			return revenuesPageMsg{resp, gen}
		}
	case TabExpenses:
		return func() tea.Msg {
			resp, err := c.ListExpenses(offset, pageSize, search, client.ExpenseFilter{})
			if err != nil {
				return errMsg(err)
			}
			return expensesPageMsg{resp, gen}
		}
	case TabEFactura:
		return func() tea.Msg {
			resp, err := c.ListEFactura(offset, pageSize, search)
			if err != nil {
				return errMsg(err)
			}
			return efacturaPageMsg{resp, gen}
		}
	case TabQueue:
		return func() tea.Msg {
			resp, err := c.ListProcessingDocuments(offset, pageSize, search)
			if err != nil {
				return errMsg(err)
			}
			return queuePageMsg{resp, gen}
		}
	}
	return nil
}

func (m Model) deleteQueuedDocument(code string) tea.Cmd {
	if m.demoMode {
		return func() tea.Msg { return deleteSuccessMsg{code} }
	}
	c := m.client
	return func() tea.Msg {
		if err := c.DeleteProcessingDocument(code); err != nil {
			return errMsg(err)
		}
		return deleteSuccessMsg{code}
	}
}

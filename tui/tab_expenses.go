package tui

import (
	"fmt"
	"strconv"
	"strings"

	"solo-cli/client"
)

func (m Model) renderExpenses() string {
	var b strings.Builder

	b.WriteString(m.renderRejectedBlock())

	if m.expenses == nil || len(m.expenses.Items) == 0 {
		b.WriteString(m.emptyList("No expenses found"))
		return b.String()
	}

	supplierWidth := m.fillWidth(56, 20)
	header := fmt.Sprintf("%-12s %-4s %-6s %-30s %s", "Amount", "Curr", "Deduct", "Category", padTruncate("Supplier", supplierWidth))

	b.WriteString(m.renderList(len(m.expenses.Items), header, func(i int) string {
		e := m.expenses.Items[i]
		focused := i == m.cursor
		return fmt.Sprintf("%-12.2f %-4s %-6s %-30s %s",
			e.Total,
			strings.ToUpper(e.Currency.ShortName),
			deductCell(e),
			m.cell(e.Category, 30, focused),
			m.cell(e.SupplierName, supplierWidth, focused),
		)
	}))

	return b.String()
}

func deductCell(e client.Expense) string {
	switch {
	case e.Amortization != nil || e.DeductibilityKind == "Amortization":
		return "Amort"
	case e.DeductibilityKind == "Mixed":
		return "Mixed"
	case e.DeductiblePercentage != nil:
		return strconv.FormatFloat(*e.DeductiblePercentage, 'f', -1, 64) + "%"
	}
	return truncate(e.Deductibility, 6)
}

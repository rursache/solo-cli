package tui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"solo-cli/taxes"
)

func (m Model) renderTaxesViewport() string {
	content := m.renderTaxes()
	lines := strings.Split(content, "\n")
	availHeight := m.bodyHeight() - 1
	maxScroll := len(lines) - availHeight
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.taxesScroll > maxScroll {
		m.taxesScroll = maxScroll
	}
	end := m.taxesScroll + availHeight
	if end > len(lines) {
		end = len(lines)
	}

	var b strings.Builder
	b.WriteString(strings.Join(lines[m.taxesScroll:end], "\n"))
	if m.taxesScroll > 0 || end < len(lines) {
		b.WriteString("\n")
		b.WriteString(SummaryLabelStyle.Render("↑↓ scroll to see more"))
	}
	return b.String()
}

func (m Model) renderTaxes() string {
	if m.taxBreakdown == nil {
		if m.taxConfig == nil {
			return ErrorStyle.Render("Could not load taxes.json config")
		}
		return LoadingStyle.Render("Loading tax data...")
	}

	t := m.taxBreakdown
	var b strings.Builder

	yearStr := ""
	if m.summary != nil {
		yearStr = fmt.Sprintf(" (%d)", m.summary.Year)
	}
	b.WriteString(TitleStyle.Render(fmt.Sprintf("Tax Breakdown%s", yearStr)))
	b.WriteString("\n")

	incomeContent := fmt.Sprintf(
		"%s %s\n%s %s\n%s %s (%.1f @ %.0f RON salariu minim brut)",
		SummaryLabelStyle.Render("Total Revenues:"),
		SummaryValueStyle.Render(taxes.FormatRON(m.summary.TotalRevenues)),
		SummaryLabelStyle.Render("Deductible Expenses:"),
		SummaryValueStyle.Render(taxes.FormatRON(m.summary.TotalDeductibleExpenses)),
		SummaryLabelStyle.Render("Net Income:"),
		SummaryValueStyle.Render(taxes.FormatRON(t.NetIncome)),
		t.SalariesCount,
		t.SalariuMinimBrut,
	)
	b.WriteString(CompactBoxStyle.Render(incomeContent))
	b.WriteString("\n")

	casContent := fmt.Sprintf(
		"%s %s\n%s %s → %s %s",
		SummaryLabelStyle.Render("Bracket:"),
		t.CAS.Label,
		SummaryLabelStyle.Render("Base:"),
		SummaryValueStyle.Render(taxes.FormatRON(t.CAS.Base)),
		SummaryLabelStyle.Render("Amount:"),
		SummaryValueStyle.Render(taxes.FormatRON(t.CAS.Amount)),
	)
	casContent += renderThresholdHint(t.CAS)
	b.WriteString(SummaryLabelStyle.Render(fmt.Sprintf("CAS (%.0f%%)", t.CAS.Percentage)))
	b.WriteString("\n")
	b.WriteString(CompactBoxStyle.Render(casContent))
	b.WriteString("\n")

	cassContent := fmt.Sprintf(
		"%s %s\n%s %s → %s %s",
		SummaryLabelStyle.Render("Bracket:"),
		t.CASS.Label,
		SummaryLabelStyle.Render("Base:"),
		SummaryValueStyle.Render(taxes.FormatRON(t.CASS.Base)),
		SummaryLabelStyle.Render("Amount:"),
		SummaryValueStyle.Render(taxes.FormatRON(t.CASS.Amount)),
	)
	cassContent += renderThresholdHint(t.CASS)
	b.WriteString(SummaryLabelStyle.Render(fmt.Sprintf("CASS (%.0f%%)", t.CASS.Percentage)))
	b.WriteString("\n")
	b.WriteString(CompactBoxStyle.Render(cassContent))
	b.WriteString("\n")

	taxableIncome := t.NetIncome - t.CAS.Amount - t.CASS.Amount
	if taxableIncome < 0 {
		taxableIncome = 0
	}
	itContent := fmt.Sprintf(
		"%s %s (Net Income - CAS - CASS)\n%s %s",
		SummaryLabelStyle.Render("Taxable Income:"),
		SummaryValueStyle.Render(taxes.FormatRON(taxableIncome)),
		SummaryLabelStyle.Render("Amount:"),
		SummaryValueStyle.Render(taxes.FormatRON(t.IncomeTax)),
	)
	b.WriteString(SummaryLabelStyle.Render(fmt.Sprintf("Income Tax (%.0f%%)", m.taxConfig.IncomeTaxPercent)))
	b.WriteString("\n")
	b.WriteString(CompactBoxStyle.Render(itContent))
	b.WriteString("\n")

	totalsContent := fmt.Sprintf(
		"%s %s\n%s %s\n%s %.1f%%",
		SummaryLabelStyle.Render("Total Taxes:"),
		ErrorStyle.Render(taxes.FormatRON(t.TotalTaxes)),
		SummaryLabelStyle.Render("Net After Tax:"),
		PaidStyle.Render(taxes.FormatRON(t.NetAfterTax)),
		SummaryLabelStyle.Render("Effective Tax Rate:"),
		t.EffectiveRate,
	)
	b.WriteString(CompactBoxStyle.Render(totalsContent))

	if est := m.renderSOLOEstimate(); est != "" {
		b.WriteString("\n")
		b.WriteString(est)
	}

	return b.String()
}

const estimateTolerance = 1.0

func (m Model) renderSOLOEstimate() string {
	est, t := m.taxEstimate, m.taxBreakdown
	if est == nil || t == nil || m.summary == nil || m.estimateYear != m.summary.Year {
		return ""
	}

	var content string
	if !est.HasFigures() {
		content = SummaryLabelStyle.Render("SOLO has no estimate for this year")
	} else {
		differs := false
		row := func(label string, solo *float64, local float64) string {
			line := SummaryLabelStyle.Render(label) + " "
			if solo == nil {
				return line + SummaryLabelStyle.Render("n/a")
			}
			line += SummaryValueStyle.Render(taxes.FormatRON(*solo))
			if math.Abs(*solo-local) >= estimateTolerance {
				differs = true
				line += SummaryLabelStyle.Render(fmt.Sprintf(" (local %s)", taxes.FormatRON(local)))
			}
			return line
		}
		total := est.Total()
		rows := []string{
			row("CAS:", est.RetirementTax, t.CAS.Amount),
			row("CASS:", est.HealthTax, t.CASS.Amount),
			row("Income Tax:", est.IncomeTax, t.IncomeTax),
			row("Total Taxes:", &total, t.TotalTaxes),
		}
		if differs {
			rows = append(rows, warningStyle.Render("Differs from the local breakdown"))
		} else {
			rows = append(rows, secondaryStyle.Render("Matches the local breakdown"))
		}
		if a := est.NetProfitAllowance; a != nil && a.Allowance > 0 {
			rows = append(rows, SummaryLabelStyle.Render(fmt.Sprintf("Protocol limit (%s%%):", strconv.FormatFloat(a.Percentage, 'f', -1, 64)))+" "+
				SummaryValueStyle.Render(taxes.FormatRON(a.Allowance))+
				SummaryLabelStyle.Render(fmt.Sprintf(", used %s, left %s", taxes.FormatRON(a.Used), taxes.FormatRON(a.Remaining))))
		}
		if ts := est.TaxSaving; ts != nil && (ts.Total != 0 || ts.MarginalPerThousand != 0) {
			rows = append(rows,
				SummaryLabelStyle.Render("Saved by expenses:")+" "+SummaryValueStyle.Render(taxes.FormatRON(ts.Total)),
				SummaryLabelStyle.Render("Per extra 1000 RON:")+" "+SummaryValueStyle.Render(taxes.FormatRON(ts.MarginalPerThousand)))
		}
		content = strings.Join(rows, "\n")
	}

	return SummaryLabelStyle.Render(fmt.Sprintf("SOLO estimate (%d)", m.summary.Year)) + "\n" + CompactBoxStyle.Render(content)
}

func renderThresholdHint(t taxes.ThresholdResult) string {
	if t.PrevLabel != "" {
		hintStyle := dangerStyle
		if t.ExpensesToPrev < 5000 {
			hintStyle = secondaryStyle
		} else if t.ExpensesToPrev < 15000 {
			hintStyle = warningStyle
		}
		return fmt.Sprintf("\n%s %s → %s",
			SummaryLabelStyle.Render("Surplus:"),
			hintStyle.Render(taxes.FormatRON(t.ExpensesToPrev)),
			SummaryLabelStyle.Render(t.PrevLabel),
		)
	}
	if t.NextLabel != "" {
		bufferStyle := secondaryStyle
		if t.BufferToNext < 5000 {
			bufferStyle = dangerStyle
		} else if t.BufferToNext < 15000 {
			bufferStyle = warningStyle
		}
		return fmt.Sprintf("\n%s %s → %s",
			SummaryLabelStyle.Render("Buffer:"),
			bufferStyle.Render(taxes.FormatRON(t.BufferToNext)),
			SummaryLabelStyle.Render(t.NextLabel),
		)
	}
	return ""
}

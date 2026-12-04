package main

import (
	"strings"
	"testing"

	"solo-cli/client"
	"solo-cli/config"
	"solo-cli/taxes"
)

func ptr(v float64) *float64 { return &v }

func TestWriteSOLOEstimateMatches(t *testing.T) {
	local := taxes.Calculate(100000, 20000, config.DefaultTaxConfig())
	est := &client.TaxEstimate{
		FiscalYear:     2026,
		TaxableRevenue: ptr(local.NetIncome),
		RetirementTax:  ptr(local.CAS.Amount + 0.4),
		HealthTax:      ptr(local.CASS.Amount),
		IncomeTax:      ptr(local.IncomeTax),
	}
	var out strings.Builder
	writeSOLOEstimate(&out, 2026, est, local)
	got := out.String()
	for _, want := range []string{
		"\nSOLO Estimate (2026)\n",
		"CAS:                  " + taxes.FormatRON(local.CAS.Amount+0.4) + "\n",
		"Total Taxes:          " + taxes.FormatRON(est.Total()) + "\n",
		"Matches the local breakdown\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "diff") {
		t.Errorf("rounding noise must not count as a difference:\n%s", got)
	}
}

func TestWriteSOLOEstimateDiffers(t *testing.T) {
	local := taxes.Calculate(100000, 20000, config.DefaultTaxConfig())
	est := &client.TaxEstimate{
		RetirementTax: ptr(local.CAS.Amount + 500),
		HealthTax:     ptr(local.CASS.Amount),
		IncomeTax:     ptr(local.IncomeTax),
		TotalTaxes:    ptr(local.TotalTaxes + 500),
	}
	var out strings.Builder
	writeSOLOEstimate(&out, 2026, est, local)
	got := out.String()
	for _, want := range []string{
		"Taxable Income:       n/a\n",
		"(local " + taxes.FormatRON(local.CAS.Amount) + ", diff +500.00)",
		"Differs from the local breakdown",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestWriteSOLOEstimateEmpty(t *testing.T) {
	var out strings.Builder
	writeSOLOEstimate(&out, 2027, &client.TaxEstimate{FiscalYear: 2027}, taxes.Calculate(0, 0, config.DefaultTaxConfig()))
	if !strings.HasSuffix(out.String(), "SOLO has no estimate for this year\n") {
		t.Errorf("empty estimate:\n%s", out.String())
	}
}

func TestWriteSOLOEstimateExtras(t *testing.T) {
	local := taxes.Calculate(100000, 20000, config.DefaultTaxConfig())
	est := &client.TaxEstimate{
		HealthTax:          ptr(local.CASS.Amount),
		NetProfitAllowance: &client.NetProfitAllowance{Percentage: 2, Allowance: 1600, Used: 520.5, Remaining: 1079.5},
		TaxSaving:          &client.TaxSaving{HealthTax: 2000, IncomeTax: 1800, Total: 3800, MarginalPerThousand: 190},
	}
	var out strings.Builder
	writeSOLOEstimate(&out, 2026, est, local)
	got := out.String()
	for _, want := range []string{
		"Protocol limit (2% of profit): 1600.00 RON, used 520.50 RON, left 1079.50 RON\n",
		"Saved by expenses:    3800.00 RON (CASS 2000.00 RON, income tax 1800.00 RON)\n",
		"Each extra 1000 RON of deductible expenses saves 190.00 RON\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}

	out.Reset()
	writeSOLOEstimate(&out, 2026, &client.TaxEstimate{HealthTax: ptr(1), NetProfitAllowance: &client.NetProfitAllowance{Percentage: 2}, TaxSaving: &client.TaxSaving{}}, local)
	if strings.Contains(out.String(), "Protocol limit") || strings.Contains(out.String(), "Saved by expenses") {
		t.Errorf("empty allowance and saving must stay hidden:\n%s", out.String())
	}
}

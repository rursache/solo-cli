package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"time"

	"solo-cli/client"
	"solo-cli/taxes"
)

const estimateTolerance = 1.0

func printSOLOEstimate(c *client.Client, year int, local *taxes.TaxBreakdown) {
	if year == 0 {
		year = time.Now().Year()
	}
	est, err := c.GetTaxEstimate(year)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: SOLO estimate unavailable: %v\n", err)
		return
	}
	writeSOLOEstimate(os.Stdout, year, est, local)
}

func writeSOLOEstimate(w io.Writer, year int, est *client.TaxEstimate, local *taxes.TaxBreakdown) {
	fmt.Fprintln(w)
	fmt.Fprintf(w, "SOLO Estimate (%d)\n", year)
	fmt.Fprintf(w, "══════════════════════════════════════════\n")
	if !est.HasFigures() {
		fmt.Fprintln(w, "SOLO has no estimate for this year")
		return
	}

	differs := false
	row := func(label string, solo *float64, local float64) {
		if solo == nil {
			fmt.Fprintf(w, "%-22sn/a\n", label)
			return
		}
		fmt.Fprintf(w, "%-22s%s", label, taxes.FormatRON(*solo))
		if diff := *solo - local; math.Abs(diff) >= estimateTolerance {
			differs = true
			fmt.Fprintf(w, "  (local %s, diff %+.2f)", taxes.FormatRON(local), diff)
		}
		fmt.Fprintln(w)
	}
	row("Taxable Income:", est.TaxableRevenue, local.NetIncome)
	row("CAS:", est.RetirementTax, local.CAS.Amount)
	row("CASS:", est.HealthTax, local.CASS.Amount)
	row("Income Tax:", est.IncomeTax, local.IncomeTax)
	total := est.Total()
	row("Total Taxes:", &total, local.TotalTaxes)

	if differs {
		fmt.Fprintln(w, "Differs from the local breakdown, check taxes.json and the revenues and expenses SOLO counts")
	} else {
		fmt.Fprintln(w, "Matches the local breakdown")
	}
	writeEstimateExtras(w, est)
}

func writeEstimateExtras(w io.Writer, est *client.TaxEstimate) {
	if a := est.NetProfitAllowance; a != nil && a.Allowance > 0 {
		fmt.Fprintf(w, "Protocol limit (%s%% of profit): %s, used %s, left %s\n", strconv.FormatFloat(a.Percentage, 'f', -1, 64),
			taxes.FormatRON(a.Allowance), taxes.FormatRON(a.Used), taxes.FormatRON(a.Remaining))
	}
	if t := est.TaxSaving; t != nil && (t.Total != 0 || t.MarginalPerThousand != 0) {
		fmt.Fprintf(w, "Saved by expenses:    %s (CASS %s, income tax %s)\n", taxes.FormatRON(t.Total), taxes.FormatRON(t.HealthTax), taxes.FormatRON(t.IncomeTax))
		fmt.Fprintf(w, "Each extra 1000 RON of deductible expenses saves %s\n", taxes.FormatRON(t.MarginalPerThousand))
	}
}

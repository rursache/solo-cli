package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"solo-cli/client"
)

const expensesUsage = "Usage: solo-cli expenses [--year YYYY] [--deductibility full|partial|none|amortization] [--category <code|id|name>] [--source <code|id|name>] [--search <text>]\n" +
	"       solo-cli expenses [show <code> | filters | rejected | download <code> [--original] [-o path] [-f]]"

type expenseListFlags struct {
	search          string
	years           []int
	deductibilities []string
	categories      []string
	sources         []string
}

func runExpensesCmd(args []string) {
	if len(args) == 0 || strings.HasPrefix(args[0], "--") {
		flags, err := parseExpenseListFlags(args)
		if err != nil {
			exitErr(fmt.Errorf("%v\n%s", err, expensesUsage))
		}
		c, cfg := setupClient()
		runExpenses(c, cfg.PageSize, flags)
		return
	}
	switch args[0] {
	case "rejected":
		if len(args) > 1 {
			exitErr(fmt.Errorf("unexpected argument %q\n%s", args[1], expensesUsage))
		}
		withPagedClient(listRejectedExpenses)
	case "filters":
		if len(args) > 1 {
			exitErr(fmt.Errorf("unexpected argument %q\n%s", args[1], expensesUsage))
		}
		withClient(listExpenseFilters)
	case "show", "info":
		if len(args) != 2 {
			exitErr(fmt.Errorf("expenses show needs one expense code, the last column of expenses\n%s", expensesUsage))
		}
		c, cfg := setupClient()
		showExpense(c, cfg.PageSize, args[1])
	case "download", "dl":
		downloadExpenseDocument(args[1:])
	default:
		exitErr(fmt.Errorf("unknown expenses subcommand %q\n%s", args[0], expensesUsage))
	}
}

func parseExpenseListFlags(args []string) (expenseListFlags, error) {
	var f expenseListFlags
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		switch name {
		case "--year", "--deductibility", "--category", "--source", "--search":
		default:
			return f, fmt.Errorf("unexpected argument %q", args[i])
		}
		if !hasValue {
			if i+1 >= len(args) {
				return f, fmt.Errorf("%s needs a value", name)
			}
			i++
			value = args[i]
		}
		if name == "--search" {
			f.search = value
			continue
		}
		for _, v := range strings.Split(value, ",") {
			v = strings.TrimSpace(v)
			if v == "" {
				continue
			}
			switch name {
			case "--year":
				year, err := strconv.Atoi(v)
				if err != nil || year < 2000 || year > 2100 {
					return f, fmt.Errorf("invalid year %q", v)
				}
				f.years = append(f.years, year)
			case "--deductibility":
				d, err := parseDeductibility(v)
				if err != nil {
					return f, err
				}
				f.deductibilities = append(f.deductibilities, d)
			case "--category":
				f.categories = append(f.categories, v)
			case "--source":
				f.sources = append(f.sources, v)
			}
		}
	}
	return f, nil
}

func parseDeductibility(v string) (string, error) {
	for _, d := range client.ExpenseDeductibilities {
		if strings.EqualFold(v, d) {
			return d, nil
		}
	}
	return "", fmt.Errorf("invalid deductibility %q, use full, partial, none or amortization", v)
}

var sourceAliases = map[string]string{
	"upload":     "rawdoc",
	"uploaded":   "rawdoc",
	"document":   "rawdoc",
	"efactura":   "spvdoc",
	"e-factura":  "spvdoc",
	"spv":        "spvdoc",
	"solo":       "subscription",
	"abonament":  "subscription",
	"subscribed": "subscription",
}

var roFold = strings.NewReplacer("ă", "a", "â", "a", "î", "i", "ș", "s", "ş", "s", "ț", "t", "ţ", "t", "Ă", "a", "Â", "a", "Î", "i", "Ș", "s", "Ş", "s", "Ț", "t", "Ţ", "t")

func foldName(s string) string {
	return strings.ToLower(roFold.Replace(strings.TrimSpace(s)))
}

func matchFilterOption(opts []client.ExpenseFilterOption, value, what string) (int, error) {
	for _, o := range opts {
		if strings.EqualFold(o.Code, value) {
			return o.Id, nil
		}
	}
	if id, err := strconv.Atoi(value); err == nil {
		for _, o := range opts {
			if o.Id == id {
				return o.Id, nil
			}
		}
	}
	want := foldName(value)
	var partial []client.ExpenseFilterOption
	for _, o := range opts {
		name := foldName(o.Name)
		if name == want {
			return o.Id, nil
		}
		if strings.Contains(name, want) {
			partial = append(partial, o)
		}
	}
	if len(partial) == 1 {
		return partial[0].Id, nil
	}
	if len(partial) > 1 {
		names := make([]string, len(partial))
		for i, o := range partial {
			names[i] = o.Name
		}
		return 0, fmt.Errorf("expense %s %q matches %s, be more specific", what, value, strings.Join(names, ", "))
	}
	return 0, fmt.Errorf("no expense %s %q, see solo-cli expenses filters", what, value)
}

func (f expenseListFlags) resolve(c *client.Client) (client.ExpenseFilter, error) {
	filter := client.ExpenseFilter{FiscalYears: f.years, Deductibilities: f.deductibilities}
	if len(f.categories) == 0 && len(f.sources) == 0 {
		return filter, nil
	}
	opts, err := c.GetExpenseFilterOptions()
	if err != nil {
		return filter, err
	}
	for _, v := range f.categories {
		id, err := matchFilterOption(opts.CategoryGroups, v, "category")
		if err != nil {
			return filter, err
		}
		filter.CategoryGroupIds = append(filter.CategoryGroupIds, id)
	}
	for _, v := range f.sources {
		if alias, ok := sourceAliases[strings.ToLower(v)]; ok {
			v = alias
		}
		id, err := matchFilterOption(opts.Sources, v, "source")
		if err != nil {
			return filter, err
		}
		filter.TransactionSourceIds = append(filter.TransactionSourceIds, id)
	}
	return filter, nil
}

func runExpenses(c *client.Client, pageSize int, flags expenseListFlags) {
	filter, err := flags.resolve(c)
	if err != nil {
		exitErr(err)
	}
	warnRejectedExpenses(c, pageSize)

	for _, e := range listed(c.ListAllExpenses(pageSize, flags.search, filter)) {
		fmt.Printf("%.2f %s\t%s\t%s\t%s\t%s\t%s\t%.2f\t%s\n", e.Total, e.Currency.ShortName, e.Category, e.SupplierName,
			e.DocumentRef(), dateOnly(e.PurchaseDate), e.DeductibilityShort(), e.DeductibleLocalTotal, e.UniqueCode)
	}
}

func warnRejectedExpenses(c *client.Client, pageSize int) {
	rejected, err := c.ListAllRejectedDocuments(pageSize)
	if lookupErr(err) != nil || len(rejected) == 0 {
		return
	}
	fmt.Fprintf(os.Stderr, "⚠️  %d rejected expense document(s):\n", len(rejected))
	for _, r := range rejected {
		fmt.Fprintf(os.Stderr, "   • %s - %s (%s, ID: %s)\n", r.Name(), r.Reason(), r.ActionText(), r.DocumentUniqueCode)
	}
	fmt.Fprintln(os.Stderr)
}

func listRejectedExpenses(c *client.Client, pageSize int) {
	for _, r := range listed(c.ListAllRejectedDocuments(pageSize)) {
		fmt.Printf("%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.Name(), r.Reason(), r.DocumentUniqueCode, r.ActionText(),
			strOrEmpty(r.PartyName), money(r.Total, r.CurrencyCode), dateOnly(r.UploadedOn))
	}
}

func money(total *float64, currency *string) string {
	if total == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprintf("%.2f %s", *total, strOrEmpty(currency)))
}

func listExpenseFilters(c *client.Client) {
	opts, err := c.GetExpenseFilterOptions()
	if err != nil {
		exitErr(err)
	}
	for _, o := range opts.CategoryGroups {
		fmt.Printf("category\t%d\t%s\t%s\n", o.Id, o.Code, o.Name)
	}
	for _, o := range opts.Sources {
		fmt.Printf("source\t%d\t%s\t%s\n", o.Id, o.Code, o.Name)
	}
	for _, d := range client.ExpenseDeductibilities {
		fmt.Printf("deductibility\t\t%s\t%s\n", strings.ToLower(d), d)
	}
}

func showExpense(c *client.Client, pageSize int, code string) {
	e, err := c.FindExpenseByCode(pageSize, code)
	if err != nil {
		exitErr(err)
	}
	fmt.Printf("Expense: %s\n", e.UniqueCode)
	fmt.Printf("Supplier: %s\n", e.SupplierName)
	fmt.Printf("Date: %s\n", dateOnly(e.PurchaseDate))
	fmt.Printf("Category: %s\n", e.Category)
	if e.PrimaryCategoryGroupName != "" {
		fmt.Printf("Category group: %s (%s)\n", e.PrimaryCategoryGroupName, e.PrimaryCategoryGroupCode)
	}
	if e.TransactionSourceName != "" {
		fmt.Printf("Source: %s\n", e.TransactionSourceName)
	}
	fmt.Printf("Total: %.2f %s\n", e.Total, e.Currency.ShortName)
	if e.ExpenseLocalAmount != nil {
		fmt.Printf("Local total: %.2f %s\n", e.ExpenseLocalAmount.Total, e.ExpenseLocalAmount.Currency.ShortName)
	}
	fmt.Printf("Deductibility: %s (%s)\n", e.Deductibility, e.DeductibilityShort())
	fmt.Printf("Deductible: %.2f RON\n", e.DeductibleLocalTotal)
	if reason := strOrEmpty(e.DeductionReason); reason != "" {
		fmt.Printf("Reason: %s\n", reason)
	}
	if e.IsLimited {
		fmt.Println("Limited: counts against the 2% of profit protocol allowance, see solo-cli taxes")
	}
	if a := e.Amortization; a != nil {
		fmt.Printf("Amortization: %d months, %.2f RON per month, %s to %s\n", a.Months, a.MonthlyTotal, dateOnly(a.FirstDeductionOn), dateOnly(a.LastDeductionOn))
	}
	if ref := e.DocumentRef(); ref != "" {
		fmt.Printf("Document: %s\n", ref)
	}

	d, err := c.GetExpenseDeductibility(e.UniqueCode)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: deductibility breakdown unavailable: %v\n", err)
		return
	}
	for _, r := range d.Rates {
		fmt.Printf("Rate %s%%: gross %.2f RON, deductible %.2f RON\n", strconv.FormatFloat(r.Percentage, 'f', -1, 64), r.Gross, r.Deductible)
		for _, cat := range r.Categories {
			line := fmt.Sprintf("  %s %s: %.2f RON", cat.Code, cat.Name, cat.Gross)
			if reason := strOrEmpty(cat.Reason); reason != "" {
				line += " (" + reason + ")"
			}
			fmt.Println(line)
		}
	}
}

func downloadExpenseDocument(args []string) {
	flags, err := parseCmdFlags(args)
	if err != nil {
		exitErr(err)
	}
	original := false
	var rest []string
	for _, a := range flags.Args {
		if a == "--original" {
			original = true
			continue
		}
		rest = append(rest, a)
	}
	if len(rest) != 1 {
		exitErr(fmt.Errorf("missing document code\nUsage: solo-cli expenses download <code> [--original] [-o path] [-f]"))
	}
	code := strings.TrimSpace(rest[0])
	if original && !isFindoc(code) && !isExpenseCode(code) {
		exitErr(fmt.Errorf("--original needs a findoc_ or exp_ code"))
	}
	c, cfg := setupClient()

	if isExpenseCode(code) {
		e, err := c.FindExpenseByCode(cfg.PageSize, code)
		if err != nil {
			exitErr(err)
		}
		if e.DocumentRef() == "" {
			exitErr(fmt.Errorf("expense %s has no document", code))
		}
		code = e.DocumentRef()
		if original && !isFindoc(code) {
			exitErr(fmt.Errorf("expense %s has no original file", e.UniqueCode))
		}
	}

	if !isFindoc(code) {
		if findoc := resolveFindoc(c, cfg.PageSize, code); findoc != "" {
			code = findoc
		}
	}

	fmt.Fprintf(os.Stderr, "Downloading expense document %s...\n", code)
	if !isFindoc(code) {
		f, err := c.DownloadFinancialDocument(code)
		if err != nil {
			exitErr(fmt.Errorf("%w\nSOLO.ro now serves documents by their findoc_ code, take it from solo-cli expenses, queue, expenses rejected or revenues queue", err))
		}
		if err := saveDownload(f, code, flags); err != nil {
			exitErr(err)
		}
		return
	}

	base := code
	if info, err := c.GetProcessingDocumentFile(code); err == nil && info.FileName != "" {
		base = strings.TrimSuffix(info.FileName, filepath.Ext(info.FileName))
	}
	f, err := c.DownloadProcessingDocument(code, original)
	if err != nil {
		exitErr(err)
	}
	if err := saveDownload(f, base, flags); err != nil {
		exitErr(err)
	}
}

func resolveFindoc(c *client.Client, pageSize int, documentCode string) string {
	if e, err := c.FindExpenseByDocumentCode(pageSize, documentCode); err == nil && e != nil && e.FindocsDocumentCode != "" {
		return e.FindocsDocumentCode
	}
	if queue, err := c.ListAllQueuedRevenues(pageSize, ""); lookupErr(err) == nil {
		for _, q := range queue {
			if q.DocumentCode == documentCode && q.DocumentUniqueCode != "" {
				return q.DocumentUniqueCode
			}
		}
	}
	if rejected, err := c.ListAllRejectedRevenues(pageSize); lookupErr(err) == nil {
		for _, r := range rejected {
			if r.DocumentCode == documentCode && r.DocumentUniqueCode != "" {
				return r.DocumentUniqueCode
			}
		}
	}
	return ""
}

func isFindoc(code string) bool {
	return strings.HasPrefix(code, "findoc_")
}

func isExpenseCode(code string) bool {
	return strings.HasPrefix(code, "exp_")
}

const queueUsage = "Usage: solo-cli queue [delete <code> [-y]]"

func runQueueCmd(args []string) {
	if len(args) == 0 {
		withPagedClient(runQueue)
		return
	}
	switch args[0] {
	case "delete", "del", "rm":
		flags, err := parseCmdFlags(args[1:])
		if err != nil {
			exitErr(err)
		}
		if len(flags.Args) != 1 {
			exitErr(fmt.Errorf("missing document code\nUsage: solo-cli queue delete <code> [-y]"))
		}
		code := strings.TrimSpace(flags.Args[0])
		if _, err := strconv.Atoi(code); err == nil {
			exitErr(fmt.Errorf("expense documents are now identified by their findoc_ code, see solo-cli queue and solo-cli expenses rejected"))
		}
		c, cfg := setupClient()
		if err := deleteExpenseDocument(c, cfg.PageSize, code, flags.Yes); err != nil {
			exitErr(err)
		}
	default:
		exitErr(fmt.Errorf("unknown queue subcommand %q\n%s", args[0], queueUsage))
	}
}

func runQueue(c *client.Client, pageSize int) {
	for _, q := range listed(c.ListAllProcessingDocuments(pageSize, "")) {
		overdue := ""
		if q.IsOverdue() {
			overdue = "OVERDUE"
		}
		fmt.Printf("%s\t%d days\t%s\t%s\t%s\t%s\t%s\t%s\n", q.Name(), q.DaysWaiting, overdue, q.DocumentUniqueCode,
			sourceLabel(q.DocumentSourceCode), strOrEmpty(q.PartyName), money(q.Total, q.CurrencyCode), dateOnly(q.EstimatedReadyOn))
	}
}

func sourceLabel(code string) string {
	switch code {
	case client.ProcessingSourceUpload:
		return "upload"
	case client.ProcessingSourceEFactura:
		return "e-Factura"
	}
	return code
}

var errEFacturaDelete = errors.New("SOLO.ro processes e-Factura documents from ANAF itself and does not let them be deleted")

func deleteExpenseDocument(c *client.Client, pageSize int, code string, yes bool) error {
	name, err := findExpenseDocument(c, pageSize, code)
	if err != nil {
		return err
	}
	if err := confirm(fmt.Sprintf("Delete expense document %s (%s)?", name, code), yes); err != nil {
		return err
	}
	if err := c.DeleteProcessingDocument(code); err != nil {
		return err
	}
	fmt.Println("Document deleted")
	return nil
}

func findExpenseDocument(c *client.Client, pageSize int, code string) (string, error) {
	queue, err := c.ListAllProcessingDocuments(pageSize, "")
	if err := lookupErr(err); err != nil {
		return "", err
	}
	for _, q := range queue {
		if q.DocumentUniqueCode == code {
			if q.IsEFactura() {
				return "", fmt.Errorf("%s is an e-Factura document, %w", q.Name(), errEFacturaDelete)
			}
			return q.Name(), nil
		}
	}
	rejected, err := c.ListAllRejectedDocuments(pageSize)
	if err := lookupErr(err); err != nil {
		return "", err
	}
	for _, r := range rejected {
		if r.DocumentUniqueCode == code {
			if r.IsEFactura() {
				return "", fmt.Errorf("%s is an e-Factura document, %w", r.Name(), errEFacturaDelete)
			}
			return r.Name(), nil
		}
	}
	return "", fmt.Errorf("no queued or rejected expense document %s, see solo-cli queue and solo-cli expenses rejected", code)
}

func printDocumentCounts(c *client.Client) {
	if s, err := c.GetProcessingSummary(); err == nil {
		fmt.Printf("Expense documents processing: %d (%d uploaded, %d e-Factura)\n", s.TotalDocuments,
			s.Count(client.ProcessingSourceUpload), s.Count(client.ProcessingSourceEFactura))
	}
	if r, err := c.GetRejectedSummary(); err == nil {
		fmt.Printf("Rejected expense documents: %d to resolve, %d informational\n", r.ToResolve, r.JustSoYouKnow)
	}
}

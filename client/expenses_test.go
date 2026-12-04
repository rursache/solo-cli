package client

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

const processedExpenseJSON = `{"UniqueCode":"exp_1","DocumentCode":"doc_1","DocumentMimeType":"application/pdf","FindocsDocumentCode":"findoc_1",
	"SupplierName":"Laptop SRL","PurchaseDate":"2026-02-10T00:00:00+02:00","Category":"Electronice","PrimaryCategory":"Electronice","CategoryCount":1,
	"PrimaryCategoryCode":"29","PrimaryCategoryGroupCode":"21","PrimaryCategoryGroupName":"Mijloace fixe","TransactionSourceCode":"spvdoc",
	"TransactionSourceName":"e-Factura","Total":3600.00,"Deductibility":"Amortizare","DeductionReason":null,"IsLimited":false,
	"DeductibilityKind":"Amortization","DeductiblePercentage":null,"DeductibleLocalTotal":0,
	"Currency":{"Id":1,"Code":"RON","Name":"Leu","ShortName":"lei","IsDefault":true},"ExpenseLocalAmount":{"Total":3600.00,"Currency":{"ShortName":"lei"}},
	"Amortization":{"Months":36,"MonthlyTotal":100.00,"FirstDeductionOn":"2026-02-28T00:00:00+02:00","LastDeductionOn":"2029-01-31T00:00:00+02:00"}}`

func TestListExpensesProcessedRequest(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/proxy/accounting/expenses/processed" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if !strings.HasSuffix(r.Header.Get("Referer"), "/expenses") {
			t.Errorf("referer = %q", r.Header.Get("Referer"))
		}
		body, _ := io.ReadAll(r.Body)
		want := `{"SearchText":"laptop","StartIndex":30,"MaxResults":30,"SortBy":"","SortAsc":true,"Deductibilities":["Amortization"],"CategoryGroupIds":[],"TransactionSourceIds":[2],"FiscalYears":[2026]}`
		if string(body) != want {
			t.Errorf("body = %s\nwant  %s", body, want)
		}
		w.Write([]byte(`{"Items":[` + processedExpenseJSON + `],"TotalResults":null}`))
	}))

	resp, err := c.ListExpenses(30, 30, "laptop", ExpenseFilter{Deductibilities: []string{"Amortization"}, TransactionSourceIds: []int{2}, FiscalYears: []int{2026}})
	if err != nil || len(resp.Items) != 1 || resp.TotalResults != nil {
		t.Fatalf("ListExpenses: %v, %+v", err, resp)
	}
	e := resp.Items[0]
	if e.FindocsDocumentCode != "findoc_1" || e.DocumentRef() != "findoc_1" || e.TransactionSourceCode != "spvdoc" || e.PrimaryCategoryGroupName != "Mijloace fixe" {
		t.Errorf("expense = %+v", e)
	}
	if e.DeductiblePercentage != nil || e.Amortization == nil || e.Amortization.Months != 36 || e.Amortization.MonthlyTotal != 100.00 {
		t.Errorf("amortization not decoded: %+v", e.Amortization)
	}
	if got := e.DeductibilityShort(); got != "Amortization 36 months" {
		t.Errorf("DeductibilityShort = %q", got)
	}
}

func TestListExpensesEmptyFilterSendsArrays(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		for _, k := range []string{"Deductibilities", "CategoryGroupIds", "TransactionSourceIds", "FiscalYears"} {
			if v, ok := body[k].([]any); !ok || len(v) != 0 {
				t.Errorf("%s = %#v, want []", k, body[k])
			}
		}
		w.Write([]byte(`{"Items":[]}`))
	}))
	if _, err := c.ListExpenses(0, 10, "", ExpenseFilter{}); err != nil {
		t.Fatal(err)
	}
}

func TestExpenseDeductibilityShort(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	doc := "doc_9"
	for _, tc := range []struct {
		e    Expense
		want string
	}{
		{Expense{DeductibilityKind: "Full", DeductiblePercentage: f(100)}, "Full 100%"},
		{Expense{DeductibilityKind: "Partial", DeductiblePercentage: f(50)}, "Partial 50%"},
		{Expense{DeductibilityKind: "Amortization"}, "Amortization"},
		{Expense{DeductiblePercentage: f(12.5)}, "12.5%"},
		{Expense{Deductibility: "Deductibilă 0%"}, "Deductibilă 0%"},
	} {
		if got := tc.e.DeductibilityShort(); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.e, got, tc.want)
		}
	}
	if got := (Expense{DocumentCode: &doc}).DocumentRef(); got != "doc_9" {
		t.Errorf("DocumentRef without findoc = %q", got)
	}
}

func TestGetExpenseFilterOptionsAndDeductibility(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/proxy/accounting/expenses/filter-options":
			w.Write([]byte(`{"CategoryGroups":[{"Id":25,"Code":"34","Name":"Protocol"}],"Sources":[{"Id":2,"Code":"spvdoc","Name":"e-Factura"}],"HasAmortizedExpenses":true}`))
		case "/proxy/accounting/expenses/exp_1/deductibility":
			w.Write([]byte(`{"Rates":[{"Percentage":100,"Gross":200.00,"Deductible":200.00,"Categories":[{"Code":"29","Name":"Electronice","Gross":200.00,"Reason":null,"IsLimited":false}]}]}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	opts, err := c.GetExpenseFilterOptions()
	if err != nil || len(opts.CategoryGroups) != 1 || opts.CategoryGroups[0].Id != 25 || opts.Sources[0].Code != "spvdoc" || !opts.HasAmortizedExpenses {
		t.Errorf("filter options = %+v, %v", opts, err)
	}
	d, err := c.GetExpenseDeductibility("exp_1")
	if err != nil || len(d.Rates) != 1 || d.Rates[0].Deductible != 200.00 || d.Rates[0].Categories[0].Name != "Electronice" {
		t.Errorf("deductibility = %+v, %v", d, err)
	}
	if _, err := c.GetExpenseDeductibility(" "); err == nil {
		t.Error("empty code must fail before any request")
	}
}

func TestFindExpenseByCodePages(t *testing.T) {
	pages := 0
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req expenseListRequest
		json.NewDecoder(r.Body).Decode(&req)
		pages++
		if req.StartIndex == 0 {
			w.Write([]byte(`{"Items":[{"UniqueCode":"exp_a"}]}`))
			return
		}
		w.Write([]byte(`{"Items":[{"UniqueCode":"exp_b","SupplierName":"Found"}]}`))
	}))
	e, err := c.FindExpenseByCode(1, "exp_b")
	if err != nil || e.SupplierName != "Found" || pages != 2 {
		t.Fatalf("FindExpenseByCode = %+v, %v after %d pages", e, err, pages)
	}
}

func TestFindExpenseByCodeMissing(t *testing.T) {
	c := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"Items":[{"UniqueCode":"exp_a"}]}`))
	}))
	if _, err := c.FindExpenseByCode(10, "exp_zzz"); err == nil || !strings.Contains(err.Error(), "no expense with code exp_zzz") {
		t.Errorf("err = %v", err)
	}
}

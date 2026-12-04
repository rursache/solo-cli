//go:build live

package client

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func assertSchema(t *testing.T, raw json.RawMessage, typ reflect.Type, path string) {
	t.Helper()
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Errorf("%s: payload is not a JSON object: %v", path, err)
		return
	}

	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		tag := strings.Split(f.Tag.Get("json"), ",")[0]
		if tag == "" || tag == "-" {
			continue
		}

		val, present := obj[tag]
		if !present {
			if f.Type.Kind() != reflect.Ptr {
				t.Errorf("%s: required field %q missing from live payload (schema drift)", path, tag)
			}
			continue
		}

		ft := f.Type
		if ft.Kind() == reflect.Ptr {
			ft = ft.Elem()
		}
		if ft.Kind() == reflect.Struct && string(val) != "null" {
			assertSchema(t, val, ft, path+"."+tag)
		}
	}
}

type rawItems struct {
	Items []json.RawMessage `json:"Items"`
}

func fetchRawList(t *testing.T, c *Client, path, referer string) []json.RawMessage {
	t.Helper()
	return fetchRawListBody(t, c, path, referer, newListRequest(0, 3, ""))
}

func fetchRawListBody(t *testing.T, c *Client, path, referer string, body any) []json.RawMessage {
	t.Helper()
	var raw json.RawMessage
	if err := c.doJSON("POST", path, referer, body, &raw); err != nil {
		t.Fatalf("fetching %s: %v", path, err)
	}
	var list rawItems
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("%s: no Items array in payload: %v", path, err)
	}
	return list.Items
}

func TestLiveSchemaSummary(t *testing.T) {
	c := liveClient(t)

	var raw json.RawMessage
	if err := c.doJSON("GET", "/proxy/accounting/dashboard/summary", "/dashboard", nil, &raw); err != nil {
		t.Fatal(err)
	}
	assertSchema(t, raw, reflect.TypeOf(Summary{}), "summary")
}

func TestLiveSchemaRevenues(t *testing.T) {
	c := liveClient(t)

	items := fetchRawList(t, c, "/proxy/accounting/revenues/list", "/revenues")
	if len(items) == 0 {
		t.Skip("no revenues on account, cannot check item schema")
	}
	assertSchema(t, items[0], reflect.TypeOf(Revenue{}), "revenue")
}

func TestLiveSchemaExpenses(t *testing.T) {
	c := liveClient(t)

	items := fetchRawListBody(t, c, "/proxy/accounting/expenses/processed", "/expenses", newExpenseListRequest(0, 30, "", ExpenseFilter{}))
	if len(items) == 0 {
		t.Skip("no expenses on account, cannot check item schema")
	}
	assertSchema(t, items[0], reflect.TypeOf(Expense{}), "expense")
	for _, raw := range items {
		var probe struct{ Amortization json.RawMessage }
		json.Unmarshal(raw, &probe)
		if len(probe.Amortization) > 0 && string(probe.Amortization) != "null" {
			assertSchema(t, probe.Amortization, reflect.TypeOf(ExpenseAmortization{}), "expense.Amortization")
			break
		}
	}

	var opts json.RawMessage
	if err := c.doJSON("GET", "/proxy/accounting/expenses/filter-options", "/expenses", nil, &opts); err != nil {
		t.Fatal(err)
	}
	assertSchema(t, opts, reflect.TypeOf(ExpenseFilterOptions{}), "filterOptions")
	var lists struct{ CategoryGroups, Sources []json.RawMessage }
	json.Unmarshal(opts, &lists)
	for name, items := range map[string][]json.RawMessage{"CategoryGroups": lists.CategoryGroups, "Sources": lists.Sources} {
		if len(items) > 0 {
			assertSchema(t, items[0], reflect.TypeOf(ExpenseFilterOption{}), "filterOptions."+name)
		}
	}

	var e Expense
	json.Unmarshal(items[0], &e)
	var ded json.RawMessage
	if err := c.doJSON("GET", "/proxy/accounting/expenses/"+e.UniqueCode+"/deductibility", "/expenses", nil, &ded); err != nil {
		t.Fatalf("deductibility of %s: %v", e.UniqueCode, err)
	}
	assertSchema(t, ded, reflect.TypeOf(ExpenseDeductibility{}), "deductibility")
}

func TestLiveSchemaProcessingDocuments(t *testing.T) {
	c := liveClient(t)

	queued := fetchRawListBody(t, c, "/api/processing-documents/list", "/expenses", processingRequest{MaxResults: 3, SortAsc: true})
	if len(queued) > 0 {
		assertSchema(t, queued[0], reflect.TypeOf(ProcessingDocument{}), "processing")
	} else {
		t.Log("queue empty, item schema not checked")
	}

	rejected := fetchRawListBody(t, c, "/api/processing-documents/rejected", "/expenses", struct{ StartIndex, MaxResults int }{0, 3})
	if len(rejected) > 0 {
		assertSchema(t, rejected[0], reflect.TypeOf(RejectedDocument{}), "rejected")
	} else {
		t.Log("no rejected expense documents, item schema not checked")
	}

	for path, typ := range map[string]reflect.Type{
		"/api/processing-documents/summary":          reflect.TypeOf(ProcessingSummary{}),
		"/api/processing-documents/rejected-summary": reflect.TypeOf(RejectedSummary{}),
	} {
		var raw json.RawMessage
		if err := c.doJSON("GET", path, "/expenses", nil, &raw); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		assertSchema(t, raw, typ, path)
	}

	all, err := c.ListAllProcessingDocuments(100, "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := c.GetProcessingSummary()
	if err != nil {
		t.Fatal(err)
	}
	if s.TotalDocuments != len(all) {
		t.Errorf("processing summary says %d documents, the list has %d", s.TotalDocuments, len(all))
	}
	bySource := 0
	for _, b := range s.BySource {
		bySource += b.Count
	}
	if bySource != s.TotalDocuments {
		t.Errorf("BySource adds up to %d, TotalDocuments is %d", bySource, s.TotalDocuments)
	}

	rejectedAll, err := c.ListAllRejectedDocuments(100)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := c.GetRejectedSummary()
	if err != nil {
		t.Fatal(err)
	}
	if rs.Total() != len(rejectedAll) {
		t.Errorf("rejected summary says %d documents, the list has %d", rs.Total(), len(rejectedAll))
	}

	if len(all) > 0 {
		var raw json.RawMessage
		if err := c.doJSON("GET", "/api/processing-documents/"+all[0].DocumentUniqueCode+"/file", "/expenses", nil, &raw); err != nil {
			t.Fatal(err)
		}
		assertSchema(t, raw, reflect.TypeOf(ProcessingDocumentFile{}), "processingFile")
	}
}

func TestLiveSchemaEFactura(t *testing.T) {
	c := liveClient(t)

	items := fetchRawList(t, c, "/proxy/accounting/e-invoice/list-expenses", "/e-factura")
	if len(items) == 0 {
		t.Skip("no e-factura documents, cannot check item schema")
	}
	assertSchema(t, items[0], reflect.TypeOf(EFactura{}), "efactura")
}

func TestLiveSchemaCompany(t *testing.T) {
	c := liveClient(t)

	id, err := c.DiscoverCompanyID()
	if err != nil {
		t.Fatalf("DiscoverCompanyID: %v", err)
	}

	var raw json.RawMessage
	path := "/proxy/accounting/company/basic-profile/company_" + id
	if err := c.doJSON("GET", path, "/settings", nil, &raw); err != nil {
		t.Fatal(err)
	}
	assertSchema(t, raw, reflect.TypeOf(CompanyInfoResponse{}), "companyResponse")

	var resp struct {
		Data json.RawMessage `json:"Data"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil || string(resp.Data) == "" || string(resp.Data) == "null" {
		t.Fatalf("company response has no Data object: %v", err)
	}
	assertSchema(t, resp.Data, reflect.TypeOf(CompanyInfo{}), "company")
}

func TestLiveSchemaCAENCodes(t *testing.T) {
	c := liveClient(t)

	id, err := c.DiscoverCompanyID()
	if err != nil {
		t.Fatalf("DiscoverCompanyID: %v", err)
	}

	var raw []json.RawMessage
	if err := c.doJSON("GET", "/proxy/accounting/company/caen-codes/company_"+id, "/settings", nil, &raw); err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Skip("no CAEN codes on account")
	}
	assertSchema(t, raw[0], reflect.TypeOf(CAENCode{}), "caen")

	codes, err := c.GetCAENCodes(id)
	if err != nil {
		t.Fatal(err)
	}
	primaries := 0
	for _, code := range codes {
		if code.IsPrimary {
			primaries++
		}
	}
	if primaries != 1 {
		t.Errorf("primary CAEN codes = %d, want exactly 1", primaries)
	}
}

func TestLiveYearParameterRespected(t *testing.T) {
	c := liveClient(t)

	current, err := c.GetSummary()
	if err != nil {
		t.Fatal(err)
	}
	lastYear := current.Year - 1

	s, err := c.GetSummaryForYear(lastYear)
	if err != nil {
		t.Fatalf("GetSummaryForYear(%d): %v", lastYear, err)
	}
	if s.Year != lastYear {
		t.Errorf("requested year %d, API returned %d", lastYear, s.Year)
	}
}

func TestLiveCountsSchemaAndConsistency(t *testing.T) {
	c := liveClient(t)

	summary, err := c.GetSummary()
	if err != nil {
		t.Fatal(err)
	}

	var raw json.RawMessage
	if err := c.doJSON("GET", "/proxy/accounting/revenues/summary", "/", nil, &raw); err != nil {
		t.Fatal(err)
	}
	assertSchema(t, raw, reflect.TypeOf(RevenueCounts{}), "revenueCounts")

	if _, err := c.GetRevenueCounts(0); err != nil {
		t.Fatalf("GetRevenueCounts: %v", err)
	}
	t.Logf("dashboard awaiting review: revenues %d, expenses %d", summary.RevenuesAwaitingReview, summary.ExpensesAwaitingReview)
}

func TestLiveListTotals(t *testing.T) {
	c := liveClient(t)

	ef, err := c.ListEFactura(0, 3, "")
	if err != nil {
		t.Fatal(err)
	}
	if ef.TotalResults != nil && *ef.TotalResults != len(ef.Items) {
		t.Errorf("e-Factura TotalResults %d for a page of %d, it no longer is the page length", *ef.TotalResults, len(ef.Items))
	}

	rev, err := c.ListRevenues(0, 3, "")
	if err != nil {
		t.Fatal(err)
	}
	exp, err := c.ListExpenses(0, 3, "", ExpenseFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for name, total := range map[string]*int{"revenues": rev.TotalResults, "expenses": exp.TotalResults} {
		if total != nil {
			t.Logf("%s TotalResults is no longer null: %d", name, *total)
		}
	}
}

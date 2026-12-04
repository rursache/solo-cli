package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newAccountMock(t *testing.T) (*mockAPI, *[]string) {
	t.Helper()
	api := newMockAPI(t)
	target, _ := url.Parse(api.server.URL)
	proxy := httputil.NewSingleHostReverseProxy(target)
	var rateBodies []string

	startYear := time.Now().Year() - 2
	mux := http.NewServeMux()
	mux.HandleFunc("/dashboard", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<script>var Principal = { CompanyCode: "company_%s", CompanyStartYear: %d };</script>`, mockCompanyID, startYear)
	})
	mux.HandleFunc("/proxy/accounting/expenses/processed", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		api.mu.Lock()
		if api.bodies == nil {
			api.bodies = map[string][]string{}
		}
		api.bodies[r.URL.Path] = append(api.bodies[r.URL.Path], string(body))
		api.mu.Unlock()
		fmt.Fprint(w, `{"Items":[`+
			`{"UniqueCode":"exp_1","FindocsDocumentCode":"findoc_exp1","DocumentCode":"doc_exp1","SupplierName":"Hosting SRL","PurchaseDate":"2026-03-01T00:00:00+02:00","Total":99.99,"Category":"Servicii","Currency":{"ShortName":"RON"},"Deductibility":"Deductibilă 100%","DeductibilityKind":"Full","DeductiblePercentage":100,"DeductibleLocalTotal":99.99,"TransactionSourceName":"e-Factura","PrimaryCategoryGroupCode":"60","PrimaryCategoryGroupName":"Servicii"},`+
			`{"UniqueCode":"exp_2","FindocsDocumentCode":"findoc_exp2","DocumentCode":null,"SupplierName":"Cafe SRL","PurchaseDate":"2026-03-02T00:00:00+02:00","Total":10,"Category":"Protocol","Currency":{"ShortName":"RON"},"Deductibility":"Limitată la 2% din profitul contabil","DeductionReason":"Protocolul este deductibil în limita a 2% din profit","IsLimited":true,"DeductibilityKind":"Full","DeductiblePercentage":100,"DeductibleLocalTotal":10},`+
			`{"UniqueCode":"exp_3","FindocsDocumentCode":"","DocumentCode":null,"SupplierName":"Laptop SRL","PurchaseDate":"2026-02-10T00:00:00+02:00","Total":3600.00,"Category":"Electronice","Currency":{"ShortName":"RON"},"Deductibility":"Amortizare","DeductibilityKind":"Amortization","DeductiblePercentage":null,"DeductibleLocalTotal":0,"Amortization":{"Months":36,"MonthlyTotal":100.00,"FirstDeductionOn":"2026-02-28T00:00:00+02:00","LastDeductionOn":"2029-01-31T00:00:00+02:00"}}`+
			`]}`)
	})
	mux.HandleFunc("/proxy/accounting/expenses/exp_2/deductibility", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"Rates":[{"Percentage":100,"Gross":10,"Deductible":10,"Categories":[{"Code":"341","Name":"Protocol","Gross":10,"Reason":"limita de 2%","IsLimited":true}]}]}`)
	})
	mux.HandleFunc("/proxy/accounting/expenses/filter-options", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"CategoryGroups":[{"Id":25,"Code":"34","Name":"Protocol"},{"Id":30,"Code":"60","Name":"Servicii IT"},{"Id":31,"Code":"61","Name":"Servicii poștale"}],`+
			`"Sources":[{"Id":1,"Code":"rawdoc","Name":"Document încărcat de client"},{"Id":2,"Code":"spvdoc","Name":"e-Factura"},{"Id":4,"Code":"subscription","Name":"Factură abonament SOLO"}],"HasAmortizedExpenses":true}`)
	})
	mux.HandleFunc("/api/processing-documents/list", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"Items":[{"DocumentUniqueCode":"findoc_q42","OriginalFileName":"receipt.pdf","DocumentSourceCode":"falcon-raw","DaysWaiting":3,"Tier":"late","EstimatedReadyOn":"2026-06-10T00:00:00+03:00"}],"TotalResults":1}`)
	})
	mux.HandleFunc("/api/processing-documents/rejected", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"Items":[{"DocumentUniqueCode":"findoc_rej7","OriginalFileName":"blurry.jpg","DocumentSourceCode":"spv","AllowResubmit":false,"UploadedOn":"2026-05-02T08:00:00+03:00","PartyName":"Furnizor SA","Total":12.5,"CurrencyCode":"RON","ReasonShortDescription":"unreadable"}],"TotalResults":1}`)
	})
	mux.HandleFunc("/api/processing-documents/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/api/processing-documents/")
		switch {
		case rest == "findoc_exp1/file":
			fmt.Fprint(w, `{"Ok":true,"ErrorMessage":null,"DownloadUrl":"https://s3.example.com/x","FileName":"factura hosting.pdf","MimeType":"application/pdf"}`)
		case rest == "findoc_exp1/download":
			if r.URL.Query().Get("original") == "true" {
				w.Header().Set("Content-Type", "application/xml")
				fmt.Fprint(w, `<?xml version="1.0"?><Invoice/>`)
				return
			}
			w.Header().Set("Content-Type", "application/pdf")
			fmt.Fprint(w, "%PDF-1.4 findoc_exp1")
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/api/documents/tax-declarations", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"Documents":[
			{"TaxDeclarationType":"D212","ReportingPeriod":"2025","FiledOn":"2026-05-20T10:00:00+03:00","UniqueCode":"doc_d212","MimeType":"application/pdf","OriginalFileName":"D212_test.pdf"},
			{"TaxDeclarationType":"D300","ReportingPeriod":"august 2026","FiledOn":"2026-09-25T10:00:00+03:00","UniqueCode":"doc_d300","MimeType":"application/pdf","OriginalFileName":""}
		]}`)
	})
	mux.HandleFunc("/api/documents/registration-documents", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"Sections":[
			{"DocumentTypeCode":"trade_register","Documents":[{"UniqueCode":"doc_reg1","OriginalFileName":"certificat.pdf","DocumentTypeCode":"trade_register","MimeType":"application/pdf","ModifiedOn":"2024-01-10T09:00:00+02:00"}],"HasDocuments":true},
			{"DocumentTypeCode":"trade_certificate_vat","Documents":[],"HasDocuments":false},
			{"DocumentTypeCode":"trade_register_change","Documents":[
				{"UniqueCode":"doc_chg1","OriginalFileName":"modificare-1.pdf","DocumentTypeCode":"trade_register_change","MimeType":"application/pdf","ModifiedOn":"2025-02-01T09:00:00+02:00"},
				{"UniqueCode":"doc_chg2","OriginalFileName":"modificare-2.pdf","DocumentTypeCode":"trade_register_change","MimeType":"application/pdf","ModifiedOn":"2025-03-01T09:00:00+02:00"}],"HasDocuments":true}
		]}`)
	})
	mux.HandleFunc("/api/documents/download-bulk/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Referer") != api.server.URL+"/documents/company" {
			t.Errorf("bulk download referer %q", r.Header.Get("Referer"))
		}
		w.Header().Set("Content-Type", "application/zip")
		fmt.Fprint(w, "PK archive "+filepath.Base(r.URL.Path))
	})
	mux.HandleFunc("/proxy/accounting/company/basic-profile/company_"+mockCompanyID, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"Ok":true,"Data":{"Name":"Test PFA","Code1":"11111111","Code2":"F1/1/2026","Address":"Str. Exemplu 1","InvoiceMentions":"Capital social: 200 RON"}}`)
	})
	mux.HandleFunc("/proxy/accounting/company/update-settings", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		api.mu.Lock()
		api.listReqs[r.URL.Path] = append(api.listReqs[r.URL.Path], string(body))
		api.mu.Unlock()
		fmt.Fprint(w, `{"Ok":true,"Data":null,"ErrorCode":null,"ErrorMessage":null}`)
	})
	mux.HandleFunc("/api/documents/download/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/missing") {
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		fmt.Fprint(w, "%PDF-1.4 "+filepath.Base(r.URL.Path))
	})
	mux.HandleFunc("/api/financial-documents/download/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/doc_gone") {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write([]byte{0xFF, 0xD8, 0xFF, 0xE0})
	})
	mux.HandleFunc("/proxy/accounting/reports/cashflow-report/", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/proxy/accounting/reports/cashflow-report/company_"+mockCompanyID+"/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		fmt.Fprint(w, "%PDF-1.7 register "+filepath.Base(r.URL.Path))
	})
	mux.HandleFunc("/proxy/accounting/company/vies-profile/company_"+mockCompanyID, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"Data":{"Code3":"RO11111111","ViesProfileStatus":"VatRegistered","ViesWorkflowStatus":"None"},"Ok":true}`)
	})
	mux.HandleFunc("/proxy/accounting/bank-accounts/company_"+mockCompanyID, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"Id":1,"Bank":{"Id":1,"Name":"Test Bank"},"BankName":null,"IBAN":"RO00TEST0000000000000001","Currency":{"Code":"RON","ShortName":"lei"}},{"Id":2,"Bank":null,"BankName":"Custom Bank","IBAN":"RO00CUST0000000000000002","Currency":{"Code":"EUR"}}]`)
	})
	mux.HandleFunc("/proxy/accounting/subscription/summary", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"SubscriptionSummary":{"Subscription":{"Name":"Test Plan","Status":"Overdue","IsCollectionPaused":true,"NextBillingDate":"2027-01-01T00:00:00","ProductPrice":1000},"OverduePaymentSummary":{"Total":100,"PaymentCount":2},"DefaultCard":{"ExpiringMonth":8,"ExpiringYear":2099,"IsExpired":false,"LastDigits":"0000","CardBrand":"visa"}},"ChangeOptions":{"CurrentSubscription":{"Name":"Test Plan","BillingPeriod":"yearly"}},"ScheduledChange":null}`)
	})
	mux.HandleFunc("/proxy/accounting/subscription/benefits", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"HasProviderHostedHeadquarter":true}`)
	})
	mux.HandleFunc("/api/referral/campaign", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"ReferralCode":"test123","CurrentCampaign":{"ReferrerPrizeValue":100,"GuestPrizeValue":50,"IsTimeLimited":true,"StartDate":"2026-01-01T00:00:00","EndDate":"2026-12-31T00:00:00"}}`)
	})
	mux.HandleFunc("/api/referral/rewards", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"PendingWinnings":50,"EarnedWinnings":200}`)
	})
	mux.HandleFunc("/proxy/accounting/customers/list", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			SearchText string
			StartIndex int
		}
		json.NewDecoder(r.Body).Decode(&req)
		if req.StartIndex > 0 || req.SearchText == "nobody" {
			fmt.Fprint(w, `{"Items":[],"TotalResults":null}`)
			return
		}
		fmt.Fprint(w, `{"Items":[{"CustomerId":7,"Name":"Client SRL","Code1":"RO100","Code2":"J40/1/2020","Email":"client@example.com","Phone":null}],"TotalResults":null}`)
	})
	mux.HandleFunc("/proxy/accounting/utility/exchange-rates", func(w http.ResponseWriter, r *http.Request) {
		var body string
		json.NewDecoder(r.Body).Decode(&body)
		rateBodies = append(rateBodies, body)
		fmt.Fprint(w, `[{"FromCurrency":{"Id":2,"Code":"EUR","ShortName":"eur"},"ToCurrency":{"Id":1,"Code":"RON"},"RateValue":5,"RateDate":"2026-01-05T00:00:00+02:00"}]`)
	})
	mux.Handle("/", proxy)

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	api.server = server
	return api, &rateBodies
}

func (e *env) runIn(t *testing.T, api *mockAPI, dir string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(binPath, append([]string{"--config", e.configPath}, args...)...)
	cmd.Dir = dir
	ssoBase := strings.Replace(api.sso.URL, "127.0.0.1", "localhost", 1)
	cmd.Env = append(os.Environ(), "HOME="+e.home, "SOLO_API_BASE="+api.server.URL, "SOLO_SSO_BASE="+ssoBase)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatalf("running binary: %v", err)
	}
	return stdout.String(), stderr.String(), code
}

func expectOutputs(t *testing.T, e *env, api *mockAPI, dir string, cases map[string]string) {
	t.Helper()
	for args, want := range cases {
		out, errOut, code := e.runIn(t, api, dir, strings.Split(args, "|")...)
		if code != 0 || out != want {
			t.Errorf("%s: exit %d\nstdout %q\nwant   %q\nstderr %q", args, code, out, want, errOut)
		}
	}
}

func readIn(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return string(data)
}

func TestDocumentsCommands(t *testing.T) {
	api, _ := newAccountMock(t)
	e := newEnv(t, "good-password")
	dir := t.TempDir()

	expectOutputs(t, e, api, dir, map[string]string{
		"documents": "D212\t2025\t2026-05-20\tdoc_d212\nD300\taugust 2026\t2026-09-25\tdoc_d300\n",
		"docs|pfa": "Acte infiintare\tdoc_reg1\tcertificat.pdf\t2024-01-10\ttrade_register\n" +
			"Modificari PFA\tdoc_chg1\tmodificare-1.pdf\t2025-02-01\ttrade_register_change\n" +
			"Modificari PFA\tdoc_chg2\tmodificare-2.pdf\t2025-03-01\ttrade_register_change\n",
		"expenses": "99.99 RON\tServicii\tHosting SRL\tfindoc_exp1\t2026-03-01\tFull 100%\t99.99\texp_1\n" +
			"10.00 RON\tProtocol\tCafe SRL\tfindoc_exp2\t2026-03-02\tFull 100%\t10.00\texp_2\n" +
			"3600.00 RON\tElectronice\tLaptop SRL\t\t2026-02-10\tAmortization 36 months\t0.00\texp_3\n",
		"queue":             "receipt.pdf\t3 days\tOVERDUE\tfindoc_q42\tupload\t\t\t2026-06-10\n",
		"expenses|rejected": "blurry.jpg\tDe verificat: unreadable\tfindoc_rej7\tnot counted for taxes\tFurnizor SA\t12.50 RON\t2026-05-02\n",
		"expenses|filters": "category\t25\t34\tProtocol\ncategory\t30\t60\tServicii IT\ncategory\t31\t61\tServicii poștale\n" +
			"source\t1\trawdoc\tDocument încărcat de client\nsource\t2\tspvdoc\te-Factura\nsource\t4\tsubscription\tFactură abonament SOLO\n" +
			"deductibility\t\tfull\tFull\ndeductibility\t\tpartial\tPartial\ndeductibility\t\tnone\tNone\ndeductibility\t\tamortization\tAmortization\n",
	})

	_, errOut, _ := e.runIn(t, api, dir, "expenses")
	if !strings.Contains(errOut, "blurry.jpg - De verificat: unreadable (not counted for taxes, ID: findoc_rej7)") {
		t.Errorf("rejected warning must name the reason and code: %q", errOut)
	}
}

func TestExpenseShowAndFilters(t *testing.T) {
	api, _ := newAccountMock(t)
	e := newEnv(t, "good-password")
	dir := t.TempDir()

	out, errOut, code := e.runIn(t, api, dir, "expenses", "show", "exp_2")
	for _, want := range []string{
		"Expense: exp_2\n", "Supplier: Cafe SRL\n", "Deductibility: Limitată la 2% din profitul contabil (Full 100%)\n",
		"Deductible: 10.00 RON\n", "Reason: Protocolul este deductibil în limita a 2% din profit\n", "Limited: counts against the 2% of profit",
		"Document: findoc_exp2\n", "Rate 100%: gross 10.00 RON, deductible 10.00 RON\n", "  341 Protocol: 10.00 RON (limita de 2%)\n",
	} {
		if code != 0 || !strings.Contains(out, want) {
			t.Errorf("expenses show missing %q: %d\n%s\n%s", want, code, out, errOut)
		}
	}
	if _, errOut, code := e.runIn(t, api, dir, "expenses", "show", "exp_404"); code != 1 || !strings.Contains(errOut, "no expense with code exp_404") {
		t.Errorf("unknown expense: %d %q", code, errOut)
	}
	out, _, _ = e.runIn(t, api, dir, "expenses", "show", "exp_3")
	if !strings.Contains(out, "Amortization: 36 months, 100.00 RON per month, 2026-02-28 to 2029-01-31\n") {
		t.Errorf("amortization missing:\n%s", out)
	}

	for want, args := range map[string][]string{
		`"FiscalYears":[2025,2026]`:                    {"expenses", "--year", "2025,2026"},
		`"Deductibilities":["Partial","Amortization"]`: {"expenses", "--deductibility", "partial", "--deductibility=AMORTIZATION"},
		`"CategoryGroupIds":[25,30]`:                   {"expenses", "--category", "34", "--category", "servicii it"},
		`"CategoryGroupIds":[31]`:                      {"expenses", "--category", "postale"},
		`"TransactionSourceIds":[2,1,4]`:               {"expenses", "--source", "efactura,upload", "--source", "Abonament"},
		`"SearchText":"hosting"`:                       {"expenses", "--search", "hosting"},
	} {
		api.mu.Lock()
		api.bodies = nil
		api.mu.Unlock()
		if _, errOut, code := e.runIn(t, api, dir, args...); code != 0 {
			t.Errorf("%v: exit %d, %q", args, code, errOut)
			continue
		}
		api.mu.Lock()
		bodies := strings.Join(api.bodies["/proxy/accounting/expenses/processed"], "\n")
		api.mu.Unlock()
		if !strings.Contains(bodies, want) {
			t.Errorf("%v: request body %s, want %s", args, bodies, want)
		}
	}

	for want, args := range map[string][]string{
		`expense category "servicii" matches Servicii IT, Servicii poștale`: {"expenses", "--category", "servicii"},
		`no expense source "fax"`: {"expenses", "--source", "fax"},
	} {
		if out, errOut, code := e.runIn(t, api, dir, args...); code != 1 || out != "" || !strings.Contains(errOut, want) {
			t.Errorf("%v: exit %d, out %q, stderr %q", args, code, out, errOut)
		}
	}
}

func TestAccountArgumentErrors(t *testing.T) {
	api, _ := newAccountMock(t)
	e := newEnv(t, "good-password")
	for want, args := range map[string][]string{
		`unknown documents subcommand "bogus"`: {"documents", "bogus"},
		`unknown expenses subcommand "bogus"`:  {"expenses", "bogus"},
		`unknown expenses subcommand "-h"`:     {"expenses", "-h"},
		`unexpected argument "x"`:              {"expenses", "rejected", "x"},
		`invalid deductibility "mixed"`:        {"expenses", "--deductibility", "mixed"},
		`invalid year "20x6"`:                  {"expenses", "--year", "20x6"},
		`--category needs a value`:             {"expenses", "--category"},
		`unexpected argument "--bogus"`:        {"expenses", "--bogus"},
		"needs one expense code":               {"expenses", "show"},
		"--original needs a findoc_ or exp_":   {"expenses", "download", "doc_x", "--original"},
		`unexpected argument "extra"`:          {"documents", "pfa", "extra"},
		`unknown company subcommand "more"`:    {"company", "more"},
		`unexpected argument "now"`:            {"company", "mentions", "clear", "now"},
		"company mentions set needs the text":  {"company", "mentions", "set", "-y"},
		"needs one section type":               {"documents", "pfa", "download"},
	} {
		out, errOut, code := e.runIn(t, api, t.TempDir(), args...)
		if code != 1 || out != "" || !strings.Contains(errOut, want) {
			t.Errorf("%v: exit %d, out %q, stderr %q", args, code, out, errOut)
		}
	}
	if hits := api.ssoHits.Load(); hits != 0 {
		t.Errorf("argument errors signed in %d times", hits)
	}
}

func TestDocumentDownloads(t *testing.T) {
	api, _ := newAccountMock(t)
	e := newEnv(t, "good-password")
	dir := t.TempDir()

	out, errOut, code := e.runIn(t, api, dir, "documents", "download", "doc_d212")
	if code != 0 || out != "D212_test.pdf\n" || readIn(t, dir, "D212_test.pdf") != "%PDF-1.4 doc_d212" {
		t.Fatalf("documents download: %d %q %q", code, out, errOut)
	}
	_, errOut, code = e.runIn(t, api, dir, "documents", "download", "doc_d212")
	if code != 1 || !strings.Contains(errOut, "already exists") || !strings.Contains(errOut, "--force") {
		t.Errorf("overwrite must be refused: %d %q", code, errOut)
	}
	if out, _, code := e.runIn(t, api, dir, "documents", "download", "doc_d212", "-f"); code != 0 || out != "D212_test.pdf\n" {
		t.Errorf("--force: %d %q", code, out)
	}

	if out, _, code := e.runIn(t, api, dir, "docs", "dl", "doc_d300"); code != 0 || out != "D300 august 2026.pdf\n" {
		t.Errorf("declaration without file name: %d %q", code, out)
	}
	if out, _, code := e.runIn(t, api, dir, "documents", "download", "doc_reg1"); code != 0 || out != "certificat.pdf\n" {
		t.Errorf("pfa download: %d %q", code, out)
	}
	if out, _, code := e.runIn(t, api, dir, "documents", "download", "doc_other", "-o", "custom.pdf"); code != 0 || out != "custom.pdf\n" || readIn(t, dir, "custom.pdf") != "%PDF-1.4 doc_other" {
		t.Errorf("-o: %d %q", code, out)
	}
	if out, errOut, code := e.runIn(t, api, dir, "documents", "download", "missing"); code != 1 || out != "" || !strings.Contains(errOut, "empty file") {
		t.Errorf("empty answer must fail: %d %q %q", code, out, errOut)
	}
	if _, errOut, code := e.runIn(t, api, dir, "documents", "download"); code != 1 || !strings.Contains(errOut, "missing document code") {
		t.Errorf("missing code: %d %q", code, errOut)
	}

	if out, errOut, code := e.runIn(t, api, dir, "documents", "pfa", "download", "trade_register_change"); code != 0 || out != "Modificari PFA.zip\n" || readIn(t, dir, "Modificari PFA.zip") != "PK archive trade_register_change" {
		t.Errorf("pfa bulk download: %d %q %q", code, out, errOut)
	}
	if out, errOut, code := e.runIn(t, api, dir, "docs", "pfa", "dl", "trade_register", "-o", "single.pdf"); code != 0 || out != "single.pdf\n" || readIn(t, dir, "single.pdf") != "%PDF-1.4 doc_reg1" {
		t.Errorf("pfa single file section: %d %q %q", code, out, errOut)
	}
	for section, want := range map[string]string{"trade_certificate_vat": "has no files", "bogus": `no Documente PFA section "bogus"`} {
		if out, errOut, code := e.runIn(t, api, dir, "documents", "pfa", "download", section); code != 1 || out != "" || !strings.Contains(errOut, want) {
			t.Errorf("pfa download %s: %d %q %q", section, code, out, errOut)
		}
	}

	if out, errOut, code := e.runIn(t, api, dir, "expenses", "download", "doc_exp1", "-o", "by-doc.pdf"); code != 0 || out != "by-doc.pdf\n" || readIn(t, dir, "by-doc.pdf") != "%PDF-1.4 findoc_exp1" {
		t.Errorf("a doc_ code of a registered expense must download through its findoc: %d %q %q", code, out, errOut)
	}
	if out, errOut, code := e.runIn(t, api, dir, "expenses", "download", "doc_other"); code != 0 || out != "doc_other.jpg\n" {
		t.Errorf("a doc_ code without a findoc falls back to the old route: %d %q %q", code, out, errOut)
	}
	if out, errOut, code := e.runIn(t, api, dir, "expenses", "download", "doc_gone"); code != 1 || out != "" || !strings.Contains(errOut, "findoc_ code") {
		t.Errorf("a failing old route must point to the findoc codes: %d %q %q", code, out, errOut)
	}
	if out, errOut, code := e.runIn(t, api, dir, "expenses", "download", "findoc_exp1"); code != 0 || out != "factura hosting.pdf\n" || readIn(t, dir, "factura hosting.pdf") != "%PDF-1.4 findoc_exp1" {
		t.Errorf("expenses download findoc: %d %q %q", code, out, errOut)
	}
	if out, errOut, code := e.runIn(t, api, dir, "expenses", "download", "exp_1", "--original"); code != 0 || out != "factura hosting.xml\n" {
		t.Errorf("expenses download exp --original: %d %q %q", code, out, errOut)
	}
	if out, errOut, code := e.runIn(t, api, dir, "expenses", "download", "exp_3"); code != 1 || out != "" || !strings.Contains(errOut, "has no document") {
		t.Errorf("expense without document: %d %q %q", code, out, errOut)
	}
	if _, errOut, code := e.runIn(t, api, dir, "expenses", "download"); code != 1 || !strings.Contains(errOut, "missing document code") {
		t.Errorf("expenses download without code: %d %q", code, errOut)
	}
}

func TestReportCommand(t *testing.T) {
	api, _ := newAccountMock(t)
	e := newEnv(t, "good-password")
	dir := t.TempDir()

	year := time.Now().Year()
	name := fmt.Sprintf("Registru-incasari-plati-%d.pdf", year)
	if out, errOut, code := e.runIn(t, api, dir, "report"); code != 0 || out != name+"\n" || readIn(t, dir, name) != fmt.Sprintf("%%PDF-1.7 register %d", year) {
		t.Errorf("report: %d %q %q", code, out, errOut)
	}
	sub := filepath.Join(dir, "reports")
	os.Mkdir(sub, 0755)
	want := filepath.Join(sub, fmt.Sprintf("Registru-incasari-plati-%d.pdf", year-2))
	if out, errOut, code := e.runIn(t, api, dir, "report", fmt.Sprint(year-2), "-o", sub); code != 0 || out != want+"\n" {
		t.Errorf("report into a directory: %d %q %q", code, out, errOut)
	}
	for _, bad := range []string{fmt.Sprint(year - 3), fmt.Sprint(year + 1)} {
		if _, errOut, code := e.runIn(t, api, dir, "report", bad); code != 1 || !strings.Contains(errOut, "available years are") {
			t.Errorf("report %s: %d %q", bad, code, errOut)
		}
	}
	if _, errOut, code := e.runIn(t, api, dir, "report", "last"); code != 1 || !strings.Contains(errOut, "invalid year") {
		t.Errorf("report with a bad year: %d %q", code, errOut)
	}
}

func TestCompanyExtras(t *testing.T) {
	api, _ := newAccountMock(t)
	e := newEnv(t, "good-password")

	out, _, code := e.runIn(t, api, t.TempDir(), "company")
	wantTail := "VIES status: VatRegistered\nVIES code: RO11111111\nBank: Test Bank - RO00TEST0000000000000001 (RON)\nBank: Custom Bank - RO00CUST0000000000000002 (EUR)\n"
	if code != 0 || !strings.HasPrefix(out, "Name: Test PFA\n") || !strings.HasSuffix(out, "CAEN: 6202 - IT consultancy\n"+wantTail) {
		t.Errorf("company output: %q", out)
	}

	base := newMockAPI(t)
	baseHandler := base.server.Config.Handler
	base.server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/vies-profile/") || strings.Contains(r.URL.Path, "/bank-accounts/") {
			http.NotFound(w, r)
			return
		}
		baseHandler.ServeHTTP(w, r)
	})
	out, errOut, code := e.run(t, base, "company")
	if code != 0 || !strings.HasSuffix(out, "CAEN: 6202 - IT consultancy\n") || !strings.Contains(errOut, "Warning: failed to get VIES profile") {
		t.Errorf("company without extras: %d %q %q", code, out, errOut)
	}
}

func TestSubscriptionAndReferral(t *testing.T) {
	api, _ := newAccountMock(t)
	e := newEnv(t, "good-password")

	expectOutputs(t, e, api, t.TempDir(), map[string]string{
		"referral":     "Link: https://www.solo.ro/ref/test123\nPrize: 100.00 RON for you, 50.00 RON for the invited friend\nPeriod: 2026-01-01 - 2026-12-31\nEarned: 200.00 RON\nPending: 50.00 RON\n",
		"subscription": "Plan: Test Plan (yearly)\nStatus: Paused\nPrice: 1000.00 RON/year\nNext billing: 2027-01-01\nCard: Visa ending in 0000, expires 08/2099\nOverdue: 100.00 RON (2 payments)\nHosted headquarters: yes\nManage: " + api.server.URL + "/settings/subscription\n",
	})
}

func TestClientsAndRates(t *testing.T) {
	api, rateBodies := newAccountMock(t)
	e := newEnv(t, "good-password")
	dir := t.TempDir()

	expectOutputs(t, e, api, dir, map[string]string{
		"clients":          "7\tClient SRL\tRO100\tJ40/1/2020\tclient@example.com\t\n",
		"rates|2026-01-05": "EUR\t5.0000\t2026-01-05\n",
	})
	if len(*rateBodies) != 1 || (*rateBodies)[0] != "2026-01-05T00:00:00+02:00" {
		t.Errorf("rates body = %q", *rateBodies)
	}

	out, errOut, code := e.runIn(t, api, dir, "clients", "nobody")
	if code != 0 || out != "" || !strings.Contains(errOut, "No clients found") {
		t.Errorf("empty clients: %d %q %q", code, out, errOut)
	}
	if _, errOut, code := e.runIn(t, api, dir, "rates", "05.01.2026"); code != 1 || !strings.Contains(errOut, "YYYY-MM-DD") {
		t.Errorf("rates with a bad date: %d %q", code, errOut)
	}
}

func TestCompanyMentions(t *testing.T) {
	api, _ := newAccountMock(t)
	e := newEnv(t, "good-password")
	dir := t.TempDir()
	const path = "/proxy/accounting/company/update-settings"

	expectOutputs(t, e, api, dir, map[string]string{
		"company|mentions": "Capital social: 200 RON\n",
	})
	if out, _, _ := e.runIn(t, api, dir, "company"); !strings.Contains(out, "Address: Str. Exemplu 1\nInvoice mentions: Capital social: 200 RON\n") {
		t.Errorf("company must show the invoice mentions: %q", out)
	}

	out, errOut, code := e.runIn(t, api, dir, "company", "mentions", "set", "Capital", "social:", "500", "RON")
	if code != 1 || out != "" || !strings.Contains(errOut, "needs confirmation") || api.takeListReqs(path) != "" {
		t.Errorf("unconfirmed set: %d %q %q", code, out, errOut)
	}
	out, errOut, code = e.runIn(t, api, dir, "company", "mentions", "set", "Capital social: 500 RON", "-y")
	if code != 0 || out != "Invoice mentions updated\n" {
		t.Errorf("set: %d %q %q", code, out, errOut)
	}
	if got := api.takeListReqs(path); got != `{"CompanyCode":"company_`+mockCompanyID+`","InvoiceMentions":"Capital social: 500 RON"}` {
		t.Errorf("set body = %s", got)
	}
	out, errOut, code = e.runIn(t, api, dir, "company", "mentions", "clear", "-y")
	if code != 0 || out != "Invoice mentions cleared\n" {
		t.Errorf("clear: %d %q %q", code, out, errOut)
	}
	if got := api.takeListReqs(path); got != `{"CompanyCode":"company_`+mockCompanyID+`","InvoiceMentions":null}` {
		t.Errorf("clear body = %s", got)
	}

	out, errOut, code = e.runIn(t, api, dir, "company", "mentions", "set", "Capital social: 200 RON", "-y")
	if code != 0 || out != "" || !strings.Contains(errOut, "already match") || api.takeListReqs(path) != "" {
		t.Errorf("unchanged set: %d %q %q", code, out, errOut)
	}
}

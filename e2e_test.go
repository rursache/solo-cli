package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

var binPath string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "solo-cli-e2e")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binPath = filepath.Join(dir, "solo-cli")
	if out, err := exec.Command("go", "build", "-o", binPath, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building binary: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type mockAPI struct {
	server     *httptest.Server
	sso        *httptest.Server
	loginHits  atomic.Int32
	ssoHits    atomic.Int32
	bridgeHits atomic.Int32
	deleteHits atomic.Int32
	uploadHits atomic.Int32
	ssoBroken  atomic.Bool
	alertsOn   atomic.Bool

	mu       sync.Mutex
	listReqs map[string][]string
	bodies   map[string][]string
}

type listTotal int

const (
	totalNull listTotal = iota
	totalPage
	totalReal
)

func (m *mockAPI) servePage(w http.ResponseWriter, r *http.Request, mode listTotal, items ...string) {
	var req struct{ StartIndex, MaxResults int }
	json.NewDecoder(r.Body).Decode(&req)
	m.mu.Lock()
	m.listReqs[r.URL.Path] = append(m.listReqs[r.URL.Path], fmt.Sprintf("%d/%d", req.StartIndex, req.MaxResults))
	m.mu.Unlock()
	start, end := min(req.StartIndex, len(items)), len(items)
	if req.MaxResults > 0 {
		end = min(start+req.MaxResults, len(items))
	}
	total := "null"
	switch mode {
	case totalPage:
		total = fmt.Sprint(end - start)
	case totalReal:
		total = fmt.Sprint(len(items))
	}
	fmt.Fprintf(w, `{"Items":[%s],"TotalResults":%s}`, strings.Join(items[start:end], ","), total)
}

func (m *mockAPI) takeListReqs(path string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	reqs := m.listReqs[path]
	delete(m.listReqs, path)
	return strings.Join(reqs, " ")
}

const (
	e2eEmailPage = `<html><body><form method="post" id="emailForm" action="/login">
<input type="email" name="Input.Email" value="" /><input name="__RequestVerificationToken" type="hidden" value="t1" /></form></body></html>`
	e2ePasswordPage = `<html><body><form method="post" id="passwordForm" action="/login">
<input type="hidden" name="Input.Email" value="user@example.com" /><input type="password" name="Input.Password" />
%s<input name="__RequestVerificationToken" type="hidden" value="t2" /></form></body></html>`
	e2eRecommendationPage = `<html><body>
<form method="post" action="/login?handler=ActivateMfa"><button type="submit">Activate</button><input name="__RequestVerificationToken" type="hidden" value="t3" /></form>
<form method="post" action="/login?handler=SkipMfa"><button type="submit">Skip</button><input name="__RequestVerificationToken" type="hidden" value="t4" /></form></body></html>`
	e2eMFAPage = `<html><body><p class="subtitle">Code sent by SMS</p><form method="post" id="mfaForm" action="/login?handler=VerifyMfa">
<input type="hidden" id="otpCodeHidden" name="Input.Code" value="" /><input type="checkbox" name="Input.RememberDevice" value="true" />
<button type="submit" id="mfaSubmitBtn">Verify</button><input name="__RequestVerificationToken" type="hidden" value="t5" /></form></body></html>`
	e2eSuccessPage = `<html><body><div id="loginSuccess" data-redirect-url="%s/bridge?redirect=%%2Fdashboard"></div></body></html>`
)

const mockCompanyID = "0123456789abcdef0123456789abcdef"

const (
	e2eExpense = `{"UniqueCode":"exp_1","FindocsDocumentCode":"findoc_e1","DocumentCode":"doc_e1","SupplierName":"Hosting SRL","PurchaseDate":"2026-03-01T00:00:00+02:00",
		"Total":99.99,"Category":"Servicii","Currency":{"ShortName":"RON"},"Deductibility":"Deductibilă 100%","DeductibilityKind":"Full","DeductiblePercentage":100,"DeductibleLocalTotal":99.99}`
	e2eRejected = `{"DocumentUniqueCode":"findoc_r7","OriginalFileName":"blurry.jpg","DocumentSourceCode":"falcon-raw","AllowResubmit":true,
		"UploadedOn":"2026-05-02T08:00:00+03:00","ReasonName":"Ilizibil","ReasonExplanation":"unreadable"}`
	e2eQueued    = `{"DocumentUniqueCode":"findoc_q42","OriginalFileName":"receipt.pdf","DocumentSourceCode":"falcon-raw","DaysWaiting":3,"Tier":"Late","EstimatedReadyOn":"2026-06-10T00:00:00+03:00"}`
	e2eQueuedSPV = `{"DocumentUniqueCode":"findoc_spv1","OriginalFileName":"","DocumentSourceCode":"spv","DaysWaiting":1,"Tier":"Ok","EstimatedReadyOn":"2026-06-20T00:00:00+03:00",
		"PartyName":"Telecom SA","Total":500,"CurrencyCode":"RON"}`

	e2eExpenseLine  = "99.99 RON\tServicii\tHosting SRL\tfindoc_e1\t2026-03-01\tFull 100%\t99.99\texp_1\n"
	e2eQueueLines   = "receipt.pdf\t3 days\tOVERDUE\tfindoc_q42\tupload\t\t\t2026-06-10\nfindoc_spv1\t1 days\t\tfindoc_spv1\te-Factura\tTelecom SA\t500.00 RON\t2026-06-20\n"
	e2eRejectedLine = "blurry.jpg\tIlizibil: unreadable\tfindoc_r7\tupload again\t\t\t2026-05-02\n"
	e2eDocCounts    = "Expense documents processing: 2 (1 uploaded, 1 e-Factura)\nRejected expense documents: 1 to resolve, 0 informational\n"
)

func newMockAPI(t *testing.T) *mockAPI {
	t.Helper()
	m := &mockAPI{listReqs: map[string][]string{}}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/security/login", func(w http.ResponseWriter, r *http.Request) {
		m.loginHits.Add(1)
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["Password"] != "good-password" {
			json.NewEncoder(w).Encode(map[string]string{"AuthenticationStatus": "FAILED"})
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "solo_auth", Value: "e2e-token", Path: "/"})
		json.NewEncoder(w).Encode(map[string]string{"AuthenticationStatus": "OK"})
	})
	mux.HandleFunc("/bridge", func(w http.ResponseWriter, r *http.Request) {
		m.bridgeHits.Add(1)
		http.SetCookie(w, &http.Cookie{Name: "solo_auth", Value: "e2e-token", Path: "/"})
		http.Redirect(w, r, "/dashboard", http.StatusFound)
	})
	mux.HandleFunc("/proxy/accounting/dashboard/summary", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("solo_auth"); err != nil || c.Value != "e2e-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"Year":2026,"DisplayCurrency":"RON","TotalRevenues":50000,"TotalDeductibleExpenses":20000,"HasTaxes":true,"Taxes":6000}`)
	})
	mux.HandleFunc("/proxy/accounting/revenues/list", func(w http.ResponseWriter, r *http.Request) {
		m.servePage(w, r, totalNull,
			`{"UniqueCode":"inv_001","SerialCode":"INV-001","ClientName":"ACME Corp","Total":1000.50,"IsPaid":true,"Currency":{"ShortName":"RON"}}`,
			`{"UniqueCode":"inv_002","SerialCode":"INV-002","ClientName":"Globex","Total":250.25,"IsPaid":false,"Currency":{"ShortName":"EUR"}}`)
	})
	mux.HandleFunc("/proxy/accounting/expenses/processed", func(w http.ResponseWriter, r *http.Request) {
		m.servePage(w, r, totalNull, e2eExpense)
	})
	mux.HandleFunc("/api/processing-documents/rejected", func(w http.ResponseWriter, r *http.Request) {
		m.servePage(w, r, totalNull, e2eRejected)
	})
	mux.HandleFunc("/api/processing-documents/list", func(w http.ResponseWriter, r *http.Request) {
		m.servePage(w, r, totalReal, e2eQueued, e2eQueuedSPV)
	})
	mux.HandleFunc("/api/processing-documents/summary", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"TotalDocuments":2,"BySource":[{"DocumentSourceCode":"falcon-raw","Count":1},{"DocumentSourceCode":"spv","Count":1}]}`)
	})
	mux.HandleFunc("/api/processing-documents/rejected-summary", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"ToResolve":1,"JustSoYouKnow":0}`)
	})
	deleteDoc := func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			m.deleteHits.Add(1)
		}
		fmt.Fprint(w, `{"Ok":true}`)
	}
	mux.HandleFunc("/api/processing-documents/findoc_q42", deleteDoc)
	mux.HandleFunc("/api/processing-documents/findoc_r7", deleteDoc)
	mux.HandleFunc("/api/processing-documents/findoc_spv1", deleteDoc)
	mux.HandleFunc("/proxy/accounting/e-invoice/list-expenses", func(w http.ResponseWriter, r *http.Request) {
		m.servePage(w, r, totalPage,
			`{"SerialCode":"EF-9","TotalAmount":500,"CurrencyCode":"RON","InvoiceDate":"2026-06-01","PartyName":"Telecom SA"}`,
			`{"SerialCode":"EF-10","TotalAmount":100,"CurrencyCode":"RON","InvoiceDate":"2026-07-01","PartyName":"Energie SA"}`)
	})
	mux.HandleFunc("/dashboard", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `<script>var Principal = { CompanyCode: "company_%s" };</script>`, mockCompanyID)
	})
	mux.HandleFunc("/proxy/accounting/company/basic-profile/company_"+mockCompanyID, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"Ok":true,"Data":{"Name":"Test PFA","Code1":"11111111","Code2":"F1/1/2026","Address":"Str. Exemplu 1"}}`)
	})
	mux.HandleFunc("/proxy/accounting/company/caen-codes/company_"+mockCompanyID, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"Id":1,"IsPrimary":true,"Code":"6201","Name":"Software development"},{"Id":2,"IsPrimary":false,"Code":"6202","Name":"IT consultancy"}]`)
	})
	mux.HandleFunc("/proxy/accounting/tax-declaration/tax-estimate/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"FiscalYear":2026,"TotalRevenues":50000,"HasDeductibleExpenses":true,"TotalDeductibleExpenses":20000,
			"HasTaxableRevenue":true,"TaxableRevenue":30000,"IncomeTax":2700,"RetirementTax":0,"HealthTax":3000,"TotalTaxes":5700}`)
	})
	mux.HandleFunc("/proxy/accounting/tax-declaration/tax-dashboard/", func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/proxy/accounting/tax-declaration/tax-dashboard/") {
		case "2024":
			fmt.Fprint(w, `{"FiscalYear":2024,"ReportingFiscalYear":2025,"DeclarationStatus":"DeclarationAutoFiledOk","LastCompletedWorkflow":"wfc_test",
				"LastCompletedOn":"2025-04-10","HasDueInFiscalYear":false,"TaxesSummary":{"IncomeTax":2000,"HealthTax":2500,"HealthOtherRevenuesTax":0,
				"RetirementTax":0,"TotalTaxes":4500,"IncomeTaxDiscount":0}}`)
		case "2023":
			fmt.Fprint(w, `{"FiscalYear":2023,"ReportingFiscalYear":2024,"DeclarationStatus":"None","TaxesSummary":{"IncomeTax":null,"HealthTax":null,
				"HealthOtherRevenuesTax":null,"RetirementTax":null,"TotalTaxes":0}}`)
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("/proxy/accounting/vat/alert-status", func(w http.ResponseWriter, r *http.Request) {
		status := "NotAvailable"
		if m.alertsOn.Load() {
			status = "DangerPending"
		}
		fmt.Fprintf(w, `{"Status":%q,"CriticalThresholdValue":300000}`, status)
	})
	mux.HandleFunc("/proxy/accounting/caen-update/alert-status", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"Status":"NotAvailable","IsPfi":false}`)
	})
	mux.HandleFunc("/proxy/accounting/document-workflows/notarial-power-of-attorney/status", func(w http.ResponseWriter, r *http.Request) {
		status := "NotAvailable"
		if m.alertsOn.Load() {
			status = "Pending"
		}
		fmt.Fprintf(w, `{"Status":%q,"Template":"PFA_VIES","IsTransitioning":false,"RejectionReasonCode":null,"IsRejectionRecoverable":false}`, status)
	})
	mux.HandleFunc("/proxy/accounting/revenues/queued", func(w http.ResponseWriter, r *http.Request) {
		m.servePage(w, r, totalNull, `{"Id":51,"DocumentCode":"doc_rq","DocumentName":"incasare.pdf","DaysPassed":2,"IsOverdue":false}`)
	})
	mux.HandleFunc("/proxy/accounting/revenues/rejected", func(w http.ResponseWriter, r *http.Request) {
		m.servePage(w, r, totalNull)
	})
	mux.HandleFunc("/proxy/accounting/customers/list", func(w http.ResponseWriter, r *http.Request) {
		m.servePage(w, r, totalNull,
			`{"CustomerId":1,"Name":"Alpha SRL","Code1":"RO100","Email":"alpha@example.com"}`,
			`{"CustomerId":2,"Name":"Beta SRL","Code1":"RO200","Email":"beta@example.com"}`,
			`{"CustomerId":3,"Name":"Gamma PFA","Code1":"300","Email":"gamma@example.com"}`)
	})
	mux.HandleFunc("/proxy/accounting/company/vies-profile/company_"+mockCompanyID, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"Data":{"Code3":null,"ViesProfileStatus":"NotRegistered","ViesWorkflowStatus":"None"},"Ok":true}`)
	})
	mux.HandleFunc("/proxy/accounting/bank-accounts/company_"+mockCompanyID, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"Id":1,"Bank":{"Id":1,"Name":"Banca Test"},"BankName":null,"IBAN":"RO00TEST0000000000000001","Currency":{"Code":"RON","ShortName":"lei"}}]`)
	})
	mux.HandleFunc("/api/local-storage/upload/", func(w http.ResponseWriter, r *http.Request) {
		m.uploadHits.Add(1)
		json.NewEncoder(w).Encode("receipt.pdf")
	})
	mux.HandleFunc("/api/financial-documents/save/expenses/", func(w http.ResponseWriter, r *http.Request) {
		m.uploadHits.Add(1)
		fmt.Fprint(w, `1`)
	})

	m.server = httptest.NewServer(mux)
	t.Cleanup(m.server.Close)

	m.sso = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.ssoHits.Add(1)
		r.ParseForm()
		if m.ssoBroken.Load() || r.URL.Path != "/login" {
			fmt.Fprint(w, "<html><body><h1>Maintenance</h1></body></html>")
			return
		}
		switch handler := r.URL.Query().Get("handler"); {
		case r.Method == http.MethodGet:
			fmt.Fprint(w, e2eEmailPage)
		case handler == "SkipMfa":
			fmt.Fprintf(w, e2eSuccessPage, m.server.URL)
		case handler != "":
			t.Errorf("unexpected SSO handler %q", handler)
		case r.PostForm.Get("Input.Password") == "":
			fmt.Fprintf(w, e2ePasswordPage, "")
		case r.PostForm.Get("Input.Password") == "good-password":
			fmt.Fprint(w, e2eRecommendationPage)
		case r.PostForm.Get("Input.Password") == "mfa-password":
			fmt.Fprint(w, e2eMFAPage)
		default:
			fmt.Fprintf(w, e2ePasswordPage, `<span class="field-validation-error">Email sau parolă greșită</span>`)
		}
	}))
	t.Cleanup(m.sso.Close)
	return m
}

type env struct {
	home       string
	configPath string
}

func newEnv(t *testing.T, password string) *env {
	t.Helper()
	home := t.TempDir()
	configDir := filepath.Join(home, ".config", "solo-cli")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(configDir, "config.json")
	if password != "" {
		cfg := fmt.Sprintf(`{"username":"user@example.com","password":"%s","page_size":100}`, password)
		if err := os.WriteFile(configPath, []byte(cfg), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return &env{home: home, configPath: configPath}
}

func (e *env) run(t *testing.T, api *mockAPI, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.Command(binPath, append([]string{"--config", e.configPath}, args...)...)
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

func TestE2EVersionAndHelp(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")

	out, _, code := e.run(t, api, "version")
	if code != 0 || out != "solo-cli dev\n" {
		t.Errorf("version: code %d, out %q", code, out)
	}

	out, _, code = e.run(t, api, "help")
	if code != 0 {
		t.Errorf("help exit code %d", code)
	}
	for _, cmd := range []string{"summary", "taxes", "declaration", "alerts", "revenues", "invoice", "efactura", "expenses", "queue", "upload",
		"documents", "report", "company", "subscription", "referral", "clients", "rates", "setup-skills", "demo"} {
		if !strings.Contains(out, cmd) {
			t.Errorf("help output missing command %q", cmd)
		}
	}
}

func TestE2EUnknownCommand(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")

	_, errOut, code := e.run(t, api, "bogus")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut, "Unknown command: bogus") {
		t.Errorf("stderr missing unknown command message: %q", errOut)
	}
}

func TestE2EMissingCredentials(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "")

	_, errOut, code := e.run(t, api, "summary")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut, "credentials missing") {
		t.Errorf("stderr missing credentials error: %q", errOut)
	}

	info, err := os.Stat(e.configPath)
	if err != nil {
		t.Fatalf("config not auto-created: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Errorf("config permissions = %o, want 0600", perm)
	}
}

func TestE2EInvalidLogin(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "wrong-password")

	_, errOut, code := e.run(t, api, "summary")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut, "check your credentials") {
		t.Errorf("stderr missing credentials hint: %q", errOut)
	}
}

func TestE2ESummaryAndSessionReuse(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")

	out, errOut, code := e.run(t, api, "summary")
	if code != 0 {
		t.Fatalf("summary failed (%d): %s", code, errOut)
	}
	want := "Year: 2026\nRevenues: 50000.00 RON\nExpenses: 20000.00 RON\nTaxes: 6000.00 RON\n" + e2eDocCounts
	if out != want {
		t.Errorf("summary output:\n%q\nwant:\n%q", out, want)
	}
	if got := api.bridgeHits.Load(); got != 1 {
		t.Errorf("SSO bridge hits = %d, want 1", got)
	}
	if got := api.loginHits.Load(); got != 0 {
		t.Errorf("legacy login hits = %d, want 0", got)
	}

	cookiePath := filepath.Join(e.home, ".config", "solo-cli", "cookies.json")
	info, err := os.Stat(cookiePath)
	if err != nil {
		t.Fatalf("cookies not saved: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Errorf("cookie permissions = %o, want 0600", perm)
	}

	out, _, code = e.run(t, api, "summary")
	if code != 0 || out != want {
		t.Errorf("second summary run: code %d, out %q", code, out)
	}
	if got := api.bridgeHits.Load(); got != 1 {
		t.Errorf("SSO logins after cookie reuse = %d, want still 1", got)
	}
}

func TestE2ELegacyFallback(t *testing.T) {
	api := newMockAPI(t)
	api.ssoBroken.Store(true)
	e := newEnv(t, "good-password")

	out, errOut, code := e.run(t, api, "summary")
	if code != 0 || !strings.HasPrefix(out, "Year: 2026\n") {
		t.Fatalf("summary via legacy login: code %d, out %q, stderr %q", code, out, errOut)
	}
	if api.loginHits.Load() != 1 || api.bridgeHits.Load() != 0 {
		t.Errorf("legacy hits %d, bridge hits %d", api.loginHits.Load(), api.bridgeHits.Load())
	}
	if !strings.Contains(errOut, "legacy login") {
		t.Errorf("stderr missing fallback note: %q", errOut)
	}
}

func TestE2EMFANonInteractive(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "mfa-password")

	_, errOut, code := e.run(t, api, "summary")
	if code != 1 || !strings.Contains(errOut, "two-factor") || !strings.Contains(errOut, "in a terminal") {
		t.Fatalf("first run: code %d, stderr %q", code, errOut)
	}
	if api.loginHits.Load() != 0 {
		t.Error("2FA page must never fall back to the legacy login")
	}
	if _, err := os.Stat(filepath.Join(e.home, ".config", "solo-cli", ".mfa-required")); err != nil {
		t.Errorf("2FA flag not saved: %v", err)
	}

	hits := api.ssoHits.Load()
	_, errOut, code = e.run(t, api, "summary")
	if code != 1 || !strings.Contains(errOut, "two-factor") {
		t.Errorf("second run: code %d, stderr %q", code, errOut)
	}
	if got := api.ssoHits.Load(); got != hits {
		t.Errorf("second run contacted cont.solo.ro %d times, want 0", got-hits)
	}
}

func TestE2EListCommands(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")

	out, _, code := e.run(t, api, "revenues")
	if code != 0 {
		t.Fatalf("revenues exit %d", code)
	}
	wantRev := "INV-001\t1000.50 RON\tPAID\tACME Corp\tinv_001\nINV-002\t250.25 EUR\tUNPAID\tGlobex\tinv_002\n"
	if out != wantRev {
		t.Errorf("revenues output:\n%q\nwant:\n%q", out, wantRev)
	}

	out, errOut, code := e.run(t, api, "expenses")
	if code != 0 {
		t.Fatalf("expenses exit %d", code)
	}
	if out != e2eExpenseLine {
		t.Errorf("expenses output: %q", out)
	}
	if !strings.Contains(errOut, "blurry.jpg - Ilizibil: unreadable (upload again, ID: findoc_r7)") {
		t.Errorf("stderr missing rejected warning: %q", errOut)
	}

	out, _, code = e.run(t, api, "queue")
	if code != 0 {
		t.Fatalf("queue exit %d", code)
	}
	if out != e2eQueueLines {
		t.Errorf("queue output: %q", out)
	}

	out, _, code = e.run(t, api, "efactura")
	if code != 0 {
		t.Fatalf("efactura exit %d", code)
	}
	if out != "EF-9\t500.00 RON\t2026-06-01\tTelecom SA\nEF-10\t100.00 RON\t2026-07-01\tEnergie SA\n" {
		t.Errorf("efactura output: %q", out)
	}

	out, _, code = e.run(t, api, "company")
	if code != 0 {
		t.Fatalf("company exit %d", code)
	}
	if !strings.Contains(out, "Test PFA") || !strings.Contains(out, "11111111") {
		t.Errorf("company output: %q", out)
	}
	if !strings.Contains(out, "CAEN: 6201 - Software development (principal)") || !strings.Contains(out, "CAEN: 6202 - IT consultancy\n") {
		t.Errorf("company output missing CAEN codes: %q", out)
	}
}

func TestE2EListPaging(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")
	if err := os.WriteFile(e.configPath, []byte(`{"username":"user@example.com","password":"good-password","page_size":1}`), 0600); err != nil {
		t.Fatal(err)
	}

	out, errOut, code := e.run(t, api, "revenues")
	wantRev := "INV-001\t1000.50 RON\tPAID\tACME Corp\tinv_001\nINV-002\t250.25 EUR\tUNPAID\tGlobex\tinv_002\n"
	if code != 0 || out != wantRev {
		t.Errorf("revenues: code %d, out %q, stderr %q", code, out, errOut)
	}
	if got := api.takeListReqs("/proxy/accounting/revenues/list"); got != "0/1 1/1 2/1" {
		t.Errorf("revenues pages = %q, want 0/1 1/1 2/1", got)
	}
	if got := api.takeListReqs("/proxy/accounting/revenues/rejected"); got != "0/1" {
		t.Errorf("rejected revenues pages = %q, want 0/1", got)
	}

	out, _, code = e.run(t, api, "clients")
	if code != 0 || strings.Count(out, "\n") != 3 || !strings.Contains(out, "3\tGamma PFA\t300") {
		t.Errorf("clients: code %d, out %q", code, out)
	}
	if got := api.takeListReqs("/proxy/accounting/customers/list"); got != "0/1 1/1 2/1 3/1" {
		t.Errorf("customers pages = %q", got)
	}

	out, errOut, code = e.run(t, api, "expenses")
	if code != 0 || out != e2eExpenseLine || !strings.Contains(errOut, "1 rejected expense document(s)") {
		t.Errorf("expenses: code %d, out %q, stderr %q", code, out, errOut)
	}
	if got := api.takeListReqs("/proxy/accounting/expenses/processed"); got != "0/1 1/1" {
		t.Errorf("expenses pages = %q, want 0/1 1/1", got)
	}
	if got := api.takeListReqs("/api/processing-documents/rejected"); got != "0/1 1/1" {
		t.Errorf("rejected expenses pages = %q, want 0/1 1/1", got)
	}

	out, _, code = e.run(t, api, "queue")
	if code != 0 || out != e2eQueueLines {
		t.Errorf("queue: code %d, out %q", code, out)
	}
	if got := api.takeListReqs("/api/processing-documents/list"); got != "0/1 1/1" {
		t.Errorf("queue pages = %q, want 0/1 1/1, a real TotalResults ends paging", got)
	}

	out, _, code = e.run(t, api, "efactura")
	if code != 0 || strings.Count(out, "\n") != 2 || !strings.Contains(out, "EF-10") {
		t.Errorf("efactura: code %d, out %q", code, out)
	}
	if got := api.takeListReqs("/proxy/accounting/e-invoice/list-expenses"); got != "0/1 1/1 2/1" {
		t.Errorf("efactura pages = %q, want 0/1 1/1 2/1", got)
	}
}

func TestE2EQueueDelete(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")

	out, errOut, code := e.run(t, api, "queue", "delete", "findoc_q42")
	if code != 1 || out != "" || !strings.Contains(errOut, "Delete expense document receipt.pdf (findoc_q42) needs confirmation, pass --yes (-y)") {
		t.Errorf("unconfirmed delete: code %d, out %q, stderr %q", code, out, errOut)
	}
	if got := api.deleteHits.Load(); got != 0 {
		t.Fatalf("DELETE hits without --yes = %d, want 0", got)
	}

	out, errOut, code = e.run(t, api, "queue", "delete", "findoc_q42", "-y")
	if code != 0 || out != "Document deleted\n" {
		t.Fatalf("queue delete: code %d, out %q, stderr %q", code, out, errOut)
	}
	if got := api.deleteHits.Load(); got != 1 {
		t.Errorf("DELETE hits = %d, want 1", got)
	}

	out, errOut, code = e.run(t, api, "expenses", "rejected")
	if code != 0 || out != e2eRejectedLine {
		t.Fatalf("expenses rejected: code %d, out %q, stderr %q", code, out, errOut)
	}
	out, errOut, code = e.run(t, api, "queue", "delete", "findoc_r7", "-y")
	if code != 0 || out != "Document deleted\n" || api.deleteHits.Load() != 2 {
		t.Fatalf("rejected delete: code %d, out %q, stderr %q, hits %d", code, out, errOut, api.deleteHits.Load())
	}

	_, errOut, code = e.run(t, api, "queue", "delete", "findoc_spv1", "-y")
	if code != 1 || !strings.Contains(errOut, "is an e-Factura document") || !strings.Contains(errOut, "does not let them be deleted") {
		t.Errorf("e-Factura delete must be refused locally: code %d, stderr %q", code, errOut)
	}

	_, errOut, code = e.run(t, api, "queue", "delete", "findoc_zzz", "--yes")
	if code != 1 || !strings.Contains(errOut, "no queued or rejected expense document findoc_zzz") || !strings.Contains(errOut, "expenses rejected") {
		t.Errorf("unknown code: code %d, stderr %q", code, errOut)
	}

	ssoHits := api.ssoHits.Load()
	_, errOut, code = e.run(t, api, "queue", "delete", "42")
	if code != 1 || !strings.Contains(errOut, "findoc_ code") {
		t.Errorf("old numeric id: code %d, stderr %q", code, errOut)
	}
	_, errOut, code = e.run(t, api, "queue", "delete")
	if code != 1 || !strings.Contains(errOut, "missing document code") {
		t.Errorf("missing code: code %d, stderr %q", code, errOut)
	}
	if api.ssoHits.Load() != ssoHits {
		t.Error("argument errors must fail before signing in")
	}
	if got := api.deleteHits.Load(); got != 2 {
		t.Errorf("DELETE hits = %d, want still 2", got)
	}
}

func TestE2EUpload(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")

	file := filepath.Join(t.TempDir(), "receipt.pdf")
	if err := os.WriteFile(file, []byte("%PDF-1.4 fake"), 0644); err != nil {
		t.Fatal(err)
	}

	out, _, code := e.run(t, api, "upload", file)
	if code != 0 {
		t.Fatalf("upload exit %d", code)
	}
	if !strings.Contains(out, "Uploaded: receipt.pdf") {
		t.Errorf("upload output: %q", out)
	}
	if got := api.uploadHits.Load(); got != 2 {
		t.Errorf("upload+confirm hits = %d, want 2", got)
	}

	_, errOut, code := e.run(t, api, "upload", "/nonexistent.pdf")
	if code != 1 || !strings.Contains(errOut, "file not found") {
		t.Errorf("missing file: code %d, stderr %q", code, errOut)
	}
}

func TestE2ETaxesMathAndConfigFile(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")

	out, errOut, code := e.run(t, api, "taxes")
	if code != 0 {
		t.Fatalf("taxes failed (%d): %s", code, errOut)
	}

	for _, want := range []string{
		"Net Income:           30000.00 RON",
		"Fără CAS (sub 12 salarii)",
		"CASS (10%): CASS proporțional",
		"Base: 30000.00 RON → Amount: 3000.00 RON",
		"Income Tax (10%): 2700.00 RON",
		"Total Taxes:          5700.00 RON",
		"Net After Tax:        24300.00 RON",
		"Effective Tax Rate:   19.0%",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("taxes output missing %q\nfull output:\n%s", want, out)
		}
	}

	taxesPath := filepath.Join(e.home, ".config", "solo-cli", "taxes.json")
	data, err := os.ReadFile(taxesPath)
	if err != nil {
		t.Fatalf("taxes.json not created: %v", err)
	}
	var taxCfg struct {
		SalariuMinimBrut float64 `json:"salariu_minim_brut"`
	}
	if err := json.Unmarshal(data, &taxCfg); err != nil {
		t.Fatalf("taxes.json invalid: %v", err)
	}
	if taxCfg.SalariuMinimBrut != 4050 {
		t.Errorf("salariu_minim_brut = %v, want 4050 (January 1 2026 value)", taxCfg.SalariuMinimBrut)
	}
}

func TestE2ECompanyExtras(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")

	out, errOut, code := e.run(t, api, "company")
	want := "Name: Test PFA\nCUI: 11111111\nReg: F1/1/2026\nAddress: Str. Exemplu 1\n" +
		"CAEN: 6201 - Software development (principal)\nCAEN: 6202 - IT consultancy\n" +
		"VIES status: NotRegistered\nBank: Banca Test - RO00TEST0000000000000001 (RON)\n"
	if code != 0 || out != want {
		t.Errorf("company: code %d\nstdout %q\nwant   %q\nstderr %q", code, out, want, errOut)
	}
}

func TestE2ETaxesSOLOEstimate(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")

	out, errOut, code := e.run(t, api, "taxes")
	if code != 0 {
		t.Fatalf("taxes failed (%d): %s", code, errOut)
	}
	want := `
SOLO Estimate (2026)
══════════════════════════════════════════
Taxable Income:       30000.00 RON
CAS:                  0.00 RON
CASS:                 3000.00 RON
Income Tax:           2700.00 RON
Total Taxes:          5700.00 RON
Matches the local breakdown
`
	if !strings.HasSuffix(out, want) {
		t.Errorf("taxes output must end with the SOLO estimate:\n%s", out)
	}
	if strings.Contains(errOut, "Warning") {
		t.Errorf("unexpected warning: %q", errOut)
	}
}

func TestE2EDeclaration(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")

	out, errOut, code := e.run(t, api, "declaration", "2024")
	want := `Declaratia Unica 2024 (filed in 2025)
══════════════════════════════════════════
Status:               Filed at ANAF by SOLO (DeclarationAutoFiledOk)
Last Completed:       2025-04-10

CAS:                  0.00 RON
CASS:                 2500.00 RON
Income Tax:           2000.00 RON
Total Taxes:          4500.00 RON

Deadline:             25 May 2025 (passed)
File or review at https://falcon.solo.ro/tax-declaration/dashboard
`
	if code != 0 || out != want {
		t.Errorf("declaration 2024: code %d\nstdout %q\nwant   %q\nstderr %q", code, out, want, errOut)
	}

	out, _, code = e.run(t, api, "du", "2023")
	if code != 0 || !strings.Contains(out, "Status:               Not started (None)\n\nTaxes:                not computed yet\n") {
		t.Errorf("declaration 2023: code %d, out %q", code, out)
	}

	_, errOut, code = e.run(t, api, "declaration", "2019")
	if code != 1 || !strings.HasPrefix(errOut, "Error: ") {
		t.Errorf("unknown year: code %d, stderr %q", code, errOut)
	}
}

func TestE2EAlerts(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")

	out, errOut, code := e.run(t, api, "alerts")
	if code != 0 || out != "" || !strings.HasSuffix(errOut, "No alerts\n") {
		t.Errorf("no alerts: code %d, out %q, stderr %q", code, out, errOut)
	}
	_, errOut, _ = e.run(t, api, "summary")
	if strings.Contains(errOut, "Alert:") {
		t.Errorf("summary printed alerts while none are active: %q", errOut)
	}

	api.alertsOn.Store(true)
	out, _, code = e.run(t, api, "alerts")
	want := "vat\tClose to the VAT threshold\tRevenues are getting close to the VAT exemption threshold of 300000 RON\thttps://falcon.solo.ro/vat\n" +
		"procura\tNotarial power of attorney\tA power of attorney request is in progress (Pending)\thttps://falcon.solo.ro/procura\n"
	if code != 0 || out != want {
		t.Errorf("alerts: code %d\nstdout %q\nwant   %q", code, out, want)
	}

	out, errOut, code = e.run(t, api, "summary")
	if code != 0 || out != "Year: 2026\nRevenues: 50000.00 RON\nExpenses: 20000.00 RON\nTaxes: 6000.00 RON\n"+e2eDocCounts {
		t.Errorf("summary stdout changed: code %d, out %q", code, out)
	}
	if !strings.Contains(errOut, "Alert: Close to the VAT threshold\n  Revenues are getting close") {
		t.Errorf("summary stderr missing alerts: %q", errOut)
	}

	_, errOut, code = e.run(t, api, "alerts", "extra")
	if code != 1 || !strings.Contains(errOut, `unexpected argument "extra"`) {
		t.Errorf("extra argument: code %d, stderr %q", code, errOut)
	}
}

func TestE2ERevenueQueue(t *testing.T) {
	api := newMockAPI(t)
	e := newEnv(t, "good-password")

	out, errOut, code := e.run(t, api, "revenues", "queue")
	if code != 0 || out != "incasare.pdf\t2 days\t\t(ID: 51)\tdoc_rq\n" {
		t.Errorf("revenues queue: code %d, out %q, stderr %q", code, out, errOut)
	}
	out, _, code = e.run(t, api, "revenues", "rejected")
	if code != 0 || out != "" {
		t.Errorf("revenues rejected: code %d, out %q", code, out)
	}

	_, errOut, code = e.run(t, api, "revenues", "bogus")
	if code != 1 || !strings.Contains(errOut, `unknown revenues subcommand "bogus"`) {
		t.Errorf("bogus subcommand: code %d, stderr %q", code, errOut)
	}
	if got := api.bridgeHits.Load(); got != 1 {
		t.Errorf("SSO logins = %d, want 1", got)
	}
}

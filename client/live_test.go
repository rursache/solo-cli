//go:build live

package client

import (
	"testing"

	"solo-cli/config"
)

func liveClient(t *testing.T) *Client {
	t.Helper()

	cfg, err := config.Load()
	if err != nil {
		t.Skipf("no usable config, skipping live tests: %v", err)
	}

	userAgent := cfg.UserAgent
	if userAgent == "" {
		userAgent = config.DefaultUserAgent
	}
	c, err := New(userAgent)
	if err != nil {
		t.Fatal(err)
	}

	if loaded, _ := c.LoadCookies(); loaded {
		if _, err := c.GetSummary(); err == nil {
			return c
		}
	}
	if err := c.Login(cfg.Username, cfg.Password, nil); err != nil {
		t.Fatalf("live login failed: %v", err)
	}
	c.SaveCookies()
	return c
}

func TestLiveSummary(t *testing.T) {
	c := liveClient(t)

	s, err := c.GetSummary()
	if err != nil {
		t.Fatalf("GetSummary: %v", err)
	}
	if s.Year < 2020 {
		t.Errorf("suspicious year: %d", s.Year)
	}
	if s.DisplayCurrency == "" {
		t.Error("DisplayCurrency empty")
	}
	if s.TotalRevenues < 0 || s.TotalDeductibleExpenses < 0 {
		t.Errorf("negative totals: %+v", s)
	}
	t.Logf("summary %d: revenues %.2f, expenses %.2f", s.Year, s.TotalRevenues, s.TotalDeductibleExpenses)
}

func TestLiveListEndpoints(t *testing.T) {
	c := liveClient(t)

	if resp, err := c.ListRevenues(0, 5, ""); err != nil {
		t.Errorf("ListRevenues: %v", err)
	} else {
		t.Logf("revenues: %d items", len(resp.Items))
	}

	if resp, err := c.ListExpenses(0, 5, "", ExpenseFilter{}); err != nil {
		t.Errorf("ListExpenses: %v", err)
	} else {
		t.Logf("expenses: %d items", len(resp.Items))
	}

	if resp, err := c.ListProcessingDocuments(0, 5, ""); err != nil {
		t.Errorf("ListProcessingDocuments: %v", err)
	} else {
		t.Logf("queue: %d items", len(resp.Items))
	}

	if resp, err := c.ListRejectedDocuments(0, 5); err != nil {
		t.Errorf("ListRejectedDocuments: %v", err)
	} else {
		t.Logf("rejected: %d items", len(resp.Items))
	}

	if resp, err := c.ListEFactura(0, 5, ""); err != nil {
		t.Errorf("ListEFactura: %v", err)
	} else {
		t.Logf("efactura: %d items", len(resp.Items))
	}
}

func TestLiveYearWithoutData(t *testing.T) {
	c := liveClient(t)

	s, err := c.GetSummaryForYear(2020)
	if err != nil {
		t.Fatalf("no-data year must not error: %v", err)
	}
	if s.Year != 2020 {
		t.Errorf("Year = %d, want 2020 echoed back", s.Year)
	}
	if s.TotalRevenues != 0 || s.TotalDeductibleExpenses != 0 || s.HasTaxes {
		t.Errorf("no-data year not zeroed: %+v", s)
	}
}

func TestLiveSearchFilters(t *testing.T) {
	c := liveClient(t)

	all, err := c.ListRevenues(0, 5, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Items) == 0 {
		t.Skip("no revenues to search against")
	}

	none, err := c.ListRevenues(0, 5, "zzxqjwy-no-such-client")
	if err != nil {
		t.Fatalf("search query broke the request: %v", err)
	}
	if len(none.Items) != 0 {
		t.Errorf("nonsense query returned %d items, server ignores SearchText?", len(none.Items))
	}
}

func TestLiveCompanyDiscoveryAndProfile(t *testing.T) {
	c := liveClient(t)

	id, err := c.DiscoverCompanyID()
	if err != nil {
		t.Fatalf("DiscoverCompanyID: %v", err)
	}
	if len(id) != 32 {
		t.Errorf("company ID length = %d, want 32", len(id))
	}

	info, err := c.GetCompanyInfo(id)
	if err != nil {
		t.Fatalf("GetCompanyInfo: %v", err)
	}
	if info.Name == "" || info.Code1 == "" {
		t.Errorf("incomplete company profile: %+v", info)
	}
	t.Logf("company: %s (CUI %s)", info.Name, info.Code1)
}

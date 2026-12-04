package client

import (
	"fmt"
	"time"
)

func GetDemoSummary() *Summary {
	return &Summary{
		Year:                    time.Now().Year(),
		DisplayCurrency:         "RON",
		TotalRevenues:           125840.50,
		TotalDeductibleExpenses: 42350.75,
		HasTaxes:                true,
		Taxes:                   8349.88,
		RevenuesAwaitingReview:  0,
		ExpensesAwaitingReview:  3,
	}
}

func GetDemoCompany() *CompanyInfo {
	return &CompanyInfo{
		Name:            "Demo PFA",
		Code1:           "RO12345678",
		Code2:           "J40/1234/2020",
		Address:         "Str. Tehnologiei 42, București, Sector 1",
		InvoiceMentions: "Operator de date cu caracter personal",
	}
}

func GetDemoCAENCodes() []CAENCode {
	return []CAENCode{
		{Id: 1, IsPrimary: true, Code: "6201", Name: "Activități de realizare a soft-ului la comandă", Display: "CAEN: 6201"},
		{Id: 2, IsPrimary: false, Code: "6202", Name: "Activități de consultanță în tehnologia informației", Display: "CAEN: 6202"},
		{Id: 3, IsPrimary: false, Code: "6311", Name: "Prelucrarea datelor, administrarea paginilor web", Display: "CAEN: 6311"},
	}
}

func GetDemoRevenues() *RevenueListResponse {
	ronCurrency := Currency{Id: 1, Code: "RON", Name: "Romanian Leu", ShortName: "RON", IsDefault: true}
	eurCurrency := Currency{Id: 2, Code: "EUR", Name: "Euro", ShortName: "EUR", IsDefault: false}
	usdCurrency := Currency{Id: 3, Code: "USD", Name: "US Dollar", ShortName: "USD", IsDefault: false}

	items := []Revenue{
		{UniqueCode: "inv-001", SerialCode: "ACME-2025-001", ClientName: "Cloud Services Inc", IssueDate: fmt.Sprintf("%d-01-05", time.Now().Year()), PaymentDate: fmt.Sprintf("%d-01-10", time.Now().Year()), IsPaid: true, Total: 15000.00, Currency: eurCurrency},
		{UniqueCode: "inv-002", SerialCode: "ACME-2025-002", ClientName: "DevTools Pro SRL", IssueDate: fmt.Sprintf("%d-01-08", time.Now().Year()), PaymentDate: "", IsPaid: false, Total: 8500.00, Currency: ronCurrency},
		{UniqueCode: "inv-003", SerialCode: "ACME-2025-003", ClientName: "TechStart Solutions", IssueDate: fmt.Sprintf("%d-01-12", time.Now().Year()), PaymentDate: fmt.Sprintf("%d-01-15", time.Now().Year()), IsPaid: true, Total: 22400.00, Currency: ronCurrency},
		{UniqueCode: "inv-004", SerialCode: "ACME-2025-004", ClientName: "Nordic Systems AB", IssueDate: fmt.Sprintf("%d-01-15", time.Now().Year()), PaymentDate: fmt.Sprintf("%d-01-20", time.Now().Year()), IsPaid: true, Total: 5200.00, Currency: eurCurrency},
		{UniqueCode: "inv-005", SerialCode: "ACME-2025-005", ClientName: "DataFlow Analytics", IssueDate: fmt.Sprintf("%d-01-18", time.Now().Year()), PaymentDate: "", IsPaid: false, Total: 12750.00, Currency: usdCurrency},
		{UniqueCode: "inv-006", SerialCode: "ACME-2025-006", ClientName: "InnovateTech GmbH", IssueDate: fmt.Sprintf("%d-01-22", time.Now().Year()), PaymentDate: fmt.Sprintf("%d-01-25", time.Now().Year()), IsPaid: true, Total: 18900.00, Currency: eurCurrency},
		{UniqueCode: "inv-007", SerialCode: "ACME-2025-007", ClientName: "Quantum Labs SRL", IssueDate: fmt.Sprintf("%d-01-25", time.Now().Year()), PaymentDate: "", IsPaid: false, Total: 6300.00, Currency: ronCurrency},
		{UniqueCode: "inv-008", SerialCode: "ACME-2025-008", ClientName: "ByteForge Studios", IssueDate: fmt.Sprintf("%d-01-28", time.Now().Year()), PaymentDate: fmt.Sprintf("%d-02-01", time.Now().Year()), IsPaid: true, Total: 31500.00, Currency: ronCurrency},
	}

	total := len(items)
	return &RevenueListResponse{
		Items:        items,
		TotalResults: &total,
	}
}

func demoExpense(code, supplier, date, category, group, source string, total float64, cur Currency, kind string, pct float64, deductible float64) Expense {
	sourceName := map[string]string{"rawdoc": "Document încărcat de client", "spvdoc": "e-Factura", "subscription": "Factură abonament SOLO"}[source]
	label := fmt.Sprintf("Deductibilă %s%%", trimFloat(pct))
	e := Expense{
		UniqueCode: "exp_" + code, FindocsDocumentCode: "findoc_" + code, SupplierName: supplier, PurchaseDate: date + "T00:00:00+02:00",
		Category: category, PrimaryCategory: category, CategoryCount: 1, PrimaryCategoryGroupName: group,
		TransactionSourceCode: source, TransactionSourceName: sourceName, Total: total, Currency: cur,
		Deductibility: label, DeductibilityKind: kind, DeductiblePercentage: &pct, DeductibleLocalTotal: deductible,
	}
	if !cur.IsDefault {
		e.ExpenseLocalAmount = &ExpenseLocalAmount{Total: deductible / max(pct, 1) * 100, Currency: ronCurrency()}
	}
	return e
}

func ronCurrency() Currency {
	return Currency{Id: 1, Code: "RON", Name: "Romanian Leu", ShortName: "RON", IsDefault: true}
}

func GetDemoExpenses() *ExpenseListResponse {
	ron := ronCurrency()
	eur := Currency{Id: 2, Code: "EUR", Name: "Euro", ShortName: "EUR", IsDefault: false}

	items := []Expense{
		demoExpense("001", "Adobe Systems", "2025-01-03", "Software & Subscriptions", "Servicii", "rawdoc", 450.00, eur, "Full", 100, 2238.75),
		demoExpense("002", "DigitalOcean", "2025-01-05", "Cloud Hosting", "Servicii", "spvdoc", 1250.00, ron, "Full", 100, 1250.00),
		demoExpense("003", "Petrom", "2025-01-08", "Combustibil", "Auto", "spvdoc", 380.50, ron, "Partial", 50, 190.25),
		demoExpense("004", "eMAG", "2025-01-10", "Laptop", "Mijloace fixe", "spvdoc", 3600.00, ron, "Amortization", 0, 0),
		demoExpense("005", "GitHub Enterprise", "2025-01-12", "Software & Subscriptions", "Servicii", "rawdoc", 210.00, usdCurrency(), "Full", 100, 966.00),
		demoExpense("006", "Restaurant La Mama", "2025-01-15", "Protocol", "Protocol", "rawdoc", 520.00, ron, "Full", 100, 520.00),
		demoExpense("007", "Telekom Romania", "2025-01-18", "Telecommunications", "Utilități", "spvdoc", 189.00, ron, "Full", 100, 189.00),
		demoExpense("008", "SOLO", "2025-01-20", "Abonament SOLO", "Servicii", "subscription", 99.00, ron, "Full", 100, 99.00),
	}
	items[3].DeductiblePercentage = nil
	items[3].Deductibility = "Amortizare"
	items[3].Amortization = &ExpenseAmortization{Months: 36, MonthlyTotal: 100.00, FirstDeductionOn: "2025-02-28T00:00:00+02:00", LastDeductionOn: "2028-01-31T00:00:00+02:00"}
	items[5].IsLimited = true
	items[5].Deductibility = "Limitată la 2% din profitul contabil"
	reason := "Combustibilul pentru un autoturism folosit și personal este deductibil 50%"
	items[2].DeductionReason = &reason

	return &ExpenseListResponse{Items: items}
}

func usdCurrency() Currency {
	return Currency{Id: 3, Code: "USD", Name: "US Dollar", ShortName: "USD", IsDefault: false}
}

func GetDemoQueue() *ProcessingDocumentResponse {
	s := func(v string) *string { return &v }
	f := func(v float64) *float64 { return &v }
	items := []ProcessingDocument{
		{DocumentUniqueCode: "findoc_q001", OriginalFileName: "factura_orange_ian2025.pdf", DocumentSourceCode: ProcessingSourceUpload, EnteredOn: "2025-01-20T09:00:00+02:00", DaysWaiting: 5, EstimatedReadyOn: "2025-02-03T00:00:00+02:00", Tier: "Ok", HasPreview: true},
		{DocumentUniqueCode: "findoc_q002", OriginalFileName: "bon_fiscal_carburant.jpg", DocumentSourceCode: ProcessingSourceUpload, EnteredOn: "2025-01-18T09:00:00+02:00", DaysWaiting: 7, EstimatedReadyOn: "2025-02-01T00:00:00+02:00", Tier: "Ok", HasPreview: true},
		{DocumentUniqueCode: "findoc_q003", OriginalFileName: "efactura_4471.xml", DocumentSourceCode: ProcessingSourceEFactura, EnteredOn: "2025-01-22T09:00:00+02:00", DaysWaiting: 3, EstimatedReadyOn: "2025-02-05T00:00:00+02:00", Tier: "Ok", PartyName: s("Energie Furnizor SA"), Total: f(342.18), CurrencyCode: s("RON")},
		{DocumentUniqueCode: "findoc_q004", OriginalFileName: "chitanta_curier_dec2024.pdf", DocumentSourceCode: ProcessingSourceUpload, EnteredOn: "2024-12-28T09:00:00+02:00", DaysWaiting: 28, EstimatedReadyOn: "2025-01-11T00:00:00+02:00", Tier: "Late", HasPreview: true},
	}

	total := len(items)
	return &ProcessingDocumentResponse{Items: items, TotalResults: &total}
}

func GetDemoRejectedDocuments() *RejectedDocumentResponse {
	s := func(v string) *string { return &v }
	items := []RejectedDocument{
		{DocumentUniqueCode: "findoc_r101", OriginalFileName: "factura_duplicat.pdf", DocumentSourceCode: ProcessingSourceUpload, UploadedOn: "2025-01-15T10:30:00+02:00", AllowResubmit: false,
			ReasonCode: s("duplicate"), ReasonName: s("Duplicat"), ReasonExplanation: s("Vom procesa în curând echivalentul din e-Factura")},
	}

	total := len(items)
	return &RejectedDocumentResponse{Items: items, TotalResults: &total}
}

func GetDemoRejectedRevenues() *RejectedRevenueResponse {
	items := []RejectedRevenue{
		{Id: 201, DocumentCode: "doc_rev456", DocumentName: "factura_client_scan.jpg", DocumentMimeType: "image/jpeg", Reason: "Documentul nu este lizibil, încarcă o copie clară", AllowResubmit: true, CreatedOn: "2025-01-20T09:00:00+02:00", RejectedOn: "2025-01-21T11:00:00+02:00", DaysPassed: 1},
	}

	total := len(items)
	return &RejectedRevenueResponse{
		Items:        items,
		TotalResults: &total,
	}
}

func GetDemoAlerts() *Alerts {
	return &Alerts{
		VAT:             &VATAlertStatus{Status: "DangerPending", CriticalThresholdValue: 395000},
		CAEN:            &CAENAlertStatus{Status: "Requested"},
		PowerOfAttorney: &PowerOfAttorneyStatus{Status: "NotAvailable"},
	}
}

func GetDemoTaxDeclaration() *TaxDeclarationDashboard {
	year := time.Now().Year() - 1
	return &TaxDeclarationDashboard{
		FiscalYear:          year,
		ReportingFiscalYear: year + 1,
		DeclarationStatus:   DeclarationAutoFiledOk,
		LastCompletedOn:     fmt.Sprintf("%d-03-15", year+1),
	}
}

func GetDemoTaxEstimate(year int) *TaxEstimate {
	f := func(v float64) *float64 { return &v }
	return &TaxEstimate{
		FiscalYear:              year,
		TotalRevenues:           f(125840.50),
		HasDeductibleExpenses:   true,
		TotalDeductibleExpenses: f(42350.75),
		HasTaxableRevenue:       true,
		TaxableRevenue:          f(83489.75),
		RetirementTax:           f(12150.00),
		HealthTax:               f(8348.98),
		IncomeTax:               f(6299.08),
		TotalTaxes:              f(26798.06),
		TotalExpenses:           f(42350.75),
		NetProfit:               f(83489.75),
		IsTaxationReal:          true,
		NetProfitAllowance:      &NetProfitAllowance{Percentage: 2, Allowance: 1669.80, Used: 520.00, Remaining: 1149.80},
		TaxSaving:               &TaxSaving{HealthTax: 4235.08, IncomeTax: 3811.57, Total: 8046.65, MarginalPerThousand: 190},
	}
}

func GetDemoEFactura() *EFacturaListResponse {
	items := []EFactura{
		{SerialCode: "EF-2025-00142", TotalAmount: 1890.50, CurrencyCode: "RON", InvoiceDate: "2025-01-22", PartyCode1: "RO9876543", PartyName: "Supplier Alpha SRL"},
		{SerialCode: "EF-2025-00138", TotalAmount: 4250.00, CurrencyCode: "RON", InvoiceDate: "2025-01-20", PartyCode1: "RO1122334", PartyName: "Tech Imports SA"},
		{SerialCode: "EF-2025-00125", TotalAmount: 780.00, CurrencyCode: "EUR", InvoiceDate: "2025-01-18", PartyCode1: "RO5544332", PartyName: "Office Supplies Pro"},
		{SerialCode: "EF-2025-00119", TotalAmount: 2340.75, CurrencyCode: "RON", InvoiceDate: "2025-01-15", PartyCode1: "RO6677889", PartyName: "Logistics Express SRL"},
		{SerialCode: "EF-2025-00108", TotalAmount: 560.00, CurrencyCode: "RON", InvoiceDate: "2025-01-12", PartyCode1: "RO3344556", PartyName: "Cleaning Services Pro"},
	}

	total := len(items)
	return &EFacturaListResponse{
		Items:        items,
		TotalResults: &total,
	}
}

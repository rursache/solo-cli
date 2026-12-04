package client

import (
	"errors"
	"fmt"
	"strings"
)

type Expense struct {
	UniqueCode               string               `json:"UniqueCode"`
	DocumentCode             *string              `json:"DocumentCode"`
	DocumentMimeType         *string              `json:"DocumentMimeType"`
	FindocsDocumentCode      string               `json:"FindocsDocumentCode"`
	SupplierName             string               `json:"SupplierName"`
	PurchaseDate             string               `json:"PurchaseDate"`
	Category                 string               `json:"Category"`
	PrimaryCategory          string               `json:"PrimaryCategory"`
	CategoryCount            int                  `json:"CategoryCount"`
	PrimaryCategoryCode      string               `json:"PrimaryCategoryCode"`
	PrimaryCategoryGroupCode string               `json:"PrimaryCategoryGroupCode"`
	PrimaryCategoryGroupName string               `json:"PrimaryCategoryGroupName"`
	TransactionSourceCode    string               `json:"TransactionSourceCode"`
	TransactionSourceName    string               `json:"TransactionSourceName"`
	Total                    float64              `json:"Total"`
	Deductibility            string               `json:"Deductibility"`
	DeductionReason          *string              `json:"DeductionReason"`
	IsLimited                bool                 `json:"IsLimited"`
	DeductibilityKind        string               `json:"DeductibilityKind"`
	DeductiblePercentage     *float64             `json:"DeductiblePercentage"`
	DeductibleLocalTotal     float64              `json:"DeductibleLocalTotal"`
	Currency                 Currency             `json:"Currency"`
	ExpenseLocalAmount       *ExpenseLocalAmount  `json:"ExpenseLocalAmount"`
	Amortization             *ExpenseAmortization `json:"Amortization"`
}

type ExpenseLocalAmount struct {
	Total    float64  `json:"Total"`
	Currency Currency `json:"Currency"`
}

type ExpenseAmortization struct {
	Months           int     `json:"Months"`
	MonthlyTotal     float64 `json:"MonthlyTotal"`
	FirstDeductionOn string  `json:"FirstDeductionOn"`
	LastDeductionOn  string  `json:"LastDeductionOn"`
}

type ExpenseListResponse struct {
	Items        []Expense `json:"Items"`
	TotalResults *int      `json:"TotalResults"`
}

func (e Expense) DocumentRef() string {
	if e.FindocsDocumentCode != "" {
		return e.FindocsDocumentCode
	}
	if e.DocumentCode != nil {
		return *e.DocumentCode
	}
	return ""
}

func (e Expense) DeductibilityShort() string {
	switch {
	case e.Amortization != nil && e.Amortization.Months > 0:
		return fmt.Sprintf("Amortization %d months", e.Amortization.Months)
	case e.DeductibilityKind == "Amortization":
		return "Amortization"
	case e.DeductiblePercentage != nil && e.DeductibilityKind != "":
		return fmt.Sprintf("%s %s%%", e.DeductibilityKind, trimFloat(*e.DeductiblePercentage))
	case e.DeductiblePercentage != nil:
		return trimFloat(*e.DeductiblePercentage) + "%"
	case e.DeductibilityKind != "":
		return e.DeductibilityKind
	}
	return e.Deductibility
}

func trimFloat(f float64) string {
	s := fmt.Sprintf("%.2f", f)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

var ExpenseDeductibilities = []string{"Full", "Partial", "None", "Amortization"}

type ExpenseFilter struct {
	FiscalYears          []int
	Deductibilities      []string
	CategoryGroupIds     []int
	TransactionSourceIds []int
}

type expenseListRequest struct {
	SearchText           string   `json:"SearchText"`
	StartIndex           int      `json:"StartIndex"`
	MaxResults           int      `json:"MaxResults"`
	SortBy               string   `json:"SortBy"`
	SortAsc              bool     `json:"SortAsc"`
	Deductibilities      []string `json:"Deductibilities"`
	CategoryGroupIds     []int    `json:"CategoryGroupIds"`
	TransactionSourceIds []int    `json:"TransactionSourceIds"`
	FiscalYears          []int    `json:"FiscalYears"`
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func newExpenseListRequest(startIndex, maxResults int, search string, f ExpenseFilter) expenseListRequest {
	return expenseListRequest{
		SearchText:           search,
		StartIndex:           startIndex,
		MaxResults:           maxResults,
		SortAsc:              true,
		Deductibilities:      orEmpty(f.Deductibilities),
		CategoryGroupIds:     orEmpty(f.CategoryGroupIds),
		TransactionSourceIds: orEmpty(f.TransactionSourceIds),
		FiscalYears:          orEmpty(f.FiscalYears),
	}
}

type ExpenseFilterOption struct {
	Id   int    `json:"Id"`
	Code string `json:"Code"`
	Name string `json:"Name"`
}

type ExpenseFilterOptions struct {
	CategoryGroups       []ExpenseFilterOption `json:"CategoryGroups"`
	Sources              []ExpenseFilterOption `json:"Sources"`
	HasAmortizedExpenses bool                  `json:"HasAmortizedExpenses"`
}

type ExpenseDeductibilityCategory struct {
	Code      string  `json:"Code"`
	Name      string  `json:"Name"`
	Gross     float64 `json:"Gross"`
	Reason    *string `json:"Reason"`
	IsLimited bool    `json:"IsLimited"`
}

type ExpenseDeductibilityRate struct {
	Percentage float64                        `json:"Percentage"`
	Gross      float64                        `json:"Gross"`
	Deductible float64                        `json:"Deductible"`
	Categories []ExpenseDeductibilityCategory `json:"Categories"`
}

type ExpenseDeductibility struct {
	Rates []ExpenseDeductibilityRate `json:"Rates"`
}

func (c *Client) ListExpenses(startIndex, maxResults int, search string, filter ExpenseFilter) (*ExpenseListResponse, error) {
	var result ExpenseListResponse
	if err := c.doJSON("POST", "/proxy/accounting/expenses/processed", "/expenses", newExpenseListRequest(startIndex, maxResults, search, filter), &result); err != nil {
		return nil, fmt.Errorf("failed to list expenses: %w", err)
	}
	return &result, nil
}

func (c *Client) GetExpenseFilterOptions() (*ExpenseFilterOptions, error) {
	var result ExpenseFilterOptions
	if err := c.doJSON("GET", "/proxy/accounting/expenses/filter-options", "/expenses", nil, &result); err != nil {
		return nil, fmt.Errorf("failed to get expense filters: %w", err)
	}
	return &result, nil
}

func (c *Client) GetExpenseDeductibility(uniqueCode string) (*ExpenseDeductibility, error) {
	code, err := pathCode(uniqueCode)
	if err != nil {
		return nil, err
	}
	var result ExpenseDeductibility
	if err := c.doJSON("GET", "/proxy/accounting/expenses/"+code+"/deductibility", "/expenses", nil, &result); err != nil {
		return nil, fmt.Errorf("failed to get expense deductibility: %w", err)
	}
	return &result, nil
}

func (c *Client) FindExpenseByCode(pageSize int, uniqueCode string) (*Expense, error) {
	uniqueCode = strings.TrimSpace(uniqueCode)
	if uniqueCode == "" {
		return nil, errors.New("missing expense code")
	}
	e, err := c.findExpense(pageSize, func(e Expense) bool { return strings.EqualFold(e.UniqueCode, uniqueCode) })
	if err != nil {
		return nil, err
	}
	if e == nil {
		return nil, fmt.Errorf("no expense with code %s, see solo-cli expenses (last column)", uniqueCode)
	}
	return e, nil
}

func (c *Client) FindExpenseByDocumentCode(pageSize int, documentCode string) (*Expense, error) {
	documentCode = strings.TrimSpace(documentCode)
	if documentCode == "" {
		return nil, errors.New("missing document code")
	}
	return c.findExpense(pageSize, func(e Expense) bool { return e.DocumentCode != nil && *e.DocumentCode == documentCode })
}

func (c *Client) findExpense(pageSize int, match func(Expense) bool) (*Expense, error) {
	var found *Expense
	_, err := fetchAll(pageSize, func(start, max int) ([]Expense, *int, error) {
		resp, err := c.ListExpenses(start, max, "", ExpenseFilter{})
		if err != nil {
			return nil, nil, err
		}
		for i := range resp.Items {
			if match(resp.Items[i]) {
				found = &resp.Items[i]
				return nil, nil, nil
			}
		}
		return resp.Items, resp.TotalResults, nil
	})
	if found != nil {
		return found, nil
	}
	if err != nil && !errors.Is(err, ErrListTruncated) {
		return nil, err
	}
	return nil, nil
}

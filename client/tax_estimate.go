package client

import (
	"bytes"
	"encoding/json"
	"fmt"
)

type TaxEstimate struct {
	FiscalYear              int                 `json:"FiscalYear"`
	TotalRevenues           *float64            `json:"TotalRevenues"`
	HasDeductibleExpenses   bool                `json:"HasDeductibleExpenses"`
	TotalDeductibleExpenses *float64            `json:"TotalDeductibleExpenses"`
	HasTaxableRevenue       bool                `json:"HasTaxableRevenue"`
	TaxableRevenue          *float64            `json:"TaxableRevenue"`
	IncomeTax               *float64            `json:"IncomeTax"`
	RetirementTax           *float64            `json:"RetirementTax"`
	HealthTax               *float64            `json:"HealthTax"`
	TotalTaxes              *float64            `json:"TotalTaxes"`
	TotalExpenses           *float64            `json:"TotalExpenses"`
	NetProfit               *float64            `json:"NetProfit"`
	IsTaxationReal          bool                `json:"IsTaxationReal"`
	IsTaxationStandard      bool                `json:"IsTaxationStandard"`
	RetirementBrackets      *RetirementBrackets `json:"RetirementBrackets"`
	NetProfitAllowance      *NetProfitAllowance `json:"NetProfitAllowance"`
	TaxSaving               *TaxSaving          `json:"TaxSaving"`
}

type RetirementBrackets struct {
	FirstThreshold          float64 `json:"FirstThreshold"`
	SecondThreshold         float64 `json:"SecondThreshold"`
	AmountBelowFirst        float64 `json:"AmountBelowFirst"`
	AmountBetweenThresholds float64 `json:"AmountBetweenThresholds"`
	AmountAboveSecond       float64 `json:"AmountAboveSecond"`
}

type NetProfitAllowance struct {
	Percentage float64 `json:"Percentage"`
	Allowance  float64 `json:"Allowance"`
	Used       float64 `json:"Used"`
	Remaining  float64 `json:"Remaining"`
}

type TaxSaving struct {
	HealthTax           float64 `json:"HealthTax"`
	IncomeTax           float64 `json:"IncomeTax"`
	Total               float64 `json:"Total"`
	MarginalPerThousand float64 `json:"MarginalPerThousand"`
}

func (n lenientNumber) float() float64 {
	if n.v == nil {
		return 0
	}
	return *n.v
}

func (e *TaxEstimate) UnmarshalJSON(b []byte) error {
	var raw struct {
		FiscalYear              lenientNumber
		TotalRevenues           lenientNumber
		HasDeductibleExpenses   lenientBool
		TotalDeductibleExpenses lenientNumber
		HasTaxableRevenue       lenientBool
		TaxableRevenue          lenientNumber
		IncomeTax               lenientNumber
		RetirementTax           lenientNumber
		HealthTax               lenientNumber
		TotalTaxes              lenientNumber
		TotalExpenses           lenientNumber
		NetProfit               lenientNumber
		IsTaxationReal          lenientBool
		IsTaxationStandard      lenientBool
		RetirementBrackets      json.RawMessage
		NetProfitAllowance      json.RawMessage
		TaxSaving               json.RawMessage
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*e = TaxEstimate{
		FiscalYear:              raw.FiscalYear.int(),
		TotalRevenues:           raw.TotalRevenues.v,
		HasDeductibleExpenses:   raw.HasDeductibleExpenses.v,
		TotalDeductibleExpenses: raw.TotalDeductibleExpenses.v,
		HasTaxableRevenue:       raw.HasTaxableRevenue.v,
		TaxableRevenue:          raw.TaxableRevenue.v,
		IncomeTax:               raw.IncomeTax.v,
		RetirementTax:           raw.RetirementTax.v,
		HealthTax:               raw.HealthTax.v,
		TotalTaxes:              raw.TotalTaxes.v,
		TotalExpenses:           raw.TotalExpenses.v,
		NetProfit:               raw.NetProfit.v,
		IsTaxationReal:          raw.IsTaxationReal.v,
		IsTaxationStandard:      raw.IsTaxationStandard.v,
	}
	var brackets struct {
		FirstThreshold, SecondThreshold, AmountBelowFirst, AmountBetweenThresholds, AmountAboveSecond lenientNumber
	}
	if decodeObject(raw.RetirementBrackets, &brackets) {
		e.RetirementBrackets = &RetirementBrackets{brackets.FirstThreshold.float(), brackets.SecondThreshold.float(),
			brackets.AmountBelowFirst.float(), brackets.AmountBetweenThresholds.float(), brackets.AmountAboveSecond.float()}
	}
	var allowance struct{ Percentage, Allowance, Used, Remaining lenientNumber }
	if decodeObject(raw.NetProfitAllowance, &allowance) {
		e.NetProfitAllowance = &NetProfitAllowance{allowance.Percentage.float(), allowance.Allowance.float(), allowance.Used.float(), allowance.Remaining.float()}
	}
	var saving struct{ HealthTax, IncomeTax, Total, MarginalPerThousand lenientNumber }
	if decodeObject(raw.TaxSaving, &saving) {
		e.TaxSaving = &TaxSaving{saving.HealthTax.float(), saving.IncomeTax.float(), saving.Total.float(), saving.MarginalPerThousand.float()}
	}
	return nil
}

func (e *TaxEstimate) HasFigures() bool {
	return e.IncomeTax != nil || e.RetirementTax != nil || e.HealthTax != nil || e.TotalTaxes != nil
}

func (e *TaxEstimate) Total() float64 {
	if e.TotalTaxes != nil {
		return *e.TotalTaxes
	}
	return valueOr0(e.IncomeTax) + valueOr0(e.RetirementTax) + valueOr0(e.HealthTax)
}

func (c *Client) GetTaxEstimate(fiscalYear int) (*TaxEstimate, error) {
	var e TaxEstimate
	path := fmt.Sprintf("/proxy/accounting/tax-declaration/tax-estimate/%d", fiscalYear)
	if err := c.doJSON("GET", path, "/dashboard", nil, &e); err != nil {
		return nil, fmt.Errorf("failed to get tax estimate: %w", err)
	}
	return &e, nil
}

func decodeObject(b json.RawMessage, out any) bool {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || b[0] != '{' {
		return false
	}
	return json.Unmarshal(b, out) == nil
}

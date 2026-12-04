package client

import (
	"fmt"
	"net/url"
	"strings"
)

type TaxDeclaration struct {
	TaxDeclarationType       string `json:"TaxDeclarationType"`
	ReportingPeriod          string `json:"ReportingPeriod"`
	FiledOn                  string `json:"FiledOn"`
	UniqueCode               string `json:"UniqueCode"`
	MimeType                 string `json:"MimeType"`
	OriginalFileName         string `json:"OriginalFileName"`
	DocumentTypeCode         string `json:"DocumentTypeCode"`
	IsFiledExternally        bool   `json:"IsFiledExternally"`
	DeclarationFiledManually bool   `json:"DeclarationFiledManually"`
}

type TaxDeclarationsResponse struct {
	Documents []TaxDeclaration `json:"Documents"`
}

type RegistrationDocument struct {
	UniqueCode       string `json:"UniqueCode"`
	OriginalFileName string `json:"OriginalFileName"`
	DocumentTypeCode string `json:"DocumentTypeCode"`
	MimeType         string `json:"MimeType"`
	ModifiedOn       string `json:"ModifiedOn"`
}

type RegistrationSection struct {
	DocumentTypeCode     string                 `json:"DocumentTypeCode"`
	Documents            []RegistrationDocument `json:"Documents"`
	AllowMultipleUploads bool                   `json:"AllowMultipleUploads"`
	HasDocuments         bool                   `json:"HasDocuments"`
	ShowHints            bool                   `json:"ShowHints"`
}

type RegistrationDocumentsResponse struct {
	Sections []RegistrationSection `json:"Sections"`
}

var registrationSectionTitles = map[string]string{
	"trade_register":                 "Acte infiintare",
	"trade_certificate_eu":           "Certificat de TVA intracomunitar",
	"trade_certificate_vat":          "Certificat de TVA",
	"trade_register_change":          "Modificari PFA",
	"notarial_power_of_attorney":     "Procura notariala",
	"notarial_power_of_attorney_raw": "Procura notariala",
}

func (s RegistrationSection) Title() string {
	if t, ok := registrationSectionTitles[s.DocumentTypeCode]; ok {
		return t
	}
	return "Alte acte"
}

func (c *Client) ListTaxDeclarations() ([]TaxDeclaration, error) {
	var result TaxDeclarationsResponse
	if err := c.doJSON("GET", "/api/documents/tax-declarations", "/documents", nil, &result); err != nil {
		return nil, fmt.Errorf("failed to list tax declarations: %w", err)
	}
	return result.Documents, nil
}

func (c *Client) ListRegistrationDocuments() ([]RegistrationSection, error) {
	var result RegistrationDocumentsResponse
	if err := c.doJSON("GET", "/api/documents/registration-documents", "/documents", nil, &result); err != nil {
		return nil, fmt.Errorf("failed to list registration documents: %w", err)
	}
	return result.Sections, nil
}

func (c *Client) DownloadDocument(uniqueCode string) (*DownloadedFile, error) {
	code, err := pathCode(uniqueCode)
	if err != nil {
		return nil, err
	}
	return c.downloadNamed("/api/documents/download/"+code, "/documents", "document")
}

func (c *Client) DownloadRegistrationBulk(documentTypeCode string) (*DownloadedFile, error) {
	code, err := pathCode(documentTypeCode)
	if err != nil {
		return nil, err
	}
	return c.downloadNamed("/api/documents/download-bulk/"+code, "/documents/company", "PFA documents")
}

func (c *Client) DownloadFinancialDocument(documentCode string) (*DownloadedFile, error) {
	code, err := pathCode(documentCode)
	if err != nil {
		return nil, err
	}
	return c.downloadNamed("/api/financial-documents/download/"+code, "/expenses", "document")
}

func (c *Client) downloadNamed(path, referer, what string) (*DownloadedFile, error) {
	f, err := c.download(path, referer)
	if err != nil {
		return nil, fmt.Errorf("failed to download %s: %w", what, err)
	}
	return f, nil
}

func pathCode(code string) (string, error) {
	code = strings.TrimSpace(code)
	if code == "" || code == "." || code == ".." {
		return "", fmt.Errorf("missing document code")
	}
	return url.PathEscape(code), nil
}

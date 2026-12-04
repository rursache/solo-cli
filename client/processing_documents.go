package client

import (
	"errors"
	"fmt"
	"strings"
)

const (
	ProcessingSourceUpload   = "falcon-raw"
	ProcessingSourceEFactura = "spv"
)

const defaultRejectedExplanation = "Scrie-ne și îți spunem ce lipsește."

type ProcessingDocument struct {
	DocumentUniqueCode string   `json:"DocumentUniqueCode"`
	OriginalFileName   string   `json:"OriginalFileName"`
	DocumentSourceCode string   `json:"DocumentSourceCode"`
	EnteredOn          string   `json:"EnteredOn"`
	DaysWaiting        int      `json:"DaysWaiting"`
	EstimatedReadyOn   string   `json:"EstimatedReadyOn"`
	Tier               string   `json:"Tier"`
	HasPreview         bool     `json:"HasPreview"`
	PartyName          *string  `json:"PartyName"`
	Total              *float64 `json:"Total"`
	CurrencyCode       *string  `json:"CurrencyCode"`
}

func (d ProcessingDocument) IsEFactura() bool {
	return d.DocumentSourceCode == ProcessingSourceEFactura
}

func (d ProcessingDocument) IsOverdue() bool {
	return strings.EqualFold(d.Tier, "late")
}

func (d ProcessingDocument) Name() string {
	if d.OriginalFileName != "" {
		return d.OriginalFileName
	}
	return d.DocumentUniqueCode
}

type ProcessingDocumentResponse struct {
	Items        []ProcessingDocument `json:"Items"`
	TotalResults *int                 `json:"TotalResults"`
}

type RejectedDocument struct {
	DocumentUniqueCode     string   `json:"DocumentUniqueCode"`
	PartyName              *string  `json:"PartyName"`
	OriginalFileName       string   `json:"OriginalFileName"`
	DocumentSourceCode     string   `json:"DocumentSourceCode"`
	Total                  *float64 `json:"Total"`
	CurrencyCode           *string  `json:"CurrencyCode"`
	TransactionDate        *string  `json:"TransactionDate"`
	UploadedOn             string   `json:"UploadedOn"`
	AllowResubmit          bool     `json:"AllowResubmit"`
	ReasonCode             *string  `json:"ReasonCode"`
	ReasonName             *string  `json:"ReasonName"`
	ReasonShortDescription *string  `json:"ReasonShortDescription"`
	ReasonExplanation      *string  `json:"ReasonExplanation"`
	ReasonComment          *string  `json:"ReasonComment"`
}

func nonEmpty(s *string) (string, bool) {
	if s == nil {
		return "", false
	}
	v := strings.TrimSpace(*s)
	return v, v != ""
}

func (d RejectedDocument) Name() string {
	if d.OriginalFileName != "" {
		return d.OriginalFileName
	}
	return d.DocumentUniqueCode
}

func (d RejectedDocument) IsEFactura() bool {
	return d.DocumentSourceCode == ProcessingSourceEFactura
}

func (d RejectedDocument) ReasonLabel() string {
	if v, ok := nonEmpty(d.ReasonName); ok {
		return v
	}
	return "De verificat"
}

func (d RejectedDocument) Explanation() string {
	for _, s := range []*string{d.ReasonExplanation, d.ReasonShortDescription, d.ReasonComment} {
		if v, ok := nonEmpty(s); ok {
			return v
		}
	}
	return defaultRejectedExplanation
}

func (d RejectedDocument) Reason() string {
	return d.ReasonLabel() + ": " + d.Explanation()
}

func (d RejectedDocument) ActionText() string {
	if d.AllowResubmit {
		return "upload again"
	}
	return "not counted for taxes"
}

type RejectedDocumentResponse struct {
	Items        []RejectedDocument `json:"Items"`
	TotalResults *int               `json:"TotalResults"`
}

type ProcessingSourceCount struct {
	DocumentSourceCode string `json:"DocumentSourceCode"`
	Count              int    `json:"Count"`
}

type ProcessingSummary struct {
	TotalDocuments int                     `json:"TotalDocuments"`
	BySource       []ProcessingSourceCount `json:"BySource"`
}

func (s *ProcessingSummary) Count(source string) int {
	n := 0
	for _, b := range s.BySource {
		if b.DocumentSourceCode == source {
			n += b.Count
		}
	}
	return n
}

type RejectedSummary struct {
	ToResolve     int `json:"ToResolve"`
	JustSoYouKnow int `json:"JustSoYouKnow"`
}

func (s *RejectedSummary) Total() int {
	return s.ToResolve + s.JustSoYouKnow
}

type ProcessingDocumentFile struct {
	Ok           bool    `json:"Ok"`
	ErrorMessage *string `json:"ErrorMessage"`
	DownloadUrl  string  `json:"DownloadUrl"`
	FileName     string  `json:"FileName"`
	MimeType     string  `json:"MimeType"`
}

type processingRequest struct {
	SearchText string `json:"SearchText"`
	StartIndex int    `json:"StartIndex"`
	MaxResults int    `json:"MaxResults"`
	SortBy     string `json:"SortBy"`
	SortAsc    bool   `json:"SortAsc"`
}

func (c *Client) ListProcessingDocuments(startIndex, maxResults int, search string) (*ProcessingDocumentResponse, error) {
	var result ProcessingDocumentResponse
	body := processingRequest{SearchText: search, StartIndex: startIndex, MaxResults: maxResults, SortAsc: true}
	if err := c.doJSON("POST", "/api/processing-documents/list", "/expenses", body, &result); err != nil {
		return nil, fmt.Errorf("failed to list documents in processing: %w", err)
	}
	return &result, nil
}

func (c *Client) ListRejectedDocuments(startIndex, maxResults int) (*RejectedDocumentResponse, error) {
	var result RejectedDocumentResponse
	body := struct{ StartIndex, MaxResults int }{startIndex, maxResults}
	if err := c.doJSON("POST", "/api/processing-documents/rejected", "/expenses", body, &result); err != nil {
		return nil, fmt.Errorf("failed to list rejected expense documents: %w", err)
	}
	return &result, nil
}

func (c *Client) GetProcessingSummary() (*ProcessingSummary, error) {
	var result ProcessingSummary
	if err := c.doJSON("GET", "/api/processing-documents/summary", "/expenses", nil, &result); err != nil {
		return nil, fmt.Errorf("failed to get documents in processing summary: %w", err)
	}
	return &result, nil
}

func (c *Client) GetRejectedSummary() (*RejectedSummary, error) {
	var result RejectedSummary
	if err := c.doJSON("GET", "/api/processing-documents/rejected-summary", "/expenses", nil, &result); err != nil {
		return nil, fmt.Errorf("failed to get rejected documents summary: %w", err)
	}
	return &result, nil
}

func (c *Client) GetProcessingDocumentFile(findoc string) (*ProcessingDocumentFile, error) {
	code, err := pathCode(findoc)
	if err != nil {
		return nil, err
	}
	var result ProcessingDocumentFile
	if err := c.doJSON("GET", "/api/processing-documents/"+code+"/file", "/expenses", nil, &result); err != nil {
		return nil, fmt.Errorf("failed to get document file: %w", err)
	}
	if !result.Ok {
		if msg, ok := nonEmpty(result.ErrorMessage); ok {
			return nil, fmt.Errorf("failed to get document file: %s", msg)
		}
		return nil, errors.New("failed to get document file: SOLO.ro refused the request")
	}
	return &result, nil
}

func (c *Client) DownloadProcessingDocument(findoc string, original bool) (*DownloadedFile, error) {
	return c.downloadProcessing(findoc, original, "/expenses")
}

func (c *Client) downloadProcessing(findoc string, original bool, referer string) (*DownloadedFile, error) {
	code, err := pathCode(findoc)
	if err != nil {
		return nil, err
	}
	path := "/api/processing-documents/" + code + "/download"
	if original {
		path += "?original=true"
	}
	return c.downloadNamed(path, referer, "document")
}

func (c *Client) DeleteProcessingDocument(findoc string) error {
	code, err := pathCode(findoc)
	if err != nil {
		return err
	}
	var result struct{ Ok bool }
	if err := c.doJSON("DELETE", "/api/processing-documents/"+code, "/expenses", nil, &result); err != nil {
		return fmt.Errorf("failed to delete document: %w", err)
	}
	if !result.Ok {
		return errors.New("SOLO.ro refused to delete the document")
	}
	return nil
}

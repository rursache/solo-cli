package client

import "fmt"

type QueuedRevenue struct {
	Id                 int    `json:"Id"`
	DocumentUniqueCode string `json:"DocumentUniqueCode"`
	DocumentCode       string `json:"DocumentCode"`
	DocumentName       string `json:"DocumentName"`
	DocumentMimeType   string `json:"DocumentMimeType"`
	CreatedOn          string `json:"CreatedOn"`
	DaysPassed         int    `json:"DaysPassed"`
	ProcessingDeadline string `json:"ProcessingDeadline"`
	IsOverdue          bool   `json:"IsOverdue"`
}

type QueuedRevenueResponse struct {
	Items        []QueuedRevenue `json:"Items"`
	TotalResults *int            `json:"TotalResults"`
}

type RejectedRevenue struct {
	Id                 int    `json:"Id"`
	DocumentUniqueCode string `json:"DocumentUniqueCode"`
	DocumentCode       string `json:"DocumentCode"`
	DocumentName       string `json:"DocumentName"`
	DocumentMimeType   string `json:"DocumentMimeType"`
	Reason             string `json:"Reason"`
	AllowResubmit      bool   `json:"AllowResubmit"`
	CreatedOn          string `json:"CreatedOn"`
	RejectedOn         string `json:"RejectedOn"`
	DaysPassed         int    `json:"DaysPassed"`
}

type RejectedRevenueResponse struct {
	Items        []RejectedRevenue `json:"Items"`
	TotalResults *int              `json:"TotalResults"`
}

func (c *Client) ListQueuedRevenues(startIndex, maxResults int, search string) (*QueuedRevenueResponse, error) {
	var result QueuedRevenueResponse
	if err := c.doJSON("POST", "/proxy/accounting/revenues/queued", "/revenues", newListRequest(startIndex, maxResults, search), &result); err != nil {
		return nil, fmt.Errorf("failed to list queued revenue documents: %w", err)
	}
	return &result, nil
}

func (c *Client) ListRejectedRevenues(startIndex, maxResults int) (*RejectedRevenueResponse, error) {
	var result RejectedRevenueResponse
	if err := c.doJSON("POST", "/proxy/accounting/revenues/rejected", "/revenues", newListRequest(startIndex, maxResults, ""), &result); err != nil {
		return nil, fmt.Errorf("failed to list rejected revenue documents: %w", err)
	}
	return &result, nil
}

func (c *Client) DeleteRevenueDocument(id int) error {
	path := fmt.Sprintf("/proxy/accounting/revenues/%d", id)
	if err := c.doJSON("DELETE", path, "/revenues", nil, nil); err != nil {
		return fmt.Errorf("failed to delete revenue document: %w", err)
	}
	return nil
}

func (q QueuedRevenue) Code() string {
	return preferredCode(q.DocumentUniqueCode, q.DocumentCode)
}

func (r RejectedRevenue) Code() string {
	return preferredCode(r.DocumentUniqueCode, r.DocumentCode)
}

func preferredCode(unique, code string) string {
	if unique != "" {
		return unique
	}
	return code
}

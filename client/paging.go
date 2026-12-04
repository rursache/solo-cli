package client

import (
	"errors"
	"reflect"
)

const DefaultPageSize = 100

const maxListPages = 1000

var ErrListTruncated = errors.New("list truncated, SOLO.ro kept returning pages")

func fetchAll[T any](pageSize int, page func(start, max int) ([]T, *int, error)) ([]T, error) {
	if pageSize <= 0 {
		pageSize = DefaultPageSize
	}
	var all, prev []T
	for n := 0; n < maxListPages; n++ {
		items, total, err := page(len(all), pageSize)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			return all, nil
		}
		if n > 0 && reflect.DeepEqual(items, prev) {
			return all, ErrListTruncated
		}
		all = append(all, items...)
		prev = items
		if total != nil {
			if len(all) >= *total {
				return all, nil
			}
		} else if len(items) < pageSize {
			return all, nil
		}
	}
	return all, ErrListTruncated
}

func (c *Client) ListAllRevenues(pageSize int, search string) ([]Revenue, error) {
	return fetchAll(pageSize, func(start, max int) ([]Revenue, *int, error) {
		resp, err := c.ListRevenues(start, max, search)
		if err != nil {
			return nil, nil, err
		}
		return resp.Items, resp.TotalResults, nil
	})
}

func (c *Client) ListAllExpenses(pageSize int, search string, filter ExpenseFilter) ([]Expense, error) {
	return fetchAll(pageSize, func(start, max int) ([]Expense, *int, error) {
		resp, err := c.ListExpenses(start, max, search, filter)
		if err != nil {
			return nil, nil, err
		}
		return resp.Items, resp.TotalResults, nil
	})
}

func (c *Client) ListAllProcessingDocuments(pageSize int, search string) ([]ProcessingDocument, error) {
	return fetchAll(pageSize, func(start, max int) ([]ProcessingDocument, *int, error) {
		resp, err := c.ListProcessingDocuments(start, max, search)
		if err != nil {
			return nil, nil, err
		}
		return resp.Items, resp.TotalResults, nil
	})
}

func (c *Client) ListAllRejectedDocuments(pageSize int) ([]RejectedDocument, error) {
	return fetchAll(pageSize, func(start, max int) ([]RejectedDocument, *int, error) {
		resp, err := c.ListRejectedDocuments(start, max)
		if err != nil {
			return nil, nil, err
		}
		return resp.Items, resp.TotalResults, nil
	})
}

func (c *Client) ListAllQueuedRevenues(pageSize int, search string) ([]QueuedRevenue, error) {
	return fetchAll(pageSize, func(start, max int) ([]QueuedRevenue, *int, error) {
		resp, err := c.ListQueuedRevenues(start, max, search)
		if err != nil {
			return nil, nil, err
		}
		return resp.Items, resp.TotalResults, nil
	})
}

func (c *Client) ListAllRejectedRevenues(pageSize int) ([]RejectedRevenue, error) {
	return fetchAll(pageSize, func(start, max int) ([]RejectedRevenue, *int, error) {
		resp, err := c.ListRejectedRevenues(start, max)
		if err != nil {
			return nil, nil, err
		}
		return resp.Items, resp.TotalResults, nil
	})
}

func (c *Client) ListAllEFactura(pageSize int, search string) ([]EFactura, error) {
	return fetchAll(pageSize, func(start, max int) ([]EFactura, *int, error) {
		resp, err := c.ListEFactura(start, max, search)
		if err != nil {
			return nil, nil, err
		}
		return resp.Items, nil, nil
	})
}

func (c *Client) ListAllCustomers(pageSize int, search string) ([]Customer, error) {
	return fetchAll(pageSize, func(start, max int) ([]Customer, *int, error) {
		resp, err := c.ListCustomers(start, max, search)
		if err != nil {
			return nil, nil, err
		}
		return resp.Items, resp.TotalResults, nil
	})
}

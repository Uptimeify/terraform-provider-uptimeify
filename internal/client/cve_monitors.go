package client

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// CveMonitor is the row of /api/cve-monitors (server/lib/api-contract/cve-monitors.ts).
type CveMonitor struct {
	ID                   int64      `json:"id"`
	PublicID             string     `json:"publicId"`
	OrganizationID       int64      `json:"organizationId"`
	CustomerID           int64      `json:"customerId"`
	Name                 string     `json:"name"`
	Products             []CveEntry `json:"products"`
	ProductCount         int64      `json:"productCount"`
	Slots                int64      `json:"slots"`
	Status               string     `json:"status"`
	ManagementType       string     `json:"managementType"`
	DigestInterval       string     `json:"digestInterval"`
	DigestHour           int64      `json:"digestHour"`
	DigestWeekday        int64      `json:"digestWeekday"`
	DigestTimezone       string     `json:"digestTimezone"`
	ImmediateMinSeverity *string    `json:"immediateMinSeverity"`
	ImmediateOnKev       bool       `json:"immediateOnKev"`
	NotifyIm             bool       `json:"notifyIm"`
}

type CveEntry struct {
	Product struct {
		Slug string `json:"slug"`
	} `json:"product"`
	Branch      *string  `json:"branch"`
	Version     *string  `json:"version"`
	Versions    []string `json:"versions"`
	MinSeverity string   `json:"minSeverity"`
}

type CveProductBranch struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// CveProduct is one catalog product of GET /api/cve-products.
type CveProduct struct {
	Slug            string             `json:"slug"`
	Name            string             `json:"name"`
	Vendor          *string            `json:"vendor"`
	Category        *string            `json:"category"`
	Source          string             `json:"source"`
	Branches        []CveProductBranch `json:"branches"`
	SupportsVersion bool               `json:"supportsVersion"`
}

const cveMonitorPath = "/api/cve-monitors"

func (c *Client) GetCveMonitor(ctx context.Context, id string) (*CveMonitor, error) {
	var m CveMonitor
	return &m, c.Do(ctx, http.MethodGet, cveMonitorPath+"/"+url.PathEscape(id), nil, &m)
}

func (c *Client) CreateCveMonitor(ctx context.Context, body map[string]any) (*CveMonitor, error) {
	var m CveMonitor
	return &m, c.Do(ctx, http.MethodPost, cveMonitorPath, body, &m)
}

// UpdateCveMonitor sends only the keys in patch; products replaces the whole list.
func (c *Client) UpdateCveMonitor(ctx context.Context, id string, patch map[string]any) (*CveMonitor, error) {
	var m CveMonitor
	return &m, c.Do(ctx, http.MethodPatch, cveMonitorPath+"/"+url.PathEscape(id), patch, &m)
}

func (c *Client) DeleteCveMonitor(ctx context.Context, id string) error {
	return c.Do(ctx, http.MethodDelete, cveMonitorPath+"/"+url.PathEscape(id), nil, nil)
}

// ListCveProducts reads every page of GET /api/cve-products, optionally filtered by search and category.
func (c *Client) ListCveProducts(ctx context.Context, search, category string) ([]CveProduct, error) {
	var all []CveProduct
	for page := 1; ; page++ {
		q := url.Values{"page": {strconv.Itoa(page)}, "perPage": {"200"}}
		if search != "" {
			q.Set("search", search)
		}
		if category != "" {
			q.Set("category", category)
		}
		var out struct {
			Items []CveProduct `json:"items"`
			Total int          `json:"total"`
		}
		if err := c.Do(ctx, http.MethodGet, "/api/cve-products?"+q.Encode(), nil, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Items...)
		if len(out.Items) == 0 || len(all) >= out.Total {
			return all, nil
		}
	}
}

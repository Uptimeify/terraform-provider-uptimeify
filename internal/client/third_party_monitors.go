package client

import (
	"context"
	"net/http"
	"net/url"
)

// ThirdPartyMonitor is the row of /api/third-party-monitors
// (server/lib/api-contract/third-party-monitors.ts) without the live provider status.
type ThirdPartyMonitor struct {
	ID             int64                `json:"id"`
	PublicID       string               `json:"publicId"`
	OrganizationID int64                `json:"organizationId"`
	CustomerID     int64                `json:"customerId"`
	Name           string               `json:"name"`
	Providers      []ThirdPartyProvider `json:"providers"`
	Status         string               `json:"status"`
	ManagementType string               `json:"managementType"`
}

type ThirdPartyProvider struct {
	Provider struct {
		Slug string `json:"slug"`
	} `json:"provider"`
	ComponentIDs  []int64  `json:"componentIds"`
	AlertStatuses []string `json:"alertStatuses"`
}

const thirdPartyPath = "/api/third-party-monitors"

func (c *Client) GetThirdPartyMonitor(ctx context.Context, id string) (*ThirdPartyMonitor, error) {
	var m ThirdPartyMonitor
	return &m, c.Do(ctx, http.MethodGet, thirdPartyPath+"/"+url.PathEscape(id), nil, &m)
}

func (c *Client) CreateThirdPartyMonitor(ctx context.Context, body map[string]any) (*ThirdPartyMonitor, error) {
	var m ThirdPartyMonitor
	return &m, c.Do(ctx, http.MethodPost, thirdPartyPath, body, &m)
}

// UpdateThirdPartyMonitor sends only the keys in patch; providers replaces the whole list.
func (c *Client) UpdateThirdPartyMonitor(ctx context.Context, id string, patch map[string]any) (*ThirdPartyMonitor, error) {
	var m ThirdPartyMonitor
	return &m, c.Do(ctx, http.MethodPatch, thirdPartyPath+"/"+url.PathEscape(id), patch, &m)
}

func (c *Client) DeleteThirdPartyMonitor(ctx context.Context, id string) error {
	return c.Do(ctx, http.MethodDelete, thirdPartyPath+"/"+url.PathEscape(id), nil, nil)
}

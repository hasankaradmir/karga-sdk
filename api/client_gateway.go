package api

import (
	"context"
)

// GatewayRoutes implements Backend.
func (c *Client) GatewayRoutes(ctx context.Context) ([]Exposed, error) {
	return call[[]Exposed](ctx, c, "/v1/gateway/routes", struct{}{})
}

// GatewayHealth implements Backend.
func (c *Client) GatewayHealth(ctx context.Context) (State, error) {
	return call[State](ctx, c, "/v1/gateway/health", struct{}{})
}

// GatewaySettings implements Backend.
func (c *Client) GatewaySettings(ctx context.Context) (Settings, map[string][]string, error) {
	out, err := call[gatewaySettings](ctx, c, "/v1/gateway/settings", struct{}{})
	return out.Settings, out.Users, err
}

// DiffGateway implements Backend.
func (c *Client) DiffGateway(ctx context.Context, doc GatewayDocument) (GatewayPlan, error) {
	return call[GatewayPlan](ctx, c, "/v1/gateway/diff", doc)
}

// ApplyGateway implements Backend.
func (c *Client) ApplyGateway(ctx context.Context, req GatewayApplyRequest) (GatewayRevision, error) {
	return call[GatewayRevision](ctx, c, "/v1/gateway/apply", req)
}

// ExportGateway implements Backend.
func (c *Client) ExportGateway(ctx context.Context, req GatewayExportRequest) (GatewayDocument, error) {
	return call[GatewayDocument](ctx, c, "/v1/gateway/export", req)
}

// GatewayHistory implements Backend.
func (c *Client) GatewayHistory(ctx context.Context) ([]GatewayRevision, error) {
	return call[[]GatewayRevision](ctx, c, "/v1/gateway/history", struct{}{})
}

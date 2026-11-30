package api

import (
	"context"
)

// ListGatewayRoutes implements Backend.
func (c *Client) ListGatewayRoutes(ctx context.Context) ([]Exposed, error) {
	return read[[]Exposed](ctx, c, "/v1/gateway/routes", struct{}{})
}

// GetGatewayHealth implements Backend.
func (c *Client) GetGatewayHealth(ctx context.Context) (GatewayState, error) {
	return read[GatewayState](ctx, c, "/v1/gateway/health", struct{}{})
}

// GetGatewaySettings implements Backend.
func (c *Client) GetGatewaySettings(ctx context.Context) (GatewaySettings, error) {
	return read[GatewaySettings](ctx, c, "/v1/gateway/settings", struct{}{})
}

// DiffGateway implements Backend.
func (c *Client) DiffGateway(ctx context.Context, doc GatewayDocument) (GatewayPlan, error) {
	return read[GatewayPlan](ctx, c, "/v1/gateway/diff", doc)
}

// ApplyGateway implements Backend.
func (c *Client) ApplyGateway(ctx context.Context, req GatewayApplyRequest) (GatewayRevision, error) {
	return call[GatewayRevision](ctx, c, "/v1/gateway/apply", req)
}

// GetGateway implements Backend.
func (c *Client) GetGateway(ctx context.Context, req GatewayGetRequest) (GatewayDocument, error) {
	return read[GatewayDocument](ctx, c, "/v1/gateway/get", req)
}

// ListGatewayHistory implements Backend.
func (c *Client) ListGatewayHistory(ctx context.Context) ([]GatewayRevision, error) {
	return read[[]GatewayRevision](ctx, c, "/v1/gateway/history", struct{}{})
}

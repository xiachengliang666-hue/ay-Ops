package productmigration

import (
	"context"

	"github.com/google/uuid"
)

// PublishRequest is what a publisher receives for one listing.
type PublishRequest struct {
	TenantID  int64
	ItemID    uuid.UUID
	Platform  string
	Converted Converted
}

// PublishResult is the outcome for one listing. Code and Params are rendered
// by the client; ExternalRef identifies the created listing, if any.
type PublishResult struct {
	OK          bool
	Code        string
	Params      map[string]any
	ExternalRef string
}

// Publisher is the target-platform adapter. A real adapter must implement it
// behind explicit approval; none is registered by default, so publishing fails
// closed unless the simulated publisher is wired in.
type Publisher interface {
	Mode() string
	Publish(ctx context.Context, req PublishRequest) PublishResult
}

// SimulatedPublisher evaluates publish-time rules locally. It performs no
// network access and creates no listing on any platform.
type SimulatedPublisher struct{}

// Mode reports that nothing is sent to a platform.
func (SimulatedPublisher) Mode() string { return ModeSimulated }

// Publish fails a listing whose SKU price is below that SKU's minimum publish
// price and accepts every other listing.
func (SimulatedPublisher) Publish(_ context.Context, req PublishRequest) PublishResult {
	for _, sku := range req.Converted.SKUs {
		if sku.Price != nil && sku.MinPublishPrice != nil && *sku.Price < *sku.MinPublishPrice {
			return PublishResult{Code: "below_min_publish_price", Params: map[string]any{
				"skuCode": sku.SKUCode, "price": *sku.Price, "minPublishPrice": *sku.MinPublishPrice,
			}}
		}
	}
	return PublishResult{OK: true, Code: "simulated_created", ExternalRef: "SIM-" + req.ItemID.String()[:8]}
}

package standardproduct

import (
	"time"

	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/pkg/model"
	"gorm.io/datatypes"
)

// Standard product (SPU) lifecycle.
const (
	StatusActive   = "active"
	StatusArchived = "archived"
)

// Link states between a platform product and a standard product.
const (
	LinkAutoMatched   = "auto_matched"
	LinkPendingReview = "pending_review"
	LinkConfirmed     = "confirmed"
	LinkRejected      = "rejected"
)

// How a link was produced.
const (
	MatchedByRule   = "rule"
	MatchedByManual = "manual"
)

// StandardProduct is the HUB standard SPU shared by many platform products.
type StandardProduct struct {
	model.Base
	TenantID     int64          `gorm:"not null;uniqueIndex:ux_standard_product_tenant_code;index" json:"tenantId"`
	Code         string         `gorm:"size:64;not null;uniqueIndex:ux_standard_product_tenant_code" json:"code"`
	Name         string         `gorm:"size:512;not null;index" json:"name"`
	Brand        string         `gorm:"size:128;index" json:"brand,omitempty"`
	ModelCode    string         `gorm:"size:128;index" json:"modelCode,omitempty"`
	Category     string         `gorm:"size:255" json:"category,omitempty"`
	Attrs        datatypes.JSON `gorm:"type:jsonb" json:"attrs,omitempty"`
	MainImageURL string         `gorm:"size:2048" json:"mainImageUrl,omitempty"`
	Status       string         `gorm:"size:24;not null;default:active;index" json:"status"`
	CreatedBy    *uuid.UUID     `gorm:"type:char(36);index" json:"createdBy,omitempty"`
}

func (StandardProduct) TableName() string { return "standard_products" }

// Link binds one platform product (products.id) to one standard product.
// A platform product has at most one link per tenant; a rejected link is kept
// so automatic matching never re-proposes it.
type Link struct {
	model.Base
	TenantID          int64          `gorm:"not null;uniqueIndex:ux_standard_link_product;index" json:"tenantId"`
	ProductID         uuid.UUID      `gorm:"type:char(36);not null;uniqueIndex:ux_standard_link_product" json:"productId"`
	StandardProductID uuid.UUID      `gorm:"type:char(36);not null;index" json:"standardProductId"`
	Confidence        int            `gorm:"not null;default:0" json:"confidence"`
	Status            string         `gorm:"size:24;not null;index" json:"status"`
	MatchedBy         string         `gorm:"size:16;not null;default:rule" json:"matchedBy"`
	Signals           datatypes.JSON `gorm:"type:jsonb" json:"signals,omitempty"`
	ReviewedBy        *uuid.UUID     `gorm:"type:char(36)" json:"reviewedBy,omitempty"`
	ReviewedAt        *time.Time     `json:"reviewedAt,omitempty"`
}

func (Link) TableName() string { return "standard_product_links" }

package pricemonitor

import (
	"time"

	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/pkg/model"
	"gorm.io/datatypes"
)

// Monitor lifecycle.
const (
	StatusActive = "active"
	StatusPaused = "paused"
)

// Where a price observation came from. Prices are always entered by a person
// or imported; this module never fetches prices from a platform.
const (
	SourceManual = "manual"
	SourceImport = "import"
)

// Alert kinds. The alert text is rendered by the client from kind + detail so
// it can be localized; no display text is stored.
const (
	AlertBelowTarget = "below_target"
	AlertPriceDrop   = "price_drop"
	AlertBelowGuide  = "below_guide"
)

// Alert lifecycle and severity.
const (
	AlertOpen         = "open"
	AlertAcknowledged = "acknowledged"

	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// Monitor tracks the price of one platform listing over time. It may be bound
// to a local product (products.id); that binding is what lets cross-platform
// comparison reach it through standard-product links.
type Monitor struct {
	model.Base
	TenantID         int64      `gorm:"not null;index" json:"tenantId"`
	Name             string     `gorm:"size:255;not null" json:"name"`
	Platform         string     `gorm:"size:32;not null;index" json:"platform"`
	SourceURL        string     `gorm:"size:2048" json:"sourceUrl,omitempty"`
	ProductID        *uuid.UUID `gorm:"type:char(36);index" json:"productId,omitempty"`
	Currency         string     `gorm:"size:16;not null;default:CNY" json:"currency"`
	TargetPrice      *float64   `json:"targetPrice,omitempty"`
	DropThresholdPct float64    `gorm:"not null;default:0" json:"dropThresholdPct"`
	Status           string     `gorm:"size:16;not null;default:active;index" json:"status"`
	LastPrice        *float64   `json:"lastPrice,omitempty"`
	LastObservedAt   *time.Time `json:"lastObservedAt,omitempty"`
	CreatedBy        *uuid.UUID `gorm:"type:char(36)" json:"createdBy,omitempty"`
}

func (Monitor) TableName() string { return "price_monitors" }

// Point is one observed price.
type Point struct {
	model.Base
	TenantID   int64     `gorm:"not null;index" json:"tenantId"`
	MonitorID  uuid.UUID `gorm:"type:char(36);not null;index:idx_price_point_monitor_time,priority:1" json:"monitorId"`
	Price      float64   `gorm:"not null" json:"price"`
	ObservedAt time.Time `gorm:"not null;index:idx_price_point_monitor_time,priority:2" json:"observedAt"`
	Source     string    `gorm:"size:16;not null;default:manual" json:"source"`
}

func (Point) TableName() string { return "price_points" }

// Alert records a threshold breach. It is an in-app record only; no outbound
// notification is sent.
type Alert struct {
	model.Base
	TenantID          int64          `gorm:"not null;index" json:"tenantId"`
	MonitorID         uuid.UUID      `gorm:"type:char(36);not null;index" json:"monitorId"`
	StandardProductID *uuid.UUID     `gorm:"type:char(36);index" json:"standardProductId,omitempty"`
	Kind              string         `gorm:"size:24;not null;index" json:"kind"`
	Severity          string         `gorm:"size:16;not null" json:"severity"`
	Detail            datatypes.JSON `gorm:"type:jsonb" json:"detail,omitempty"`
	Status            string         `gorm:"size:16;not null;default:open;index" json:"status"`
	AcknowledgedBy    *uuid.UUID     `gorm:"type:char(36)" json:"acknowledgedBy,omitempty"`
	AcknowledgedAt    *time.Time     `json:"acknowledgedAt,omitempty"`
}

func (Alert) TableName() string { return "price_alerts" }

// Guide is the reference price for a standard product. A platform price lower
// than guide × (1 − gap%) is a price-breach ("乱价") alert.
type Guide struct {
	model.Base
	TenantID          int64     `gorm:"not null;uniqueIndex:ux_price_guide_standard" json:"tenantId"`
	StandardProductID uuid.UUID `gorm:"type:char(36);not null;uniqueIndex:ux_price_guide_standard" json:"standardProductId"`
	GuidePrice        float64   `gorm:"not null" json:"guidePrice"`
	GapPct            float64   `gorm:"not null;default:10" json:"gapPct"`
	Currency          string    `gorm:"size:16;not null;default:CNY" json:"currency"`
}

func (Guide) TableName() string { return "price_guides" }

package productmigration

import (
	"time"

	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/pkg/model"
	"gorm.io/datatypes"
)

// Task lifecycle: draft → converted → validated → publishing → completed.
// Converting or validating again is allowed until the task is completed.
const (
	TaskDraft      = "draft"
	TaskConverted  = "converted"
	TaskValidated  = "validated"
	TaskPublishing = "publishing"
	TaskCompleted  = "completed"
)

// Item lifecycle.
const (
	ItemPending   = "pending"
	ItemConverted = "converted"
	ItemReady     = "ready"
	ItemBlocked   = "blocked"
	ItemPublished = "published"
	ItemFailed    = "failed"
)

// How a task publishes. Only the simulated publisher exists: no platform is
// called and no real listing is created.
const ModeSimulated = "simulated"

// Issue severities and phases.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"

	PhaseConvert  = "convert"
	PhaseValidate = "validate"
	PhasePublish  = "publish"
)

// Task moves the products of selected standard products from one platform to
// another through standardize → convert → validate → publish.
type Task struct {
	model.Base
	TenantID       int64      `gorm:"not null;index" json:"tenantId"`
	Name           string     `gorm:"size:128" json:"name,omitempty"`
	SourcePlatform string     `gorm:"size:32;not null" json:"sourcePlatform"`
	TargetPlatform string     `gorm:"size:32;not null" json:"targetPlatform"`
	Status         string     `gorm:"size:16;not null;index" json:"status"`
	Mode           string     `gorm:"size:16;not null;default:simulated" json:"mode"`
	PriceMarkupPct float64    `gorm:"not null;default:0" json:"priceMarkupPct"`
	TotalCount     int        `gorm:"not null;default:0" json:"totalCount"`
	ReadyCount     int        `gorm:"not null;default:0" json:"readyCount"`
	BlockedCount   int        `gorm:"not null;default:0" json:"blockedCount"`
	SuccessCount   int        `gorm:"not null;default:0" json:"successCount"`
	FailedCount    int        `gorm:"not null;default:0" json:"failedCount"`
	ConvertedAt    *time.Time `json:"convertedAt,omitempty"`
	ValidatedAt    *time.Time `json:"validatedAt,omitempty"`
	PublishedAt    *time.Time `json:"publishedAt,omitempty"`
	CreatedBy      *uuid.UUID `gorm:"type:char(36)" json:"createdBy,omitempty"`
}

func (Task) TableName() string { return "product_migration_tasks" }

// Item is one standard product inside a task. Issues and Result carry codes and
// parameters only; the client renders localized text.
type Item struct {
	model.Base
	TenantID          int64          `gorm:"not null;index" json:"tenantId"`
	TaskID            uuid.UUID      `gorm:"type:char(36);not null;index" json:"taskId"`
	StandardProductID uuid.UUID      `gorm:"type:char(36);not null" json:"standardProductId"`
	SourceProductID   *uuid.UUID     `gorm:"type:char(36)" json:"sourceProductId,omitempty"`
	TargetProductID   *uuid.UUID     `gorm:"type:char(36)" json:"targetProductId,omitempty"`
	Status            string         `gorm:"size:16;not null;index" json:"status"`
	Converted         datatypes.JSON `gorm:"type:jsonb" json:"converted,omitempty"`
	Issues            datatypes.JSON `gorm:"type:jsonb" json:"issues,omitempty"`
	Result            datatypes.JSON `gorm:"type:jsonb" json:"result,omitempty"`
}

func (Item) TableName() string { return "product_migration_items" }

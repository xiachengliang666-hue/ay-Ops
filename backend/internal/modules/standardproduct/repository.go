package standardproduct

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/modules/product"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrNotFound is returned by repositories when a tenant-scoped row is absent.
var ErrNotFound = errors.New("standard product: not found")

// StandardQuery filters the standard product list.
type StandardQuery struct {
	Keyword  string
	Page     int
	PageSize int
}

// LinkQuery filters the link list.
type LinkQuery struct {
	Status            string
	StandardProductID *uuid.UUID
	Page              int
	PageSize          int
}

// Repository is the only place that touches the database for this module.
type Repository interface {
	ListStandardProducts(ctx context.Context, tenantID int64, q StandardQuery) ([]StandardProduct, int64, error)
	ListActiveStandardProducts(ctx context.Context, tenantID int64, limit int) ([]StandardProduct, error)
	GetStandardProduct(ctx context.Context, tenantID int64, id uuid.UUID) (*StandardProduct, error)
	ListStandardProductsByIDs(ctx context.Context, tenantID int64, ids []uuid.UUID) ([]StandardProduct, error)
	CountLinks(ctx context.Context, tenantID int64, standardIDs []uuid.UUID) (map[uuid.UUID]int, error)

	ListLinks(ctx context.Context, tenantID int64, q LinkQuery) ([]Link, int64, error)
	GetLink(ctx context.Context, tenantID int64, id uuid.UUID) (*Link, error)
	GetLinkByProduct(ctx context.Context, tenantID int64, productID uuid.UUID) (*Link, error)

	GetProduct(ctx context.Context, tenantID int64, id uuid.UUID) (*product.Product, error)
	ListProductsByIDs(ctx context.Context, tenantID int64, ids []uuid.UUID) ([]product.Product, error)
	ListUnlinkedProducts(ctx context.Context, tenantID int64, limit int, includeRejected bool) ([]product.Product, error)

	CreateStandardProduct(ctx context.Context, sp *StandardProduct, link *Link) error
	CreateLinks(ctx context.Context, links []Link) (int, error)
	SaveLink(ctx context.Context, link *Link) error
	TransitionLink(ctx context.Context, tenantID int64, id uuid.UUID, from []string, to string, reviewer *uuid.UUID, at time.Time) (bool, error)
}

// GormRepository implements Repository on GORM.
type GormRepository struct{ DB *gorm.DB }

func (r *GormRepository) db(ctx context.Context) (*gorm.DB, error) {
	if r == nil || r.DB == nil {
		return nil, fmt.Errorf("standard product: db unavailable")
	}
	return r.DB.WithContext(ctx), nil
}

func (r *GormRepository) ListStandardProducts(ctx context.Context, tenantID int64, q StandardQuery) ([]StandardProduct, int64, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, 0, err
	}
	tx := db.Model(&StandardProduct{}).Where("tenant_id = ?", tenantID)
	if q.Keyword != "" {
		// LOWER() on both sides: PostgreSQL LIKE is case-sensitive, SQLite is not.
		like := "%" + escapeLike(strings.ToLower(q.Keyword)) + "%"
		tx = tx.Where("(LOWER(name) LIKE ? ESCAPE '\\' OR LOWER(brand) LIKE ? ESCAPE '\\' OR LOWER(model_code) LIKE ? ESCAPE '\\' OR LOWER(code) LIKE ? ESCAPE '\\')", like, like, like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count standard products: %w", err)
	}
	var rows []StandardProduct
	if err := tx.Order("created_at DESC, id ASC").Limit(q.PageSize).Offset((q.Page - 1) * q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("list standard products: %w", err)
	}
	return rows, total, nil
}

func (r *GormRepository) ListActiveStandardProducts(ctx context.Context, tenantID int64, limit int) ([]StandardProduct, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []StandardProduct
	if err := db.Where("tenant_id = ? AND status = ?", tenantID, StatusActive).Order("created_at ASC, id ASC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list active standard products: %w", err)
	}
	return rows, nil
}

func (r *GormRepository) GetStandardProduct(ctx context.Context, tenantID int64, id uuid.UUID) (*StandardProduct, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var row StandardProduct
	if err := db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row).Error; err != nil {
		return nil, mapNotFound(err, "get standard product")
	}
	return &row, nil
}

func (r *GormRepository) ListStandardProductsByIDs(ctx context.Context, tenantID int64, ids []uuid.UUID) ([]StandardProduct, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []StandardProduct
	if err := db.Where("tenant_id = ? AND id IN ?", tenantID, ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list standard products by ids: %w", err)
	}
	return rows, nil
}

func (r *GormRepository) CountLinks(ctx context.Context, tenantID int64, standardIDs []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	if len(standardIDs) == 0 {
		return out, nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		StandardProductID uuid.UUID
		N                 int
	}
	if err := db.Model(&Link{}).
		Select("standard_product_id, COUNT(*) AS n").
		Where("tenant_id = ? AND standard_product_id IN ? AND status <> ?", tenantID, standardIDs, LinkRejected).
		Group("standard_product_id").Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("count standard product links: %w", err)
	}
	for _, row := range rows {
		out[row.StandardProductID] = row.N
	}
	return out, nil
}

func (r *GormRepository) ListLinks(ctx context.Context, tenantID int64, q LinkQuery) ([]Link, int64, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, 0, err
	}
	tx := db.Model(&Link{}).Where("tenant_id = ?", tenantID)
	if q.Status != "" {
		tx = tx.Where("status = ?", q.Status)
	}
	if q.StandardProductID != nil {
		tx = tx.Where("standard_product_id = ?", *q.StandardProductID)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count standard product links: %w", err)
	}
	var rows []Link
	if err := tx.Order("confidence DESC, created_at DESC, id ASC").Limit(q.PageSize).Offset((q.Page - 1) * q.PageSize).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("list standard product links: %w", err)
	}
	return rows, total, nil
}

func (r *GormRepository) GetLink(ctx context.Context, tenantID int64, id uuid.UUID) (*Link, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var row Link
	if err := db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row).Error; err != nil {
		return nil, mapNotFound(err, "get standard product link")
	}
	return &row, nil
}

func (r *GormRepository) GetLinkByProduct(ctx context.Context, tenantID int64, productID uuid.UUID) (*Link, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var row Link
	if err := db.Where("tenant_id = ? AND product_id = ?", tenantID, productID).First(&row).Error; err != nil {
		return nil, mapNotFound(err, "get standard product link by product")
	}
	return &row, nil
}

func (r *GormRepository) GetProduct(ctx context.Context, tenantID int64, id uuid.UUID) (*product.Product, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var row product.Product
	if err := withProductDetail(db).Where("products.tenant_id = ? AND products.id = ?", tenantID, id).First(&row).Error; err != nil {
		return nil, mapNotFound(err, "get product")
	}
	return &row, nil
}

func (r *GormRepository) ListProductsByIDs(ctx context.Context, tenantID int64, ids []uuid.UUID) ([]product.Product, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []product.Product
	if err := withProductDetail(db).Where("products.tenant_id = ? AND products.id IN ?", tenantID, ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list products by ids: %w", err)
	}
	return rows, nil
}

func (r *GormRepository) ListUnlinkedProducts(ctx context.Context, tenantID int64, limit int, includeRejected bool) ([]product.Product, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	// Soft-deleted links never exist in practice; a live link row (any state)
	// means the product is already handled unless rejected rows are requested.
	linked := "NOT EXISTS (SELECT 1 FROM standard_product_links l WHERE l.product_id = products.id AND l.tenant_id = products.tenant_id AND l.deleted_at IS NULL)"
	if includeRejected {
		linked = "NOT EXISTS (SELECT 1 FROM standard_product_links l WHERE l.product_id = products.id AND l.tenant_id = products.tenant_id AND l.deleted_at IS NULL AND l.status <> '" + LinkRejected + "')"
	}
	var rows []product.Product
	if err := withProductDetail(db).
		Where("products.tenant_id = ?", tenantID).
		Where(linked).
		Order("products.created_at ASC, products.id ASC").
		Limit(limit).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list unlinked products: %w", err)
	}
	return rows, nil
}

func (r *GormRepository) CreateStandardProduct(ctx context.Context, sp *StandardProduct, link *Link) error {
	db, err := r.db(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(sp).Error; err != nil {
			return fmt.Errorf("create standard product: %w", err)
		}
		if link == nil {
			return nil
		}
		link.StandardProductID = sp.ID
		if link.ID != uuid.Nil {
			if err := tx.Save(link).Error; err != nil {
				return fmt.Errorf("save standard product link: %w", err)
			}
			return nil
		}
		if err := tx.Create(link).Error; err != nil {
			return fmt.Errorf("create standard product link: %w", err)
		}
		return nil
	})
}

func (r *GormRepository) CreateLinks(ctx context.Context, links []Link) (int, error) {
	if len(links) == 0 {
		return 0, nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return 0, err
	}
	// A concurrent run may already have linked a product: skip instead of failing.
	res := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&links)
	if res.Error != nil {
		return 0, fmt.Errorf("create standard product links: %w", res.Error)
	}
	return int(res.RowsAffected), nil
}

func (r *GormRepository) SaveLink(ctx context.Context, link *Link) error {
	db, err := r.db(ctx)
	if err != nil {
		return err
	}
	if err := db.Save(link).Error; err != nil {
		return fmt.Errorf("save standard product link: %w", err)
	}
	return nil
}

func (r *GormRepository) TransitionLink(ctx context.Context, tenantID int64, id uuid.UUID, from []string, to string, reviewer *uuid.UUID, at time.Time) (bool, error) {
	db, err := r.db(ctx)
	if err != nil {
		return false, err
	}
	res := db.Model(&Link{}).
		Where("tenant_id = ? AND id = ? AND status IN ?", tenantID, id, from).
		Updates(map[string]any{"status": to, "reviewed_by": reviewer, "reviewed_at": at})
	if res.Error != nil {
		return false, fmt.Errorf("transition standard product link: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

func withProductDetail(db *gorm.DB) *gorm.DB {
	return db.
		Preload("SKUs").
		Preload("Images", func(tx *gorm.DB) *gorm.DB { return tx.Order("sort_order ASC") })
}

func mapNotFound(err error, op string) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return fmt.Errorf("%s: %w", op, err)
}

func escapeLike(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '\\' || r == '%' || r == '_' {
			out = append(out, '\\')
		}
		out = append(out, r)
	}
	return string(out)
}

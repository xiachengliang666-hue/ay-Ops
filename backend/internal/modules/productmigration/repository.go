package productmigration

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/modules/product"
	"gorm.io/gorm"
)

// ErrNotFound is returned when a tenant-scoped row is absent.
var ErrNotFound = errors.New("product migration: not found")

// StandardBrief is the slice of a standard product this module needs.
type StandardBrief struct {
	ID   uuid.UUID
	Code string
	Name string
}

// LinkedProduct is a platform product effectively linked to a standard product.
type LinkedProduct struct {
	StandardProductID uuid.UUID
	ProductID         uuid.UUID
	Source            string
}

// Repository isolates all data access. Every method is tenant-scoped.
type Repository interface {
	CreateTask(ctx context.Context, task *Task, items []Item) error
	GetTask(ctx context.Context, tenantID int64, id uuid.UUID) (*Task, error)
	ListTasks(ctx context.Context, tenantID int64, offset, limit int) ([]Task, int64, error)
	SaveTask(ctx context.Context, task *Task) error
	// ClaimTask moves a task between states atomically; false means another
	// request already changed it.
	ClaimTask(ctx context.Context, tenantID int64, id uuid.UUID, from []string, to string) (bool, error)
	ListItems(ctx context.Context, tenantID int64, taskID uuid.UUID) ([]Item, error)
	SaveItems(ctx context.Context, items []Item) error

	ProductsWithDetail(ctx context.Context, tenantID int64, ids []uuid.UUID) (map[uuid.UUID]product.Product, error)
	StandardsByIDs(ctx context.Context, tenantID int64, ids []uuid.UUID) (map[uuid.UUID]StandardBrief, error)
	LinkedProducts(ctx context.Context, tenantID int64, standardIDs []uuid.UUID) ([]LinkedProduct, error)
}

// GormRepository implements Repository on PostgreSQL / SQLite (tests).
type GormRepository struct{ DB *gorm.DB }

func (r *GormRepository) db(ctx context.Context) (*gorm.DB, error) {
	if r == nil || r.DB == nil {
		return nil, errors.New("product migration: database unavailable")
	}
	return r.DB.WithContext(ctx), nil
}

func mapNotFound(err error, op string) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return fmt.Errorf("product migration: %s: %w", op, err)
}

func (r *GormRepository) CreateTask(ctx context.Context, task *Task, items []Item) error {
	db, err := r.db(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(task).Error; err != nil {
			return err
		}
		for i := range items {
			items[i].TaskID = task.ID
		}
		if len(items) == 0 {
			return nil
		}
		return tx.CreateInBatches(&items, 100).Error
	})
}

func (r *GormRepository) GetTask(ctx context.Context, tenantID int64, id uuid.UUID) (*Task, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var row Task
	if err := db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row).Error; err != nil {
		return nil, mapNotFound(err, "get task")
	}
	return &row, nil
}

func (r *GormRepository) ListTasks(ctx context.Context, tenantID int64, offset, limit int) ([]Task, int64, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, 0, err
	}
	q := db.Model(&Task{}).Where("tenant_id = ?", tenantID)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("product migration: count tasks: %w", err)
	}
	var rows []Task
	if err := q.Order("created_at DESC, id DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("product migration: list tasks: %w", err)
	}
	return rows, total, nil
}

func (r *GormRepository) SaveTask(ctx context.Context, task *Task) error {
	db, err := r.db(ctx)
	if err != nil {
		return err
	}
	res := db.Model(&Task{}).Where("tenant_id = ? AND id = ?", task.TenantID, task.ID).
		Select("*").Omit("id", "created_at", "tenant_id", "created_by").Updates(task)
	if res.Error != nil {
		return fmt.Errorf("product migration: save task: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *GormRepository) ClaimTask(ctx context.Context, tenantID int64, id uuid.UUID, from []string, to string) (bool, error) {
	db, err := r.db(ctx)
	if err != nil {
		return false, err
	}
	res := db.Model(&Task{}).Where("tenant_id = ? AND id = ? AND status IN ?", tenantID, id, from).Update("status", to)
	if res.Error != nil {
		return false, fmt.Errorf("product migration: claim task: %w", res.Error)
	}
	return res.RowsAffected == 1, nil
}

func (r *GormRepository) ListItems(ctx context.Context, tenantID int64, taskID uuid.UUID) ([]Item, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Item
	if err := db.Where("tenant_id = ? AND task_id = ?", tenantID, taskID).Order("created_at ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("product migration: list items: %w", err)
	}
	return rows, nil
}

func (r *GormRepository) SaveItems(ctx context.Context, items []Item) error {
	if len(items) == 0 {
		return nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for i := range items {
			it := &items[i]
			res := tx.Model(&Item{}).Where("tenant_id = ? AND id = ?", it.TenantID, it.ID).
				Select("*").Omit("id", "created_at", "tenant_id", "task_id", "standard_product_id").Updates(it)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return ErrNotFound
			}
		}
		return nil
	})
}

func (r *GormRepository) ProductsWithDetail(ctx context.Context, tenantID int64, ids []uuid.UUID) (map[uuid.UUID]product.Product, error) {
	out := map[uuid.UUID]product.Product{}
	if len(ids) == 0 {
		return out, nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []product.Product
	if err := db.Preload("SKUs").Preload("Images", func(d *gorm.DB) *gorm.DB { return d.Order("sort_order ASC") }).
		Where("products.tenant_id = ? AND products.id IN ?", tenantID, ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("product migration: products: %w", err)
	}
	for _, row := range rows {
		out[row.ID] = row
	}
	return out, nil
}

func (r *GormRepository) StandardsByIDs(ctx context.Context, tenantID int64, ids []uuid.UUID) (map[uuid.UUID]StandardBrief, error) {
	out := map[uuid.UUID]StandardBrief{}
	if len(ids) == 0 {
		return out, nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID   uuid.UUID `gorm:"column:id"`
		Code string    `gorm:"column:code"`
		Name string    `gorm:"column:name"`
	}
	if err := db.Table("standard_products").Select("id, code, name").
		Where("tenant_id = ? AND id IN ? AND deleted_at IS NULL", tenantID, ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("product migration: standards: %w", err)
	}
	for _, row := range rows {
		out[row.ID] = StandardBrief{ID: row.ID, Code: row.Code, Name: row.Name}
	}
	return out, nil
}

func (r *GormRepository) LinkedProducts(ctx context.Context, tenantID int64, standardIDs []uuid.UUID) ([]LinkedProduct, error) {
	if len(standardIDs) == 0 {
		return nil, nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		StandardProductID uuid.UUID `gorm:"column:standard_product_id"`
		ProductID         uuid.UUID `gorm:"column:product_id"`
		Source            string    `gorm:"column:source"`
	}
	if err := db.Table("standard_product_links AS l").Select("l.standard_product_id, l.product_id, p.source").
		Joins("JOIN products p ON p.id = l.product_id AND p.tenant_id = l.tenant_id AND p.deleted_at IS NULL").
		Where("l.tenant_id = ? AND l.standard_product_id IN ? AND l.status IN ('auto_matched','confirmed') AND l.deleted_at IS NULL", tenantID, standardIDs).
		Order("p.created_at ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("product migration: linked products: %w", err)
	}
	out := make([]LinkedProduct, 0, len(rows))
	for _, row := range rows {
		out = append(out, LinkedProduct{StandardProductID: row.StandardProductID, ProductID: row.ProductID, Source: row.Source})
	}
	return out, nil
}

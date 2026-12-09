package pricemonitor

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrNotFound is returned when a tenant-scoped row is absent.
var ErrNotFound = errors.New("price monitor: not found")

// MonitorFilter narrows the monitor list.
type MonitorFilter struct {
	Keyword  string
	Status   string
	Platform string
}

// ProductBrief is the slice of a local product this module needs.
type ProductBrief struct {
	ID        uuid.UUID
	Title     string
	Source    string
	SourceURL string
	Currency  string
}

// StandardBrief is the slice of a standard product this module needs.
type StandardBrief struct {
	ID        uuid.UUID
	Code      string
	Name      string
	Brand     string
	ModelCode string
}

// LinkedProduct is a platform product effectively linked to a standard product.
type LinkedProduct struct {
	StandardProductID uuid.UUID
	ProductID         uuid.UUID
	Title             string
	Source            string
}

// Repository isolates all data access. Every method is tenant-scoped.
type Repository interface {
	CreateMonitor(ctx context.Context, m *Monitor) error
	GetMonitor(ctx context.Context, tenantID int64, id uuid.UUID) (*Monitor, error)
	ListMonitors(ctx context.Context, tenantID int64, f MonitorFilter, offset, limit int) ([]Monitor, int64, error)
	SaveMonitor(ctx context.Context, m *Monitor) error
	DeleteMonitor(ctx context.Context, tenantID int64, id uuid.UUID) error
	MonitorsByProducts(ctx context.Context, tenantID int64, productIDs []uuid.UUID) ([]Monitor, error)

	AddPoints(ctx context.Context, points []Point) error
	ListPoints(ctx context.Context, tenantID int64, monitorIDs []uuid.UUID, since time.Time, perMonitorLimit int) ([]Point, error)

	HasOpenAlert(ctx context.Context, tenantID int64, monitorID uuid.UUID, kind string) (bool, error)
	CreateAlert(ctx context.Context, a *Alert) error
	ListAlerts(ctx context.Context, tenantID int64, status string, offset, limit int) ([]Alert, int64, error)
	AcknowledgeAlert(ctx context.Context, tenantID int64, id, by uuid.UUID, at time.Time) (*Alert, error)
	CountOpenAlerts(ctx context.Context, tenantID int64) (int64, error)

	GetProduct(ctx context.Context, tenantID int64, id uuid.UUID) (*ProductBrief, error)
	ProductsByIDs(ctx context.Context, tenantID int64, ids []uuid.UUID) (map[uuid.UUID]ProductBrief, error)
	StandardForProducts(ctx context.Context, tenantID int64, productIDs []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
	GetStandard(ctx context.Context, tenantID int64, id uuid.UUID) (*StandardBrief, error)
	StandardsByIDs(ctx context.Context, tenantID int64, ids []uuid.UUID) (map[uuid.UUID]StandardBrief, error)
	StandardsWithLinks(ctx context.Context, tenantID int64, limit int) ([]StandardBrief, error)
	LinkedProducts(ctx context.Context, tenantID int64, standardIDs []uuid.UUID) ([]LinkedProduct, error)

	ListGuides(ctx context.Context, tenantID int64, standardIDs []uuid.UUID) ([]Guide, error)
	SaveGuide(ctx context.Context, g *Guide) error
}

// GormRepository implements Repository on PostgreSQL / SQLite (tests).
type GormRepository struct{ DB *gorm.DB }

func (r *GormRepository) db(ctx context.Context) (*gorm.DB, error) {
	if r == nil || r.DB == nil {
		return nil, errors.New("price monitor: database unavailable")
	}
	return r.DB.WithContext(ctx), nil
}

func mapNotFound(err error, op string) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return fmt.Errorf("price monitor: %s: %w", op, err)
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	return strings.ReplaceAll(s, `_`, `\_`)
}

// effectiveLink limits standard-product links to those that count as "same item".
const effectiveLink = "l.status IN ('auto_matched','confirmed')"

func (r *GormRepository) CreateMonitor(ctx context.Context, m *Monitor) error {
	db, err := r.db(ctx)
	if err != nil {
		return err
	}
	return db.Create(m).Error
}

func (r *GormRepository) GetMonitor(ctx context.Context, tenantID int64, id uuid.UUID) (*Monitor, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var row Monitor
	if err := db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row).Error; err != nil {
		return nil, mapNotFound(err, "get monitor")
	}
	return &row, nil
}

func (r *GormRepository) ListMonitors(ctx context.Context, tenantID int64, f MonitorFilter, offset, limit int) ([]Monitor, int64, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, 0, err
	}
	q := db.Model(&Monitor{}).Where("tenant_id = ?", tenantID)
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Platform != "" {
		q = q.Where("platform = ?", f.Platform)
	}
	if kw := strings.ToLower(strings.TrimSpace(f.Keyword)); kw != "" {
		q = q.Where(`LOWER(name) LIKE ? ESCAPE '\'`, "%"+escapeLike(kw)+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("price monitor: count monitors: %w", err)
	}
	var rows []Monitor
	if err := q.Order("created_at DESC, id DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("price monitor: list monitors: %w", err)
	}
	return rows, total, nil
}

func (r *GormRepository) SaveMonitor(ctx context.Context, m *Monitor) error {
	db, err := r.db(ctx)
	if err != nil {
		return err
	}
	res := db.Model(&Monitor{}).Where("tenant_id = ? AND id = ?", m.TenantID, m.ID).Select("*").Omit("id", "created_at", "tenant_id", "created_by").Updates(m)
	if res.Error != nil {
		return fmt.Errorf("price monitor: save monitor: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *GormRepository) DeleteMonitor(ctx context.Context, tenantID int64, id uuid.UUID) error {
	db, err := r.db(ctx)
	if err != nil {
		return err
	}
	// The monitor, its price points and its alerts go together so no orphan
	// alert can point at a deleted monitor.
	err = db.Transaction(func(tx *gorm.DB) error {
		res := tx.Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&Monitor{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		if err := tx.Where("tenant_id = ? AND monitor_id = ?", tenantID, id).Delete(&Point{}).Error; err != nil {
			return err
		}
		return tx.Where("tenant_id = ? AND monitor_id = ?", tenantID, id).Delete(&Alert{}).Error
	})
	if errors.Is(err, ErrNotFound) {
		return err
	}
	if err != nil {
		return fmt.Errorf("price monitor: delete monitor: %w", err)
	}
	return nil
}

func (r *GormRepository) MonitorsByProducts(ctx context.Context, tenantID int64, productIDs []uuid.UUID) ([]Monitor, error) {
	if len(productIDs) == 0 {
		return nil, nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Monitor
	if err := db.Where("tenant_id = ? AND product_id IN ?", tenantID, productIDs).Order("created_at ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("price monitor: monitors by products: %w", err)
	}
	return rows, nil
}

func (r *GormRepository) AddPoints(ctx context.Context, points []Point) error {
	if len(points) == 0 {
		return nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return err
	}
	return db.CreateInBatches(&points, 100).Error
}

func (r *GormRepository) ListPoints(ctx context.Context, tenantID int64, monitorIDs []uuid.UUID, since time.Time, perMonitorLimit int) ([]Point, error) {
	if len(monitorIDs) == 0 {
		return nil, nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Point
	if err := db.Where("tenant_id = ? AND monitor_id IN ? AND observed_at >= ?", tenantID, monitorIDs, since).
		Order("observed_at ASC, created_at ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("price monitor: list points: %w", err)
	}
	if perMonitorLimit <= 0 {
		return rows, nil
	}
	// Keep only the newest perMonitorLimit points per monitor, still ascending.
	counts := map[uuid.UUID]int{}
	for _, p := range rows {
		counts[p.MonitorID]++
	}
	seen := map[uuid.UUID]int{}
	out := make([]Point, 0, len(rows))
	for _, p := range rows {
		seen[p.MonitorID]++
		if counts[p.MonitorID]-seen[p.MonitorID] < perMonitorLimit {
			out = append(out, p)
		}
	}
	return out, nil
}

func (r *GormRepository) HasOpenAlert(ctx context.Context, tenantID int64, monitorID uuid.UUID, kind string) (bool, error) {
	db, err := r.db(ctx)
	if err != nil {
		return false, err
	}
	var n int64
	if err := db.Model(&Alert{}).Where("tenant_id = ? AND monitor_id = ? AND kind = ? AND status = ?", tenantID, monitorID, kind, AlertOpen).Count(&n).Error; err != nil {
		return false, fmt.Errorf("price monitor: open alert lookup: %w", err)
	}
	return n > 0, nil
}

func (r *GormRepository) CreateAlert(ctx context.Context, a *Alert) error {
	db, err := r.db(ctx)
	if err != nil {
		return err
	}
	return db.Create(a).Error
}

func (r *GormRepository) ListAlerts(ctx context.Context, tenantID int64, status string, offset, limit int) ([]Alert, int64, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, 0, err
	}
	q := db.Model(&Alert{}).Where("tenant_id = ?", tenantID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("price monitor: count alerts: %w", err)
	}
	var rows []Alert
	if err := q.Order("created_at DESC, id DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, fmt.Errorf("price monitor: list alerts: %w", err)
	}
	return rows, total, nil
}

func (r *GormRepository) AcknowledgeAlert(ctx context.Context, tenantID int64, id, by uuid.UUID, at time.Time) (*Alert, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var row Alert
	if err := db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&row).Error; err != nil {
		return nil, mapNotFound(err, "get alert")
	}
	if row.Status == AlertAcknowledged {
		return &row, nil
	}
	row.Status = AlertAcknowledged
	row.AcknowledgedBy = &by
	row.AcknowledgedAt = &at
	if err := db.Model(&Alert{}).Where("tenant_id = ? AND id = ?", tenantID, id).
		Updates(map[string]any{"status": AlertAcknowledged, "acknowledged_by": by, "acknowledged_at": at}).Error; err != nil {
		return nil, fmt.Errorf("price monitor: acknowledge alert: %w", err)
	}
	return &row, nil
}

func (r *GormRepository) CountOpenAlerts(ctx context.Context, tenantID int64) (int64, error) {
	db, err := r.db(ctx)
	if err != nil {
		return 0, err
	}
	var n int64
	if err := db.Model(&Alert{}).Where("tenant_id = ? AND status = ?", tenantID, AlertOpen).Count(&n).Error; err != nil {
		return 0, fmt.Errorf("price monitor: count open alerts: %w", err)
	}
	return n, nil
}

type productRow struct {
	ID        uuid.UUID `gorm:"column:id"`
	Title     string    `gorm:"column:title"`
	Source    string    `gorm:"column:source"`
	SourceURL string    `gorm:"column:source_url"`
	Currency  string    `gorm:"column:currency"`
}

func (p productRow) brief() ProductBrief {
	return ProductBrief{ID: p.ID, Title: p.Title, Source: p.Source, SourceURL: p.SourceURL, Currency: p.Currency}
}

func (r *GormRepository) GetProduct(ctx context.Context, tenantID int64, id uuid.UUID) (*ProductBrief, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var row productRow
	if err := db.Table("products").Select("id, title, source, source_url, currency").
		Where("tenant_id = ? AND id = ? AND deleted_at IS NULL", tenantID, id).Take(&row).Error; err != nil {
		return nil, mapNotFound(err, "get product")
	}
	b := row.brief()
	return &b, nil
}

func (r *GormRepository) ProductsByIDs(ctx context.Context, tenantID int64, ids []uuid.UUID) (map[uuid.UUID]ProductBrief, error) {
	out := map[uuid.UUID]ProductBrief{}
	if len(ids) == 0 {
		return out, nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []productRow
	if err := db.Table("products").Select("id, title, source, source_url, currency").
		Where("tenant_id = ? AND id IN ? AND deleted_at IS NULL", tenantID, ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("price monitor: products by ids: %w", err)
	}
	for _, row := range rows {
		out[row.ID] = row.brief()
	}
	return out, nil
}

func (r *GormRepository) StandardForProducts(ctx context.Context, tenantID int64, productIDs []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	out := map[uuid.UUID]uuid.UUID{}
	if len(productIDs) == 0 {
		return out, nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ProductID         uuid.UUID `gorm:"column:product_id"`
		StandardProductID uuid.UUID `gorm:"column:standard_product_id"`
	}
	if err := db.Table("standard_product_links AS l").Select("l.product_id, l.standard_product_id").
		Where("l.tenant_id = ? AND l.product_id IN ? AND "+effectiveLink+" AND l.deleted_at IS NULL", tenantID, productIDs).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("price monitor: standard for products: %w", err)
	}
	for _, row := range rows {
		out[row.ProductID] = row.StandardProductID
	}
	return out, nil
}

type standardRow struct {
	ID        uuid.UUID `gorm:"column:id"`
	Code      string    `gorm:"column:code"`
	Name      string    `gorm:"column:name"`
	Brand     string    `gorm:"column:brand"`
	ModelCode string    `gorm:"column:model_code"`
}

func (s standardRow) brief() StandardBrief {
	return StandardBrief{ID: s.ID, Code: s.Code, Name: s.Name, Brand: s.Brand, ModelCode: s.ModelCode}
}

func (r *GormRepository) GetStandard(ctx context.Context, tenantID int64, id uuid.UUID) (*StandardBrief, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var row standardRow
	if err := db.Table("standard_products").Select("id, code, name, brand, model_code").
		Where("tenant_id = ? AND id = ? AND deleted_at IS NULL", tenantID, id).Take(&row).Error; err != nil {
		return nil, mapNotFound(err, "get standard product")
	}
	b := row.brief()
	return &b, nil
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
	var rows []standardRow
	if err := db.Table("standard_products").Select("id, code, name, brand, model_code").
		Where("tenant_id = ? AND id IN ? AND deleted_at IS NULL", tenantID, ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("price monitor: standards by ids: %w", err)
	}
	for _, row := range rows {
		out[row.ID] = row.brief()
	}
	return out, nil
}

func (r *GormRepository) StandardsWithLinks(ctx context.Context, tenantID int64, limit int) ([]StandardBrief, error) {
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []standardRow
	if err := db.Table("standard_products AS s").Select("s.id, s.code, s.name, s.brand, s.model_code").
		Where("s.tenant_id = ? AND s.deleted_at IS NULL AND s.status = 'active' AND EXISTS ("+
			"SELECT 1 FROM standard_product_links l WHERE l.standard_product_id = s.id AND l.tenant_id = s.tenant_id AND "+effectiveLink+" AND l.deleted_at IS NULL)", tenantID).
		Order("s.created_at ASC, s.id ASC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("price monitor: standards with links: %w", err)
	}
	out := make([]StandardBrief, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.brief())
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
		Title             string    `gorm:"column:title"`
		Source            string    `gorm:"column:source"`
	}
	if err := db.Table("standard_product_links AS l").
		Select("l.standard_product_id, l.product_id, p.title, p.source").
		Joins("JOIN products p ON p.id = l.product_id AND p.tenant_id = l.tenant_id AND p.deleted_at IS NULL").
		Where("l.tenant_id = ? AND l.standard_product_id IN ? AND "+effectiveLink+" AND l.deleted_at IS NULL", tenantID, standardIDs).
		Order("p.source ASC, p.created_at ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("price monitor: linked products: %w", err)
	}
	out := make([]LinkedProduct, 0, len(rows))
	for _, row := range rows {
		out = append(out, LinkedProduct{StandardProductID: row.StandardProductID, ProductID: row.ProductID, Title: row.Title, Source: row.Source})
	}
	return out, nil
}

func (r *GormRepository) ListGuides(ctx context.Context, tenantID int64, standardIDs []uuid.UUID) ([]Guide, error) {
	if len(standardIDs) == 0 {
		return nil, nil
	}
	db, err := r.db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Guide
	if err := db.Where("tenant_id = ? AND standard_product_id IN ?", tenantID, standardIDs).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("price monitor: list guides: %w", err)
	}
	return rows, nil
}

func (r *GormRepository) SaveGuide(ctx context.Context, g *Guide) error {
	db, err := r.db(ctx)
	if err != nil {
		return err
	}
	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "tenant_id"}, {Name: "standard_product_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"guide_price", "gap_pct", "currency", "updated_at"}),
	}).Create(g).Error
}

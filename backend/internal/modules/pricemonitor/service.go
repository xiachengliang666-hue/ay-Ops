package pricemonitor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// Domain errors. Handlers map them to HTTP status codes.
var (
	ErrInvalid        = errors.New("invalid price monitor request")
	ErrMonitorAbsent  = errors.New("price monitor not found")
	ErrProductAbsent  = errors.New("product not found")
	ErrStandardAbsent = errors.New("standard product not found")
	ErrAlertAbsent    = errors.New("price alert not found")
)

const (
	maxPrice          = 1e9
	maxBatchPoints    = 100
	maxBackfillDays   = 400
	futureSkew        = 5 * time.Minute
	defaultGapPct     = 10.0
	maxPercent        = 90.0
	defaultWindowDays = 14
	maxWindowDays     = 90
	maxSeriesPoints   = 200
	maxComparisons    = 50
	defaultPageSize   = 20
	maxPageSize       = 100
)

var platformPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// Service orchestrates price observation, alerting and comparison.
type Service struct {
	Repo Repository
	Now  func() time.Time
}

func (s *Service) now() time.Time {
	if s != nil && s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Page is a 1-based page request.
type Page struct{ Page, PageSize int }

func (p Page) normalize() Page {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize < 1 {
		p.PageSize = defaultPageSize
	}
	if p.PageSize > maxPageSize {
		p.PageSize = maxPageSize
	}
	return p
}

func (p Page) offset() int { return (p.Page - 1) * p.PageSize }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func validPrice(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0 && v <= maxPrice
}

func validPercent(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v <= maxPercent
}

// ---- inputs and views ------------------------------------------------------

// CreateInput creates a monitor. ProductID is optional; when set the monitor
// joins cross-platform comparison through the product's standard-product link.
type CreateInput struct {
	Name             string     `json:"name"`
	Platform         string     `json:"platform"`
	SourceURL        string     `json:"sourceUrl"`
	ProductID        *uuid.UUID `json:"productId"`
	TargetPrice      *float64   `json:"targetPrice"`
	DropThresholdPct float64    `json:"dropThresholdPct"`
	InitialPrice     *float64   `json:"initialPrice"`
}

// UpdateInput replaces the editable monitor fields.
type UpdateInput struct {
	Name             string   `json:"name"`
	SourceURL        string   `json:"sourceUrl"`
	TargetPrice      *float64 `json:"targetPrice"`
	DropThresholdPct float64  `json:"dropThresholdPct"`
	Status           string   `json:"status"`
}

// PointInput is one price observation. A zero ObservedAt means "now".
type PointInput struct {
	Price      float64   `json:"price"`
	ObservedAt time.Time `json:"observedAt"`
	Source     string    `json:"source"`
}

// RecordInput carries a batch of observations for one monitor.
type RecordInput struct {
	Points []PointInput `json:"points"`
}

// GuideInput sets the reference price for a standard product.
type GuideInput struct {
	GuidePrice float64  `json:"guidePrice"`
	GapPct     *float64 `json:"gapPct"`
}

// MonitorView is the list representation of a monitor.
type MonitorView struct {
	Monitor
	ProductTitle      string     `json:"productTitle,omitempty"`
	StandardProductID *uuid.UUID `json:"standardProductId,omitempty"`
	StandardName      string     `json:"standardName,omitempty"`
	BelowTarget       bool       `json:"belowTarget"`
}

// PointView is a point in a series.
type PointView struct {
	Price      float64   `json:"price"`
	ObservedAt time.Time `json:"observedAt"`
	Source     string    `json:"source"`
}

// Stats summarises a series.
type Stats struct {
	Count     int     `json:"count"`
	Min       float64 `json:"min"`
	Max       float64 `json:"max"`
	First     float64 `json:"first"`
	Latest    float64 `json:"latest"`
	ChangePct float64 `json:"changePct"`
}

// MonitorDetail adds the series to a monitor.
type MonitorDetail struct {
	MonitorView
	Points []PointView `json:"points"`
	Stats  *Stats      `json:"stats,omitempty"`
}

// RecordResult reports what a batch changed.
type RecordResult struct {
	Added         int          `json:"added"`
	AlertsCreated int          `json:"alertsCreated"`
	Monitor       *MonitorView `json:"monitor"`
}

// GuideView is a standard product reference price.
type GuideView struct {
	GuidePrice float64 `json:"guidePrice"`
	GapPct     float64 `json:"gapPct"`
	Currency   string  `json:"currency"`
	FloorPrice float64 `json:"floorPrice"`
}

// ComparisonRow is one platform listing of a standard product.
type ComparisonRow struct {
	ProductID     uuid.UUID  `json:"productId"`
	ProductTitle  string     `json:"productTitle"`
	Platform      string     `json:"platform"`
	MonitorID     *uuid.UUID `json:"monitorId,omitempty"`
	LatestPrice   *float64   `json:"latestPrice,omitempty"`
	ObservedAt    *time.Time `json:"observedAt,omitempty"`
	GapPct        *float64   `json:"gapPct,omitempty"`
	Status        string     `json:"status"`
	MonitorStatus string     `json:"monitorStatus,omitempty"`
}

// Row states in a comparison.
const (
	RowOK         = "ok"
	RowBelowGuide = "below_guide"
	RowNoData     = "no_data"
	RowNoMonitor  = "no_monitor"
)

// ComparisonSeries is the price history of one monitor in a comparison.
type ComparisonSeries struct {
	MonitorID uuid.UUID   `json:"monitorId"`
	Platform  string      `json:"platform"`
	Points    []PointView `json:"points"`
}

// StandardRef identifies a standard product in views.
type StandardRef struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Brand     string    `json:"brand,omitempty"`
	ModelCode string    `json:"modelCode,omitempty"`
}

// Comparison compares the platform prices of one standard product.
type Comparison struct {
	StandardProduct StandardRef        `json:"standardProduct"`
	Guide           *GuideView         `json:"guide,omitempty"`
	Rows            []ComparisonRow    `json:"rows"`
	Series          []ComparisonSeries `json:"series"`
	LowestPrice     *float64           `json:"lowestPrice,omitempty"`
	HighestPrice    *float64           `json:"highestPrice,omitempty"`
	SpreadPct       *float64           `json:"spreadPct,omitempty"`
	BelowGuideCount int                `json:"belowGuideCount"`
}

// AlertView decorates an alert with the names the UI shows.
type AlertView struct {
	Alert
	MonitorName  string `json:"monitorName,omitempty"`
	Platform     string `json:"platform,omitempty"`
	StandardName string `json:"standardName,omitempty"`
}

// Summary feeds the page badge.
type Summary struct {
	OpenAlerts int64 `json:"openAlerts"`
}

// ---- monitors --------------------------------------------------------------

func validateURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	if len(raw) > 2048 {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}
	return raw, true
}

func validName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 255 {
		return "", false
	}
	return name, true
}

func validOptionalPrice(v *float64) (*float64, bool) {
	if v == nil {
		return nil, true
	}
	if !validPrice(*v) {
		return nil, false
	}
	r := round2(*v)
	return &r, true
}

// CreateMonitor registers a monitor and records an optional first price.
func (s *Service) CreateMonitor(ctx context.Context, tenantID int64, actor *uuid.UUID, in CreateInput) (*MonitorView, int, error) {
	name, ok := validName(in.Name)
	if !ok || !validPercent(in.DropThresholdPct) {
		return nil, 0, ErrInvalid
	}
	target, ok := validOptionalPrice(in.TargetPrice)
	if !ok {
		return nil, 0, ErrInvalid
	}
	initial, ok := validOptionalPrice(in.InitialPrice)
	if !ok {
		return nil, 0, ErrInvalid
	}
	sourceURL, ok := validateURL(in.SourceURL)
	if !ok {
		return nil, 0, ErrInvalid
	}
	platform := strings.ToLower(strings.TrimSpace(in.Platform))
	currency := "CNY"
	var productID *uuid.UUID
	if in.ProductID != nil && *in.ProductID != uuid.Nil {
		prod, err := s.Repo.GetProduct(ctx, tenantID, *in.ProductID)
		if err != nil {
			return nil, 0, mapRepoErr(err, ErrProductAbsent)
		}
		id := prod.ID
		productID = &id
		if platform == "" {
			platform = strings.ToLower(prod.Source)
		}
		if sourceURL == "" {
			sourceURL, _ = validateURL(prod.SourceURL)
		}
		if strings.TrimSpace(prod.Currency) != "" {
			currency = strings.TrimSpace(prod.Currency)
		}
	}
	if !platformPattern.MatchString(platform) {
		return nil, 0, ErrInvalid
	}
	m := &Monitor{
		TenantID: tenantID, Name: name, Platform: platform, SourceURL: sourceURL, ProductID: productID,
		Currency: currency, TargetPrice: target, DropThresholdPct: round2(in.DropThresholdPct),
		Status: StatusActive, CreatedBy: actor,
	}
	if err := s.Repo.CreateMonitor(ctx, m); err != nil {
		return nil, 0, err
	}
	alerts := 0
	if initial != nil {
		res, err := s.record(ctx, tenantID, m, []PointInput{{Price: *initial, Source: SourceManual}})
		if err != nil {
			return nil, 0, err
		}
		alerts = res.AlertsCreated
	}
	view, err := s.viewOne(ctx, tenantID, m)
	return view, alerts, err
}

// UpdateMonitor edits a monitor's name, URL, thresholds and status.
func (s *Service) UpdateMonitor(ctx context.Context, tenantID int64, id uuid.UUID, in UpdateInput) (*MonitorView, error) {
	name, ok := validName(in.Name)
	if !ok || !validPercent(in.DropThresholdPct) || (in.Status != StatusActive && in.Status != StatusPaused) {
		return nil, ErrInvalid
	}
	target, ok := validOptionalPrice(in.TargetPrice)
	if !ok {
		return nil, ErrInvalid
	}
	sourceURL, ok := validateURL(in.SourceURL)
	if !ok {
		return nil, ErrInvalid
	}
	m, err := s.Repo.GetMonitor(ctx, tenantID, id)
	if err != nil {
		return nil, mapRepoErr(err, ErrMonitorAbsent)
	}
	m.Name, m.SourceURL, m.TargetPrice = name, sourceURL, target
	m.DropThresholdPct, m.Status = round2(in.DropThresholdPct), in.Status
	if err := s.Repo.SaveMonitor(ctx, m); err != nil {
		return nil, mapRepoErr(err, ErrMonitorAbsent)
	}
	return s.viewOne(ctx, tenantID, m)
}

// DeleteMonitor soft-deletes a monitor; its history stays for audit.
func (s *Service) DeleteMonitor(ctx context.Context, tenantID int64, id uuid.UUID) error {
	return mapRepoErr(s.Repo.DeleteMonitor(ctx, tenantID, id), ErrMonitorAbsent)
}

// ListMonitors returns a page of monitors.
func (s *Service) ListMonitors(ctx context.Context, tenantID int64, f MonitorFilter, page Page) ([]MonitorView, int64, Page, error) {
	page = page.normalize()
	f.Keyword = truncateRunes(strings.TrimSpace(f.Keyword), 100)
	f.Platform = strings.ToLower(strings.TrimSpace(f.Platform))
	if f.Status != "" && f.Status != StatusActive && f.Status != StatusPaused {
		return nil, 0, page, ErrInvalid
	}
	rows, total, err := s.Repo.ListMonitors(ctx, tenantID, f, page.offset(), page.PageSize)
	if err != nil {
		return nil, 0, page, err
	}
	views, err := s.views(ctx, tenantID, rows)
	return views, total, page, err
}

// GetMonitor returns a monitor with its recent history.
func (s *Service) GetMonitor(ctx context.Context, tenantID int64, id uuid.UUID, days int) (*MonitorDetail, error) {
	m, err := s.Repo.GetMonitor(ctx, tenantID, id)
	if err != nil {
		return nil, mapRepoErr(err, ErrMonitorAbsent)
	}
	view, err := s.viewOne(ctx, tenantID, m)
	if err != nil {
		return nil, err
	}
	points, err := s.Repo.ListPoints(ctx, tenantID, []uuid.UUID{m.ID}, s.now().AddDate(0, 0, -clampDays(days)), maxSeriesPoints)
	if err != nil {
		return nil, err
	}
	detail := &MonitorDetail{MonitorView: *view, Points: pointViews(points)}
	detail.Stats = statsOf(points)
	return detail, nil
}

// RecordPoints stores observations and raises alerts for the newest one.
func (s *Service) RecordPoints(ctx context.Context, tenantID int64, id uuid.UUID, in RecordInput) (*RecordResult, error) {
	if len(in.Points) == 0 || len(in.Points) > maxBatchPoints {
		return nil, ErrInvalid
	}
	m, err := s.Repo.GetMonitor(ctx, tenantID, id)
	if err != nil {
		return nil, mapRepoErr(err, ErrMonitorAbsent)
	}
	return s.record(ctx, tenantID, m, in.Points)
}

func (s *Service) record(ctx context.Context, tenantID int64, m *Monitor, in []PointInput) (*RecordResult, error) {
	now := s.now()
	points := make([]Point, 0, len(in))
	for _, p := range in {
		if !validPrice(p.Price) {
			return nil, ErrInvalid
		}
		at := p.ObservedAt.UTC()
		if p.ObservedAt.IsZero() {
			at = now
		}
		if at.After(now.Add(futureSkew)) || at.Before(now.AddDate(0, 0, -maxBackfillDays)) {
			return nil, ErrInvalid
		}
		source := p.Source
		if source == "" {
			source = SourceManual
		}
		if source != SourceManual && source != SourceImport {
			return nil, ErrInvalid
		}
		points = append(points, Point{TenantID: tenantID, MonitorID: m.ID, Price: round2(p.Price), ObservedAt: at, Source: source})
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].ObservedAt.Before(points[j].ObservedAt) })
	if err := s.Repo.AddPoints(ctx, points); err != nil {
		return nil, err
	}
	newest := points[len(points)-1]
	created := 0
	// Only a point at least as new as the current latest moves the monitor and
	// can alert; backfilled history never raises alerts.
	if m.LastObservedAt == nil || !newest.ObservedAt.Before(*m.LastObservedAt) {
		prev := m.LastPrice
		if len(points) > 1 {
			p := points[len(points)-2].Price
			prev = &p
		}
		price, at := newest.Price, newest.ObservedAt
		m.LastPrice, m.LastObservedAt = &price, &at
		if err := s.Repo.SaveMonitor(ctx, m); err != nil {
			return nil, mapRepoErr(err, ErrMonitorAbsent)
		}
		if m.Status == StatusActive {
			n, err := s.evaluate(ctx, tenantID, m, prev, price)
			if err != nil {
				return nil, err
			}
			created = n
		}
	}
	view, err := s.viewOne(ctx, tenantID, m)
	if err != nil {
		return nil, err
	}
	return &RecordResult{Added: len(points), AlertsCreated: created, Monitor: view}, nil
}

// ---- alert detection -------------------------------------------------------

type breach struct {
	Kind     string
	Severity string
	Detail   map[string]any
}

func floorOf(g *Guide) float64 { return round2(g.GuidePrice * (1 - g.GapPct/100)) }

// detectBreaches is pure so every rule is unit-testable.
func detectBreaches(m *Monitor, prev *float64, price float64, guide *Guide) []breach {
	var out []breach
	if m.TargetPrice != nil && price <= *m.TargetPrice {
		out = append(out, breach{AlertBelowTarget, SeverityWarning, map[string]any{"price": price, "targetPrice": *m.TargetPrice}})
	}
	if m.DropThresholdPct > 0 && prev != nil && *prev > 0 && price < *prev {
		drop := round2((*prev - price) / *prev * 100)
		if drop >= m.DropThresholdPct {
			out = append(out, breach{AlertPriceDrop, SeverityWarning, map[string]any{
				"price": price, "previousPrice": *prev, "dropPct": drop, "thresholdPct": m.DropThresholdPct,
			}})
		}
	}
	if b := guideBreach(price, guide); b != nil {
		out = append(out, *b)
	}
	return out
}

func guideBreach(price float64, guide *Guide) *breach {
	if guide == nil || guide.GuidePrice <= 0 {
		return nil
	}
	floor := floorOf(guide)
	if price >= floor {
		return nil
	}
	return &breach{AlertBelowGuide, SeverityCritical, map[string]any{
		"price": price, "guidePrice": guide.GuidePrice, "gapPct": guide.GapPct, "floorPrice": floor,
		"belowGuidePct": round2((guide.GuidePrice - price) / guide.GuidePrice * 100),
	}}
}

func (s *Service) evaluate(ctx context.Context, tenantID int64, m *Monitor, prev *float64, price float64) (int, error) {
	var standardID *uuid.UUID
	var guide *Guide
	if m.ProductID != nil {
		links, err := s.Repo.StandardForProducts(ctx, tenantID, []uuid.UUID{*m.ProductID})
		if err != nil {
			return 0, err
		}
		if sid, ok := links[*m.ProductID]; ok {
			standardID = &sid
			guides, err := s.Repo.ListGuides(ctx, tenantID, []uuid.UUID{sid})
			if err != nil {
				return 0, err
			}
			if len(guides) > 0 {
				guide = &guides[0]
			}
		}
	}
	return s.raise(ctx, tenantID, m, standardID, detectBreaches(m, prev, price, guide))
}

func (s *Service) raise(ctx context.Context, tenantID int64, m *Monitor, standardID *uuid.UUID, breaches []breach) (int, error) {
	created := 0
	for _, b := range breaches {
		// Level-triggered kinds raise one open alert at a time; a drop is an event.
		if b.Kind != AlertPriceDrop {
			open, err := s.Repo.HasOpenAlert(ctx, tenantID, m.ID, b.Kind)
			if err != nil {
				return created, err
			}
			if open {
				continue
			}
		}
		raw, err := json.Marshal(b.Detail)
		if err != nil {
			return created, fmt.Errorf("price monitor: encode alert detail: %w", err)
		}
		alert := &Alert{
			TenantID: tenantID, MonitorID: m.ID, StandardProductID: standardID, Kind: b.Kind,
			Severity: b.Severity, Detail: datatypes.JSON(raw), Status: AlertOpen,
		}
		if err := s.Repo.CreateAlert(ctx, alert); err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}

// ---- comparison ------------------------------------------------------------

// Comparisons lists standard products with their per-platform prices. When
// standardID is set only that standard product is returned.
func (s *Service) Comparisons(ctx context.Context, tenantID int64, standardID *uuid.UUID, days int) ([]Comparison, error) {
	var standards []StandardBrief
	if standardID != nil {
		one, err := s.Repo.GetStandard(ctx, tenantID, *standardID)
		if err != nil {
			return nil, mapRepoErr(err, ErrStandardAbsent)
		}
		standards = []StandardBrief{*one}
	} else {
		list, err := s.Repo.StandardsWithLinks(ctx, tenantID, maxComparisons)
		if err != nil {
			return nil, err
		}
		standards = list
	}
	if len(standards) == 0 {
		return []Comparison{}, nil
	}
	ids := make([]uuid.UUID, 0, len(standards))
	for _, st := range standards {
		ids = append(ids, st.ID)
	}
	linked, err := s.Repo.LinkedProducts(ctx, tenantID, ids)
	if err != nil {
		return nil, err
	}
	productIDs := make([]uuid.UUID, 0, len(linked))
	for _, l := range linked {
		productIDs = append(productIDs, l.ProductID)
	}
	monitors, err := s.Repo.MonitorsByProducts(ctx, tenantID, productIDs)
	if err != nil {
		return nil, err
	}
	monitorIDs := make([]uuid.UUID, 0, len(monitors))
	byProduct := map[uuid.UUID]Monitor{}
	for _, m := range monitors {
		monitorIDs = append(monitorIDs, m.ID)
		if m.ProductID == nil {
			continue
		}
		if cur, ok := byProduct[*m.ProductID]; !ok || (cur.Status != StatusActive && m.Status == StatusActive) {
			byProduct[*m.ProductID] = m
		}
	}
	points, err := s.Repo.ListPoints(ctx, tenantID, monitorIDs, s.now().AddDate(0, 0, -clampDays(days)), maxSeriesPoints)
	if err != nil {
		return nil, err
	}
	pointsByMonitor := map[uuid.UUID][]Point{}
	for _, p := range points {
		pointsByMonitor[p.MonitorID] = append(pointsByMonitor[p.MonitorID], p)
	}
	guides, err := s.Repo.ListGuides(ctx, tenantID, ids)
	if err != nil {
		return nil, err
	}
	guideByStandard := map[uuid.UUID]Guide{}
	for _, g := range guides {
		guideByStandard[g.StandardProductID] = g
	}
	linkedByStandard := map[uuid.UUID][]LinkedProduct{}
	for _, l := range linked {
		linkedByStandard[l.StandardProductID] = append(linkedByStandard[l.StandardProductID], l)
	}

	out := make([]Comparison, 0, len(standards))
	for _, st := range standards {
		cmp := Comparison{
			StandardProduct: StandardRef{ID: st.ID, Code: st.Code, Name: st.Name, Brand: st.Brand, ModelCode: st.ModelCode},
			Rows:            []ComparisonRow{},
			Series:          []ComparisonSeries{},
		}
		var guide *Guide
		if g, ok := guideByStandard[st.ID]; ok {
			gc := g
			guide = &gc
			cmp.Guide = &GuideView{GuidePrice: g.GuidePrice, GapPct: g.GapPct, Currency: g.Currency, FloorPrice: floorOf(&gc)}
		}
		var lowest, highest *float64
		for _, l := range linkedByStandard[st.ID] {
			row := ComparisonRow{ProductID: l.ProductID, ProductTitle: l.Title, Platform: l.Source, Status: RowNoMonitor}
			if m, ok := byProduct[l.ProductID]; ok {
				mid := m.ID
				row.MonitorID, row.MonitorStatus, row.Status = &mid, m.Status, RowNoData
				if m.LastPrice != nil {
					price := *m.LastPrice
					row.LatestPrice, row.ObservedAt, row.Status = &price, m.LastObservedAt, RowOK
					if guide != nil {
						gap := round2((price - guide.GuidePrice) / guide.GuidePrice * 100)
						row.GapPct = &gap
						if guideBreach(price, guide) != nil {
							row.Status = RowBelowGuide
							cmp.BelowGuideCount++
						}
					}
					if lowest == nil || price < *lowest {
						v := price
						lowest = &v
					}
					if highest == nil || price > *highest {
						v := price
						highest = &v
					}
				}
				cmp.Series = append(cmp.Series, ComparisonSeries{MonitorID: m.ID, Platform: l.Source, Points: pointViews(pointsByMonitor[m.ID])})
			}
			cmp.Rows = append(cmp.Rows, row)
		}
		cmp.LowestPrice, cmp.HighestPrice = lowest, highest
		if lowest != nil && highest != nil && *highest > 0 {
			spread := round2((*highest - *lowest) / *highest * 100)
			cmp.SpreadPct = &spread
		}
		out = append(out, cmp)
	}
	return out, nil
}

// SaveGuide sets the reference price and raises breach alerts for the
// platform listings that are already below the new floor.
func (s *Service) SaveGuide(ctx context.Context, tenantID int64, standardID uuid.UUID, in GuideInput) (*Comparison, int, error) {
	gap := defaultGapPct
	if in.GapPct != nil {
		gap = *in.GapPct
	}
	if !validPrice(in.GuidePrice) || !validPercent(gap) {
		return nil, 0, ErrInvalid
	}
	if _, err := s.Repo.GetStandard(ctx, tenantID, standardID); err != nil {
		return nil, 0, mapRepoErr(err, ErrStandardAbsent)
	}
	guide := &Guide{TenantID: tenantID, StandardProductID: standardID, GuidePrice: round2(in.GuidePrice), GapPct: round2(gap), Currency: "CNY"}
	if err := s.Repo.SaveGuide(ctx, guide); err != nil {
		return nil, 0, err
	}
	linked, err := s.Repo.LinkedProducts(ctx, tenantID, []uuid.UUID{standardID})
	if err != nil {
		return nil, 0, err
	}
	productIDs := make([]uuid.UUID, 0, len(linked))
	for _, l := range linked {
		productIDs = append(productIDs, l.ProductID)
	}
	monitors, err := s.Repo.MonitorsByProducts(ctx, tenantID, productIDs)
	if err != nil {
		return nil, 0, err
	}
	created := 0
	sid := standardID
	for i := range monitors {
		m := monitors[i]
		if m.Status != StatusActive || m.LastPrice == nil {
			continue
		}
		if b := guideBreach(*m.LastPrice, guide); b != nil {
			n, err := s.raise(ctx, tenantID, &m, &sid, []breach{*b})
			if err != nil {
				return nil, 0, err
			}
			created += n
		}
	}
	cmps, err := s.Comparisons(ctx, tenantID, &standardID, defaultWindowDays)
	if err != nil || len(cmps) == 0 {
		return nil, created, err
	}
	return &cmps[0], created, nil
}

// ---- alerts ----------------------------------------------------------------

// ListAlerts returns a page of alerts with monitor and standard-product names.
func (s *Service) ListAlerts(ctx context.Context, tenantID int64, status string, page Page) ([]AlertView, int64, Page, error) {
	page = page.normalize()
	if status != "" && status != AlertOpen && status != AlertAcknowledged {
		return nil, 0, page, ErrInvalid
	}
	rows, total, err := s.Repo.ListAlerts(ctx, tenantID, status, page.offset(), page.PageSize)
	if err != nil {
		return nil, 0, page, err
	}
	monitorIDs := make([]uuid.UUID, 0, len(rows))
	standardIDs := make([]uuid.UUID, 0, len(rows))
	for _, a := range rows {
		monitorIDs = append(monitorIDs, a.MonitorID)
		if a.StandardProductID != nil {
			standardIDs = append(standardIDs, *a.StandardProductID)
		}
	}
	monitors, err := s.monitorsByID(ctx, tenantID, monitorIDs)
	if err != nil {
		return nil, 0, page, err
	}
	standards, err := s.Repo.StandardsByIDs(ctx, tenantID, standardIDs)
	if err != nil {
		return nil, 0, page, err
	}
	views := make([]AlertView, 0, len(rows))
	for _, a := range rows {
		v := AlertView{Alert: a}
		if m, ok := monitors[a.MonitorID]; ok {
			v.MonitorName, v.Platform = m.Name, m.Platform
		}
		if a.StandardProductID != nil {
			v.StandardName = standards[*a.StandardProductID].Name
		}
		views = append(views, v)
	}
	return views, total, page, nil
}

// AcknowledgeAlert marks an alert as handled.
func (s *Service) AcknowledgeAlert(ctx context.Context, tenantID int64, actor *uuid.UUID, id uuid.UUID) (*Alert, error) {
	by := uuid.Nil
	if actor != nil {
		by = *actor
	}
	a, err := s.Repo.AcknowledgeAlert(ctx, tenantID, id, by, s.now())
	return a, mapRepoErr(err, ErrAlertAbsent)
}

// Summary returns the open-alert count.
func (s *Service) Summary(ctx context.Context, tenantID int64) (*Summary, error) {
	n, err := s.Repo.CountOpenAlerts(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	return &Summary{OpenAlerts: n}, nil
}

// ---- helpers ---------------------------------------------------------------

func mapRepoErr(err, absent error) error {
	if errors.Is(err, ErrNotFound) {
		return absent
	}
	return err
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func clampDays(days int) int {
	if days <= 0 {
		return defaultWindowDays
	}
	if days > maxWindowDays {
		return maxWindowDays
	}
	return days
}

func pointViews(points []Point) []PointView {
	out := make([]PointView, 0, len(points))
	for _, p := range points {
		out = append(out, PointView{Price: p.Price, ObservedAt: p.ObservedAt, Source: p.Source})
	}
	return out
}

func statsOf(points []Point) *Stats {
	if len(points) == 0 {
		return nil
	}
	st := &Stats{Count: len(points), Min: points[0].Price, Max: points[0].Price, First: points[0].Price, Latest: points[len(points)-1].Price}
	for _, p := range points {
		st.Min = math.Min(st.Min, p.Price)
		st.Max = math.Max(st.Max, p.Price)
	}
	if st.First > 0 {
		st.ChangePct = round2((st.Latest - st.First) / st.First * 100)
	}
	return st
}

func (s *Service) monitorsByID(ctx context.Context, tenantID int64, ids []uuid.UUID) (map[uuid.UUID]Monitor, error) {
	out := map[uuid.UUID]Monitor{}
	seen := map[uuid.UUID]struct{}{}
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		m, err := s.Repo.GetMonitor(ctx, tenantID, id)
		if errors.Is(err, ErrNotFound) {
			continue // deleted monitors keep their alerts but lose the label
		}
		if err != nil {
			return nil, err
		}
		out[id] = *m
	}
	return out, nil
}

func (s *Service) viewOne(ctx context.Context, tenantID int64, m *Monitor) (*MonitorView, error) {
	views, err := s.views(ctx, tenantID, []Monitor{*m})
	if err != nil || len(views) == 0 {
		return nil, err
	}
	return &views[0], nil
}

func (s *Service) views(ctx context.Context, tenantID int64, rows []Monitor) ([]MonitorView, error) {
	productIDs := make([]uuid.UUID, 0, len(rows))
	for _, m := range rows {
		if m.ProductID != nil {
			productIDs = append(productIDs, *m.ProductID)
		}
	}
	products, err := s.Repo.ProductsByIDs(ctx, tenantID, productIDs)
	if err != nil {
		return nil, err
	}
	links, err := s.Repo.StandardForProducts(ctx, tenantID, productIDs)
	if err != nil {
		return nil, err
	}
	standardIDs := make([]uuid.UUID, 0, len(links))
	for _, sid := range links {
		standardIDs = append(standardIDs, sid)
	}
	standards, err := s.Repo.StandardsByIDs(ctx, tenantID, standardIDs)
	if err != nil {
		return nil, err
	}
	out := make([]MonitorView, 0, len(rows))
	for _, m := range rows {
		v := MonitorView{Monitor: m}
		v.BelowTarget = m.TargetPrice != nil && m.LastPrice != nil && *m.LastPrice <= *m.TargetPrice
		if m.ProductID != nil {
			v.ProductTitle = products[*m.ProductID].Title
			if sid, ok := links[*m.ProductID]; ok {
				id := sid
				v.StandardProductID = &id
				v.StandardName = standards[sid].Name
			}
		}
		out = append(out, v)
	}
	return out, nil
}

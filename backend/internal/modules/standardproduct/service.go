package standardproduct

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/modules/product"
	"gorm.io/datatypes"
)

const (
	defaultRunLimit    = 100
	maxRunLimit        = 200
	maxCandidatePool   = 2000
	maxUnlinkedListing = 100
	maxNameRunes       = 512
	maxBrandRunes      = 128
	maxModelRunes      = 128
	maxCategoryRunes   = 255
	maxKeywordRunes    = 100
	defaultPageSize    = 20
	maxPageSize        = 100
)

var (
	ErrInvalid         = errors.New("invalid standard product request")
	ErrConflict        = errors.New("standard product conflict")
	ErrProductAbsent   = errors.New("product not found")
	ErrStandardAbsent  = errors.New("standard product not found")
	ErrLinkAbsent      = errors.New("standard product link not found")
	ErrLinkStateLocked = errors.New("standard product link state does not allow this action")
)

// CreateInput creates a standard product, optionally seeded from a platform product.
type CreateInput struct {
	Name          string     `json:"name"`
	Brand         string     `json:"brand"`
	ModelCode     string     `json:"modelCode"`
	Category      string     `json:"category"`
	FromProductID *uuid.UUID `json:"fromProductId"`
}

// RunInput bounds one automatic matching run.
type RunInput struct {
	Limit int `json:"limit"`
}

// RunResult summarises an automatic matching run.
type RunResult struct {
	Scanned       int `json:"scanned"`
	AutoMatched   int `json:"autoMatched"`
	PendingReview int `json:"pendingReview"`
	Unmatched     int `json:"unmatched"`
}

// Page carries pagination input; zero values fall back to defaults.
type Page struct {
	Page     int
	PageSize int
}

func (p Page) normalized() Page {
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

// ProductBrief is the platform product summary shown beside links.
type ProductBrief struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Source    string    `json:"source"`
	SourceURL string    `json:"sourceUrl,omitempty"`
	Currency  string    `json:"currency,omitempty"`
	ImageURL  string    `json:"imageUrl,omitempty"`
	Brand     string    `json:"brand,omitempty"`
	ModelCode string    `json:"modelCode,omitempty"`
	MinPrice  *float64  `json:"minPrice,omitempty"`
}

// StandardBrief is the standard product summary shown beside links.
type StandardBrief struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Brand     string    `json:"brand,omitempty"`
	ModelCode string    `json:"modelCode,omitempty"`
}

// LinkView is a link with both sides resolved for display.
type LinkView struct {
	Link
	Product         *ProductBrief  `json:"product,omitempty"`
	StandardProduct *StandardBrief `json:"standardProduct,omitempty"`
}

// StandardView is a standard product with its live link count.
type StandardView struct {
	StandardProduct
	LinkCount int `json:"linkCount"`
}

// StandardDetail is a standard product with its linked platform products.
type StandardDetail struct {
	StandardView
	Links []LinkView `json:"links"`
}

// Service orchestrates standardisation, matching and review.
type Service struct {
	Repo Repository
	Now  func() time.Time
}

func (s *Service) now() time.Time {
	if s != nil && s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

func (s *Service) ready() error {
	if s == nil || s.Repo == nil {
		return fmt.Errorf("standard product: repository unavailable")
	}
	return nil
}

// RunMatching scores unlinked platform products against active standard
// products. High scores link automatically, mid scores wait for review and the
// rest stay unmatched. It only writes link rows; no platform call is made.
func (s *Service) RunMatching(ctx context.Context, tenantID int64, in RunInput) (*RunResult, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if tenantID < 0 || in.Limit < 0 {
		return nil, ErrInvalid
	}
	limit := in.Limit
	if limit == 0 {
		limit = defaultRunLimit
	}
	if limit > maxRunLimit {
		limit = maxRunLimit
	}
	products, err := s.Repo.ListUnlinkedProducts(ctx, tenantID, limit, false)
	if err != nil {
		return nil, err
	}
	result := &RunResult{Scanned: len(products)}
	if len(products) == 0 {
		return result, nil
	}
	standards, err := s.Repo.ListActiveStandardProducts(ctx, tenantID, maxCandidatePool)
	if err != nil {
		return nil, err
	}
	normalizedStandards := make([]Normalized, len(standards))
	for i := range standards {
		normalizedStandards[i] = standardizeStandard(standards[i])
	}
	links := make([]Link, 0, len(products))
	for _, p := range products {
		np := Standardize(p)
		bestIdx, bestScore, bestSig := -1, 0, Signals{}
		for i, ns := range normalizedStandards {
			score, sig := Score(np, ns)
			if score > bestScore {
				bestIdx, bestScore, bestSig = i, score, sig
			}
		}
		status, ok := Decide(bestScore)
		if bestIdx < 0 || !ok {
			result.Unmatched++
			continue
		}
		signals, err := json.Marshal(bestSig)
		if err != nil {
			return nil, fmt.Errorf("encode match signals: %w", err)
		}
		links = append(links, Link{
			TenantID: tenantID, ProductID: p.ID, StandardProductID: standards[bestIdx].ID,
			Confidence: bestScore, Status: status, MatchedBy: MatchedByRule, Signals: datatypes.JSON(signals),
		})
		if status == LinkAutoMatched {
			result.AutoMatched++
		} else {
			result.PendingReview++
		}
	}
	if _, err := s.Repo.CreateLinks(ctx, links); err != nil {
		return nil, err
	}
	return result, nil
}

// CreateStandardProduct creates a standard product by hand or from a platform
// product; the seeding product is linked as confirmed.
func (s *Service) CreateStandardProduct(ctx context.Context, tenantID int64, actor *uuid.UUID, in CreateInput) (*StandardView, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if tenantID < 0 {
		return nil, ErrInvalid
	}
	sp := &StandardProduct{
		TenantID: tenantID, Status: StatusActive, CreatedBy: actor,
		Name: strings.TrimSpace(in.Name), Brand: strings.TrimSpace(in.Brand),
		ModelCode: strings.TrimSpace(in.ModelCode), Category: strings.TrimSpace(in.Category),
	}
	var link *Link
	if in.FromProductID != nil && *in.FromProductID != uuid.Nil {
		p, err := s.Repo.GetProduct(ctx, tenantID, *in.FromProductID)
		if err != nil {
			return nil, mapProductErr(err)
		}
		existing, err := s.Repo.GetLinkByProduct(ctx, tenantID, p.ID)
		switch {
		case err == nil && existing.Status != LinkRejected:
			return nil, ErrConflict
		case err == nil:
			link = existing
		case !errors.Is(err, ErrNotFound):
			return nil, err
		}
		np := Standardize(*p)
		if sp.Name == "" {
			sp.Name = np.Title
		}
		if sp.Brand == "" {
			sp.Brand = np.Brand
		}
		if sp.ModelCode == "" {
			sp.ModelCode = np.ModelCode
		}
		sp.MainImageURL = np.ImageURL
		if len(np.Attrs) > 0 {
			attrs, err := json.Marshal(np.Attrs)
			if err != nil {
				return nil, fmt.Errorf("encode standard attrs: %w", err)
			}
			sp.Attrs = datatypes.JSON(attrs)
		}
		if link == nil {
			link = &Link{TenantID: tenantID, ProductID: p.ID}
		}
		applyReview(link, LinkConfirmed, MatchedByManual, 100, actor, s.now())
	}
	if err := validateStandard(sp); err != nil {
		return nil, err
	}
	sp.ID = uuid.New()
	sp.Code = "SPU-" + strings.ToUpper(sp.ID.String()[:8])
	if err := s.Repo.CreateStandardProduct(ctx, sp, link); err != nil {
		return nil, err
	}
	count := 0
	if link != nil {
		count = 1
	}
	return &StandardView{StandardProduct: *sp, LinkCount: count}, nil
}

// AttachProduct links a platform product to an existing standard product as confirmed.
func (s *Service) AttachProduct(ctx context.Context, tenantID int64, actor *uuid.UUID, standardID, productID uuid.UUID) (*LinkView, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if tenantID < 0 || standardID == uuid.Nil || productID == uuid.Nil {
		return nil, ErrInvalid
	}
	sp, err := s.Repo.GetStandardProduct(ctx, tenantID, standardID)
	if err != nil {
		return nil, mapStandardErr(err)
	}
	if sp.Status != StatusActive {
		return nil, ErrInvalid
	}
	if _, err := s.Repo.GetProduct(ctx, tenantID, productID); err != nil {
		return nil, mapProductErr(err)
	}
	link, err := s.Repo.GetLinkByProduct(ctx, tenantID, productID)
	switch {
	case err == nil && link.Status != LinkRejected:
		return nil, ErrConflict
	case err == nil:
		link.StandardProductID = sp.ID
	case errors.Is(err, ErrNotFound):
		link = &Link{TenantID: tenantID, ProductID: productID, StandardProductID: sp.ID}
	default:
		return nil, err
	}
	applyReview(link, LinkConfirmed, MatchedByManual, 100, actor, s.now())
	if err := s.Repo.SaveLink(ctx, link); err != nil {
		return nil, err
	}
	return s.viewLink(ctx, tenantID, link)
}

// ConfirmLink accepts an automatic or proposed link.
func (s *Service) ConfirmLink(ctx context.Context, tenantID int64, actor *uuid.UUID, id uuid.UUID) (*LinkView, error) {
	return s.reviewLink(ctx, tenantID, actor, id, []string{LinkAutoMatched, LinkPendingReview}, LinkConfirmed)
}

// RejectLink declines a link; the product is not re-proposed automatically.
func (s *Service) RejectLink(ctx context.Context, tenantID int64, actor *uuid.UUID, id uuid.UUID) (*LinkView, error) {
	return s.reviewLink(ctx, tenantID, actor, id, []string{LinkAutoMatched, LinkPendingReview}, LinkRejected)
}

func (s *Service) reviewLink(ctx context.Context, tenantID int64, actor *uuid.UUID, id uuid.UUID, from []string, to string) (*LinkView, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if tenantID < 0 || id == uuid.Nil {
		return nil, ErrInvalid
	}
	if _, err := s.Repo.GetLink(ctx, tenantID, id); err != nil {
		return nil, mapLinkErr(err)
	}
	moved, err := s.Repo.TransitionLink(ctx, tenantID, id, from, to, actor, s.now())
	if err != nil {
		return nil, err
	}
	if !moved {
		return nil, ErrLinkStateLocked
	}
	link, err := s.Repo.GetLink(ctx, tenantID, id)
	if err != nil {
		return nil, mapLinkErr(err)
	}
	return s.viewLink(ctx, tenantID, link)
}

// ListStandardProducts returns one page of standard products with link counts.
func (s *Service) ListStandardProducts(ctx context.Context, tenantID int64, keyword string, page Page) ([]StandardView, int64, Page, error) {
	if err := s.ready(); err != nil {
		return nil, 0, Page{}, err
	}
	keyword = strings.TrimSpace(keyword)
	if tenantID < 0 || len([]rune(keyword)) > maxKeywordRunes {
		return nil, 0, Page{}, ErrInvalid
	}
	page = page.normalized()
	rows, total, err := s.Repo.ListStandardProducts(ctx, tenantID, StandardQuery{Keyword: keyword, Page: page.Page, PageSize: page.PageSize})
	if err != nil {
		return nil, 0, Page{}, err
	}
	ids := make([]uuid.UUID, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	counts, err := s.Repo.CountLinks(ctx, tenantID, ids)
	if err != nil {
		return nil, 0, Page{}, err
	}
	out := make([]StandardView, len(rows))
	for i := range rows {
		out[i] = StandardView{StandardProduct: rows[i], LinkCount: counts[rows[i].ID]}
	}
	return out, total, page, nil
}

// GetStandardProduct returns one standard product with its linked platform products.
func (s *Service) GetStandardProduct(ctx context.Context, tenantID int64, id uuid.UUID) (*StandardDetail, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if tenantID < 0 || id == uuid.Nil {
		return nil, ErrInvalid
	}
	sp, err := s.Repo.GetStandardProduct(ctx, tenantID, id)
	if err != nil {
		return nil, mapStandardErr(err)
	}
	links, _, err := s.Repo.ListLinks(ctx, tenantID, LinkQuery{StandardProductID: &id, Page: 1, PageSize: maxPageSize})
	if err != nil {
		return nil, err
	}
	views, err := s.viewLinks(ctx, tenantID, links)
	if err != nil {
		return nil, err
	}
	live := 0
	for _, l := range links {
		if l.Status != LinkRejected {
			live++
		}
	}
	return &StandardDetail{StandardView: StandardView{StandardProduct: *sp, LinkCount: live}, Links: views}, nil
}

// ListLinks returns one page of links (for review queues) with both sides resolved.
func (s *Service) ListLinks(ctx context.Context, tenantID int64, status string, page Page) ([]LinkView, int64, Page, error) {
	if err := s.ready(); err != nil {
		return nil, 0, Page{}, err
	}
	status = strings.TrimSpace(status)
	if tenantID < 0 || (status != "" && !validLinkStatus(status)) {
		return nil, 0, Page{}, ErrInvalid
	}
	page = page.normalized()
	rows, total, err := s.Repo.ListLinks(ctx, tenantID, LinkQuery{Status: status, Page: page.Page, PageSize: page.PageSize})
	if err != nil {
		return nil, 0, Page{}, err
	}
	views, err := s.viewLinks(ctx, tenantID, rows)
	if err != nil {
		return nil, 0, Page{}, err
	}
	return views, total, page, nil
}

// ListUnlinkedProducts lists platform products awaiting a standard product
// (never linked, or rejected) so operators can create or attach manually.
func (s *Service) ListUnlinkedProducts(ctx context.Context, tenantID int64, limit int) ([]ProductBrief, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if tenantID < 0 || limit < 0 {
		return nil, ErrInvalid
	}
	if limit == 0 || limit > maxUnlinkedListing {
		limit = maxUnlinkedListing
	}
	rows, err := s.Repo.ListUnlinkedProducts(ctx, tenantID, limit, true)
	if err != nil {
		return nil, err
	}
	out := make([]ProductBrief, len(rows))
	for i := range rows {
		out[i] = briefProduct(rows[i])
	}
	return out, nil
}

func (s *Service) viewLink(ctx context.Context, tenantID int64, link *Link) (*LinkView, error) {
	views, err := s.viewLinks(ctx, tenantID, []Link{*link})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

func (s *Service) viewLinks(ctx context.Context, tenantID int64, links []Link) ([]LinkView, error) {
	productIDs := make([]uuid.UUID, 0, len(links))
	standardIDs := make([]uuid.UUID, 0, len(links))
	for _, l := range links {
		productIDs = append(productIDs, l.ProductID)
		standardIDs = append(standardIDs, l.StandardProductID)
	}
	products, err := s.Repo.ListProductsByIDs(ctx, tenantID, productIDs)
	if err != nil {
		return nil, err
	}
	standards, err := s.Repo.ListStandardProductsByIDs(ctx, tenantID, standardIDs)
	if err != nil {
		return nil, err
	}
	productByID := make(map[uuid.UUID]ProductBrief, len(products))
	for _, p := range products {
		productByID[p.ID] = briefProduct(p)
	}
	standardByID := make(map[uuid.UUID]StandardBrief, len(standards))
	for _, sp := range standards {
		standardByID[sp.ID] = StandardBrief{ID: sp.ID, Code: sp.Code, Name: sp.Name, Brand: sp.Brand, ModelCode: sp.ModelCode}
	}
	out := make([]LinkView, len(links))
	for i, l := range links {
		view := LinkView{Link: l}
		if b, ok := productByID[l.ProductID]; ok {
			view.Product = &b
		}
		if b, ok := standardByID[l.StandardProductID]; ok {
			view.StandardProduct = &b
		}
		out[i] = view
	}
	return out, nil
}

func briefProduct(p product.Product) ProductBrief {
	n := Standardize(p)
	return ProductBrief{
		ID: p.ID, Title: n.Title, Source: p.Source, SourceURL: p.SourceURL, Currency: p.Currency,
		ImageURL: n.ImageURL, Brand: n.Brand, ModelCode: n.ModelCode, MinPrice: n.MinPrice,
	}
}

func applyReview(link *Link, status, matchedBy string, confidence int, actor *uuid.UUID, at time.Time) {
	link.Status = status
	link.MatchedBy = matchedBy
	link.Confidence = confidence
	link.Signals = nil
	link.ReviewedBy = actor
	link.ReviewedAt = &at
}

func validateStandard(sp *StandardProduct) error {
	if sp.Name == "" || len([]rune(sp.Name)) > maxNameRunes ||
		len([]rune(sp.Brand)) > maxBrandRunes || len([]rune(sp.ModelCode)) > maxModelRunes ||
		len([]rune(sp.Category)) > maxCategoryRunes {
		return ErrInvalid
	}
	return nil
}

func validLinkStatus(status string) bool {
	switch status {
	case LinkAutoMatched, LinkPendingReview, LinkConfirmed, LinkRejected:
		return true
	}
	return false
}

func mapProductErr(err error) error {
	if errors.Is(err, ErrNotFound) {
		return ErrProductAbsent
	}
	return err
}

func mapStandardErr(err error) error {
	if errors.Is(err, ErrNotFound) {
		return ErrStandardAbsent
	}
	return err
}

func mapLinkErr(err error) error {
	if errors.Is(err, ErrNotFound) {
		return ErrLinkAbsent
	}
	return err
}

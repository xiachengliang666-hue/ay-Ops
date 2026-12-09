package standardproduct

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/modules/product"
)

// memRepo is an in-memory Repository so service rules run without a database.
type memRepo struct {
	products  map[uuid.UUID]product.Product
	standards map[uuid.UUID]StandardProduct
	links     map[uuid.UUID]Link
}

func newMemRepo(products ...product.Product) *memRepo {
	r := &memRepo{products: map[uuid.UUID]product.Product{}, standards: map[uuid.UUID]StandardProduct{}, links: map[uuid.UUID]Link{}}
	for _, p := range products {
		r.products[p.ID] = p
	}
	return r
}

func (r *memRepo) ListStandardProducts(_ context.Context, tenantID int64, q StandardQuery) ([]StandardProduct, int64, error) {
	var out []StandardProduct
	for _, sp := range r.standards {
		if sp.TenantID == tenantID {
			out = append(out, sp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, int64(len(out)), nil
}

func (r *memRepo) ListActiveStandardProducts(_ context.Context, tenantID int64, _ int) ([]StandardProduct, error) {
	var out []StandardProduct
	for _, sp := range r.standards {
		if sp.TenantID == tenantID && sp.Status == StatusActive {
			out = append(out, sp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out, nil
}

func (r *memRepo) GetStandardProduct(_ context.Context, tenantID int64, id uuid.UUID) (*StandardProduct, error) {
	sp, ok := r.standards[id]
	if !ok || sp.TenantID != tenantID {
		return nil, ErrNotFound
	}
	return &sp, nil
}

func (r *memRepo) ListStandardProductsByIDs(_ context.Context, tenantID int64, ids []uuid.UUID) ([]StandardProduct, error) {
	var out []StandardProduct
	for _, id := range ids {
		if sp, ok := r.standards[id]; ok && sp.TenantID == tenantID {
			out = append(out, sp)
		}
	}
	return out, nil
}

func (r *memRepo) CountLinks(_ context.Context, tenantID int64, ids []uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	for _, l := range r.links {
		if l.TenantID == tenantID && l.Status != LinkRejected {
			out[l.StandardProductID]++
		}
	}
	return out, nil
}

func (r *memRepo) ListLinks(_ context.Context, tenantID int64, q LinkQuery) ([]Link, int64, error) {
	var out []Link
	for _, l := range r.links {
		if l.TenantID != tenantID || (q.Status != "" && l.Status != q.Status) {
			continue
		}
		if q.StandardProductID != nil && l.StandardProductID != *q.StandardProductID {
			continue
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID.String() < out[j].ID.String() })
	return out, int64(len(out)), nil
}

func (r *memRepo) GetLink(_ context.Context, tenantID int64, id uuid.UUID) (*Link, error) {
	l, ok := r.links[id]
	if !ok || l.TenantID != tenantID {
		return nil, ErrNotFound
	}
	return &l, nil
}

func (r *memRepo) GetLinkByProduct(_ context.Context, tenantID int64, productID uuid.UUID) (*Link, error) {
	for _, l := range r.links {
		if l.TenantID == tenantID && l.ProductID == productID {
			c := l
			return &c, nil
		}
	}
	return nil, ErrNotFound
}

func (r *memRepo) GetProduct(_ context.Context, tenantID int64, id uuid.UUID) (*product.Product, error) {
	p, ok := r.products[id]
	if !ok || p.TenantID != tenantID {
		return nil, ErrNotFound
	}
	return &p, nil
}

func (r *memRepo) ListProductsByIDs(_ context.Context, tenantID int64, ids []uuid.UUID) ([]product.Product, error) {
	var out []product.Product
	for _, id := range ids {
		if p, ok := r.products[id]; ok && p.TenantID == tenantID {
			out = append(out, p)
		}
	}
	return out, nil
}

func (r *memRepo) ListUnlinkedProducts(_ context.Context, tenantID int64, limit int, includeRejected bool) ([]product.Product, error) {
	var out []product.Product
	for _, p := range r.products {
		if p.TenantID != tenantID {
			continue
		}
		link, err := r.GetLinkByProduct(context.Background(), tenantID, p.ID)
		if err == nil && !(includeRejected && link.Status == LinkRejected) {
			continue
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID.String() < out[j].ID.String() })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *memRepo) CreateStandardProduct(_ context.Context, sp *StandardProduct, link *Link) error {
	r.standards[sp.ID] = *sp
	if link != nil {
		link.StandardProductID = sp.ID
		if link.ID == uuid.Nil {
			link.ID = uuid.New()
		}
		r.links[link.ID] = *link
	}
	return nil
}

func (r *memRepo) CreateLinks(_ context.Context, links []Link) (int, error) {
	n := 0
	for _, l := range links {
		if _, err := r.GetLinkByProduct(context.Background(), l.TenantID, l.ProductID); err == nil {
			continue
		}
		l.ID = uuid.New()
		r.links[l.ID] = l
		n++
	}
	return n, nil
}

func (r *memRepo) SaveLink(_ context.Context, link *Link) error {
	if link.ID == uuid.Nil {
		link.ID = uuid.New()
	}
	r.links[link.ID] = *link
	return nil
}

func (r *memRepo) TransitionLink(_ context.Context, tenantID int64, id uuid.UUID, from []string, to string, reviewer *uuid.UUID, at time.Time) (bool, error) {
	l, ok := r.links[id]
	if !ok || l.TenantID != tenantID {
		return false, nil
	}
	for _, s := range from {
		if l.Status == s {
			l.Status, l.ReviewedBy, l.ReviewedAt = to, reviewer, &at
			r.links[id] = l
			return true, nil
		}
	}
	return false, nil
}

func newService(r *memRepo) *Service {
	return &Service{Repo: r, Now: func() time.Time { return time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC) }}
}

const zippoRaw = `{"attributes":[{"name":"品牌","value":"Zippo"},{"name":"型号","value":"Z-150"},{"name":"材质","value":"黄铜"}]}`

func TestRunMatchingFlowAcrossThreePlatforms(t *testing.T) {
	ctx := context.Background()
	taobao := zippoProduct("Zippo之宝 黑冰 经典煤油打火机 Z-150", "taobao", zippoRaw)
	pdd := zippoProduct("zippo 黑冰 打火机 正品 现货", "pinduoduo", zippoRaw)
	douyin := zippoProduct("不锈钢保温杯 500ml", "douyin", `{"attributes":[{"name":"品牌","value":"Acme"}]}`)
	repo := newMemRepo(taobao, pdd, douyin)
	svc := newService(repo)

	// First pass: nothing to match against, so every product is unmatched.
	first, err := svc.RunMatching(ctx, 1, RunInput{})
	if err != nil {
		t.Fatal(err)
	}
	if first.Scanned != 3 || first.Unmatched != 3 {
		t.Fatalf("first run = %#v", first)
	}

	// Operator creates the standard product from the Taobao listing.
	created, err := svc.CreateStandardProduct(ctx, 1, nil, CreateInput{FromProductID: &taobao.ID})
	if err != nil {
		t.Fatal(err)
	}
	if created.Brand != "Zippo" || created.ModelCode != "Z-150" || created.LinkCount != 1 || created.Code == "" {
		t.Fatalf("created = %#v", created)
	}

	// Second pass: the Pinduoduo listing matches; the unrelated cup does not.
	second, err := svc.RunMatching(ctx, 1, RunInput{})
	if err != nil {
		t.Fatal(err)
	}
	if second.Scanned != 2 || second.AutoMatched != 1 || second.Unmatched != 1 {
		t.Fatalf("second run = %#v", second)
	}
	link, err := repo.GetLinkByProduct(ctx, 1, pdd.ID)
	if err != nil || link.Status != LinkAutoMatched || link.MatchedBy != MatchedByRule || link.Confidence < AutoThreshold {
		t.Fatalf("pdd link = %#v err=%v", link, err)
	}

	// Re-running is idempotent for already linked products.
	third, err := svc.RunMatching(ctx, 1, RunInput{})
	if err != nil {
		t.Fatal(err)
	}
	if third.Scanned != 1 || third.AutoMatched != 0 {
		t.Fatalf("third run = %#v", third)
	}
}

func TestRunMatchingIsTenantScoped(t *testing.T) {
	other := zippoProduct("Zippo 黑冰", "taobao", zippoRaw)
	other.TenantID = 2
	repo := newMemRepo(other)
	res, err := newService(repo).RunMatching(context.Background(), 1, RunInput{})
	if err != nil || res.Scanned != 0 {
		t.Fatalf("res=%#v err=%v", res, err)
	}
}

func TestRunMatchingRejectsNegativeLimit(t *testing.T) {
	if _, err := newService(newMemRepo()).RunMatching(context.Background(), 1, RunInput{Limit: -1}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
}

func TestReviewConfirmRejectAndLockedState(t *testing.T) {
	ctx := context.Background()
	taobao := zippoProduct("Zippo 黑冰 打火机", "taobao", zippoRaw)
	pdd := zippoProduct("Zippo 黑冰 打火机", "pinduoduo", `{"brand":"Zippo"}`)
	repo := newMemRepo(taobao, pdd)
	svc := newService(repo)
	if _, err := svc.CreateStandardProduct(ctx, 1, nil, CreateInput{FromProductID: &taobao.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunMatching(ctx, 1, RunInput{}); err != nil {
		t.Fatal(err)
	}
	link, _ := repo.GetLinkByProduct(ctx, 1, pdd.ID)
	if link == nil || link.Status != LinkPendingReview {
		t.Fatalf("expected pending review link, got %#v", link)
	}
	reviewer := uuid.New()
	view, err := svc.ConfirmLink(ctx, 1, &reviewer, link.ID)
	if err != nil || view.Status != LinkConfirmed || view.ReviewedBy == nil || *view.ReviewedBy != reviewer {
		t.Fatalf("confirm view=%#v err=%v", view, err)
	}
	if view.Product == nil || view.StandardProduct == nil {
		t.Fatalf("view should resolve both sides: %#v", view)
	}
	if _, err := svc.RejectLink(ctx, 1, &reviewer, link.ID); !errors.Is(err, ErrLinkStateLocked) {
		t.Fatalf("rejecting a confirmed link err = %v", err)
	}
	if _, err := svc.ConfirmLink(ctx, 2, &reviewer, link.ID); !errors.Is(err, ErrLinkAbsent) {
		t.Fatalf("cross-tenant confirm err = %v", err)
	}
}

func TestRejectedProductIsNotReproposedButCanBeManuallyAttached(t *testing.T) {
	ctx := context.Background()
	taobao := zippoProduct("Zippo 黑冰 打火机", "taobao", zippoRaw)
	pdd := zippoProduct("Zippo 黑冰 打火机", "pinduoduo", `{"brand":"Zippo"}`)
	repo := newMemRepo(taobao, pdd)
	svc := newService(repo)
	spu, err := svc.CreateStandardProduct(ctx, 1, nil, CreateInput{FromProductID: &taobao.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunMatching(ctx, 1, RunInput{}); err != nil {
		t.Fatal(err)
	}
	link, _ := repo.GetLinkByProduct(ctx, 1, pdd.ID)
	if _, err := svc.RejectLink(ctx, 1, nil, link.ID); err != nil {
		t.Fatal(err)
	}

	rerun, err := svc.RunMatching(ctx, 1, RunInput{})
	if err != nil || rerun.Scanned != 0 {
		t.Fatalf("rejected product must be skipped, rerun=%#v err=%v", rerun, err)
	}
	listed, err := svc.ListUnlinkedProducts(ctx, 1, 0)
	if err != nil || len(listed) != 1 || listed[0].ID != pdd.ID {
		t.Fatalf("rejected product should be listed for manual handling: %#v err=%v", listed, err)
	}

	view, err := svc.AttachProduct(ctx, 1, nil, spu.ID, pdd.ID)
	if err != nil || view.Status != LinkConfirmed || view.MatchedBy != MatchedByManual || view.StandardProductID != spu.ID {
		t.Fatalf("attach view=%#v err=%v", view, err)
	}
	if _, err := svc.AttachProduct(ctx, 1, nil, spu.ID, pdd.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("second attach err = %v", err)
	}
}

func TestCreateStandardProductValidation(t *testing.T) {
	ctx := context.Background()
	svc := newService(newMemRepo())
	if _, err := svc.CreateStandardProduct(ctx, 1, nil, CreateInput{Name: "  "}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("blank name err = %v", err)
	}
	missing := uuid.New()
	if _, err := svc.CreateStandardProduct(ctx, 1, nil, CreateInput{FromProductID: &missing}); !errors.Is(err, ErrProductAbsent) {
		t.Fatalf("missing product err = %v", err)
	}
	manual, err := svc.CreateStandardProduct(ctx, 1, nil, CreateInput{Name: "Zippo 经典黑冰", Brand: "Zippo"})
	if err != nil || manual.LinkCount != 0 {
		t.Fatalf("manual create = %#v err=%v", manual, err)
	}
}

func TestCreateFromAlreadyLinkedProductConflicts(t *testing.T) {
	ctx := context.Background()
	taobao := zippoProduct("Zippo 黑冰 打火机", "taobao", zippoRaw)
	svc := newService(newMemRepo(taobao))
	if _, err := svc.CreateStandardProduct(ctx, 1, nil, CreateInput{FromProductID: &taobao.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateStandardProduct(ctx, 1, nil, CreateInput{FromProductID: &taobao.ID}); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v", err)
	}
}

func TestListLinksRejectsUnknownStatus(t *testing.T) {
	if _, _, _, err := newService(newMemRepo()).ListLinks(context.Background(), 1, "bogus", Page{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
}

func TestGetStandardProductReturnsLinks(t *testing.T) {
	ctx := context.Background()
	taobao := zippoProduct("Zippo 黑冰 打火机", "taobao", zippoRaw)
	svc := newService(newMemRepo(taobao))
	spu, err := svc.CreateStandardProduct(ctx, 1, nil, CreateInput{FromProductID: &taobao.ID})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := svc.GetStandardProduct(ctx, 1, spu.ID)
	if err != nil || detail.LinkCount != 1 || len(detail.Links) != 1 || detail.Links[0].Product == nil {
		t.Fatalf("detail=%#v err=%v", detail, err)
	}
	if _, err := svc.GetStandardProduct(ctx, 2, spu.ID); !errors.Is(err, ErrStandardAbsent) {
		t.Fatalf("cross-tenant get err = %v", err)
	}
}

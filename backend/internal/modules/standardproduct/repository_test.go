package standardproduct

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/modules/product"
	"github.com/trademind-ai/trademind/backend/internal/pkg/model"
	"gorm.io/gorm"
)

func newGormService(t *testing.T) (*Service, *GormRepository, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:standard_%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&product.Product{}, &product.ProductSKU{}, &product.ProductImage{}, &StandardProduct{}, &Link{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
	})
	repo := &GormRepository{DB: db}
	return &Service{Repo: repo}, repo, db
}

func seedProduct(t *testing.T, db *gorm.DB, tenantID int64, title, source, raw string) product.Product {
	t.Helper()
	p := zippoProduct(title, source, raw)
	p.TenantID = tenantID
	p.Status = "draft"
	p.ID = uuid.New()
	p.Base = model.Base{ID: p.ID}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

func TestGormRepositoryMatchingFlowAndTenantIsolation(t *testing.T) {
	ctx := context.Background()
	svc, repo, db := newGormService(t)
	taobao := seedProduct(t, db, 1, "Zippo之宝 黑冰 经典煤油打火机 Z-150", "taobao", zippoRaw)
	pdd := seedProduct(t, db, 1, "zippo 黑冰 打火机 正品 现货", "pinduoduo", zippoRaw)
	foreign := seedProduct(t, db, 2, "Zippo 黑冰 打火机", "taobao", zippoRaw)
	img := product.ProductImage{ProductID: taobao.ID, ImageType: "main", OriginURL: "https://img.example.test/a.jpg", SortOrder: 1}
	if err := db.Create(&img).Error; err != nil {
		t.Fatal(err)
	}

	spu, err := svc.CreateStandardProduct(ctx, 1, nil, CreateInput{FromProductID: &taobao.ID})
	if err != nil {
		t.Fatal(err)
	}
	if spu.MainImageURL != "https://img.example.test/a.jpg" {
		t.Fatalf("main image should come from the seeding product: %q", spu.MainImageURL)
	}

	run, err := svc.RunMatching(ctx, 1, RunInput{})
	if err != nil {
		t.Fatal(err)
	}
	if run.Scanned != 1 || run.AutoMatched != 1 {
		t.Fatalf("run = %#v (foreign tenant product must not be scanned)", run)
	}
	link, err := repo.GetLinkByProduct(ctx, 1, pdd.ID)
	if err != nil || link.Status != LinkAutoMatched || len(link.Signals) == 0 {
		t.Fatalf("link = %#v err=%v", link, err)
	}
	if _, err := repo.GetLinkByProduct(ctx, 2, foreign.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign product must stay unlinked, err=%v", err)
	}
	if _, err := repo.GetLink(ctx, 2, link.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant GetLink err=%v", err)
	}

	// Duplicate inserts for the same product are skipped, not failed.
	dup := Link{TenantID: 1, ProductID: pdd.ID, StandardProductID: spu.ID, Confidence: 90, Status: LinkAutoMatched, MatchedBy: MatchedByRule}
	if n, err := repo.CreateLinks(ctx, []Link{dup}); err != nil || n != 0 {
		t.Fatalf("duplicate CreateLinks n=%d err=%v", n, err)
	}

	counts, err := repo.CountLinks(ctx, 1, []uuid.UUID{spu.ID})
	if err != nil || counts[spu.ID] != 2 {
		t.Fatalf("counts=%v err=%v", counts, err)
	}
	pending, total, err := repo.ListLinks(ctx, 1, LinkQuery{Status: LinkAutoMatched, Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(pending) != 1 {
		t.Fatalf("ListLinks total=%d len=%d err=%v", total, len(pending), err)
	}
}

func TestGormRepositoryRejectedLinkListingAndTransition(t *testing.T) {
	ctx := context.Background()
	svc, repo, db := newGormService(t)
	taobao := seedProduct(t, db, 1, "Zippo 黑冰 打火机", "taobao", zippoRaw)
	pdd := seedProduct(t, db, 1, "Zippo 黑冰 打火机", "pinduoduo", `{"brand":"Zippo"}`)
	spu, err := svc.CreateStandardProduct(ctx, 1, nil, CreateInput{FromProductID: &taobao.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RunMatching(ctx, 1, RunInput{}); err != nil {
		t.Fatal(err)
	}
	link, err := repo.GetLinkByProduct(ctx, 1, pdd.ID)
	if err != nil || link.Status != LinkPendingReview {
		t.Fatalf("link=%#v err=%v", link, err)
	}

	auto, err := repo.ListUnlinkedProducts(ctx, 1, 10, false)
	if err != nil || len(auto) != 0 {
		t.Fatalf("auto listing should exclude linked products: %v err=%v", auto, err)
	}
	if _, err := svc.RejectLink(ctx, 1, nil, link.ID); err != nil {
		t.Fatal(err)
	}
	if auto, _ = repo.ListUnlinkedProducts(ctx, 1, 10, false); len(auto) != 0 {
		t.Fatalf("rejected product must be skipped by auto matching: %v", auto)
	}
	manual, err := repo.ListUnlinkedProducts(ctx, 1, 10, true)
	if err != nil || len(manual) != 1 || manual[0].ID != pdd.ID {
		t.Fatalf("rejected product must be listed for manual handling: %v err=%v", manual, err)
	}

	moved, err := repo.TransitionLink(ctx, 1, link.ID, []string{LinkPendingReview}, LinkConfirmed, nil, time.Now())
	if err != nil || moved {
		t.Fatalf("stale transition must not apply: moved=%v err=%v", moved, err)
	}
	view, err := svc.AttachProduct(ctx, 1, nil, spu.ID, pdd.ID)
	if err != nil || view.Status != LinkConfirmed || view.StandardProductID != spu.ID {
		t.Fatalf("attach view=%#v err=%v", view, err)
	}
}

func TestGormRepositoryKeywordSearchEscapesWildcards(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newGormService(t)
	for _, name := range []string{"Zippo 100% 黄铜", "Zippo 黑冰", "Other"} {
		if _, err := svc.CreateStandardProduct(ctx, 1, nil, CreateInput{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	rows, total, _, err := svc.ListStandardProducts(ctx, 1, "100%", Page{})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Name != "Zippo 100% 黄铜" {
		t.Fatalf("percent must be literal: total=%d rows=%v err=%v", total, rows, err)
	}
	rows, total, _, err = svc.ListStandardProducts(ctx, 1, "zippo", Page{PageSize: 1})
	if err != nil || total != 2 || len(rows) != 1 {
		t.Fatalf("pagination total=%d len=%d err=%v", total, len(rows), err)
	}
	if _, total, _, _ = svc.ListStandardProducts(ctx, 2, "", Page{}); total != 0 {
		t.Fatalf("other tenant must see nothing, total=%d", total)
	}
}

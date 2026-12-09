package productmigration

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/modules/product"
	"github.com/trademind-ai/trademind/backend/internal/modules/standardproduct"
	"github.com/trademind-ai/trademind/backend/internal/pkg/model"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var testNow = time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)

func newTestService(t *testing.T, publisher Publisher) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:migration_%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&product.Product{}, &product.ProductSKU{}, &product.ProductImage{}, &standardproduct.StandardProduct{}, &standardproduct.Link{}, &Task{}, &Item{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
	})
	return &Service{Repo: &GormRepository{DB: db}, Publisher: publisher, Now: func() time.Time { return testNow }}, db
}

type seed struct {
	title, source, raw string
	price              float64
	minPublish         *float64
	images             int
}

func seedProduct(t *testing.T, db *gorm.DB, tenantID int64, s seed) uuid.UUID {
	t.Helper()
	id := uuid.New()
	p := product.Product{Base: model.Base{ID: id}, TenantID: tenantID, Source: s.source, Title: s.title, Status: "draft", Currency: "CNY", RawData: datatypes.JSON(s.raw)}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	price := s.price
	if err := db.Create(&product.ProductSKU{HardDeleteBase: model.HardDeleteBase{ID: uuid.New()}, ProductID: id, SKUCode: "SKU-" + id.String()[:6], SKUName: "标准款", Price: &price, MinPublishPrice: s.minPublish}).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < s.images; i++ {
		img := product.ProductImage{HardDeleteBase: model.HardDeleteBase{ID: uuid.New()}, ProductID: id, ImageType: "main", PublicURL: fmt.Sprintf("https://img.example.test/%s/%d.jpg", id, i), SortOrder: i}
		if err := db.Create(&img).Error; err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func seedStandard(t *testing.T, db *gorm.DB, tenantID int64, name string, productIDs ...uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if err := db.Create(&standardproduct.StandardProduct{Base: model.Base{ID: id}, TenantID: tenantID, Code: "SPU-" + id.String()[:8], Name: name, Status: standardproduct.StatusActive}).Error; err != nil {
		t.Fatal(err)
	}
	for _, pid := range productIDs {
		if err := db.Create(&standardproduct.Link{TenantID: tenantID, ProductID: pid, StandardProductID: id, Confidence: 90, Status: standardproduct.LinkAutoMatched, MatchedBy: standardproduct.MatchedByRule}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return id
}

const fullAttrs = `{"attributes":[{"name":"品牌","value":"Zippo"},{"name":"型号","value":"200"},{"name":"材质","value":"黄铜"}]}`

func f(v float64) *float64 { return &v }

func TestConvertProductCleansTitleMapsCategoryAndAppliesMarkup(t *testing.T) {
	p := product.Product{
		Title: "【官方正品】ZIPPO之宝 200 哑光铬打火机 煤油防风 送男友 限时特惠 全国包邮 顺丰发货", Currency: "CNY", RawData: datatypes.JSON(fullAttrs),
		SKUs:   []product.ProductSKU{{SKUCode: "A", Price: f(100), MinPublishPrice: f(90)}},
		Images: []product.ProductImage{{PublicURL: "https://img.example.test/2.jpg", SortOrder: 2}, {OriginURL: "https://img.example.test/1.jpg", SortOrder: 1}},
	}
	rules, _ := RulesFor("douyin")
	conv, issues := convertProduct(p, "Zippo 200", rules, 10)
	if len([]rune(conv.Title)) > rules.TitleMax || conv.Title == "" || conv.Title[0] == 0xe3 && conv.Title[:3] == "【" {
		t.Fatalf("title = %q", conv.Title)
	}
	if conv.Category == nil || conv.Category.Code != "demo-douyin-lighter" {
		t.Fatalf("category = %#v", conv.Category)
	}
	if conv.SKUs[0].Price == nil || *conv.SKUs[0].Price != 110 || *conv.SKUs[0].MinPublishPrice != 90 {
		t.Fatalf("sku = %#v", conv.SKUs[0])
	}
	if len(conv.Images) != 2 || conv.Images[0] != "https://img.example.test/1.jpg" {
		t.Fatalf("images must be ordered: %#v", conv.Images)
	}
	if len(issues) != 1 || issues[0].Code != "title_truncated" || issues[0].Severity != SeverityWarning {
		t.Fatalf("issues = %#v", issues)
	}
	if len(validateConverted(conv, rules)) != 0 {
		t.Fatalf("a complete listing must validate: %#v", validateConverted(conv, rules))
	}
}

func TestFuelAndPartsMapToTheirOwnCategories(t *testing.T) {
	rules, _ := RulesFor("taobao")
	cases := map[string]string{
		"ZIPPO煤油 133ml 打火机专用油 原装": "demo-taobao-fuel",
		"Zippo 火石 棉芯 配件套装 通用":     "demo-taobao-parts",
		"Zippo打火机 黑冰 煤油防风":        "demo-taobao-lighter",
	}
	for title, want := range cases {
		conv, _ := convertProduct(product.Product{Title: title}, "", rules, 0)
		if conv.Category == nil || conv.Category.Code != want {
			t.Errorf("%q -> %#v, want %s", title, conv.Category, want)
		}
	}
	if conv, issues := convertProduct(product.Product{Title: "手机壳"}, "", rules, 0); conv.Category != nil || len(issues) != 1 || issues[0].Code != "category_unmapped" || issues[0].Severity != SeverityError {
		t.Fatalf("unmapped category must be an error: %#v %#v", conv.Category, issues)
	}
}

func TestValidateConvertedReportsEveryGap(t *testing.T) {
	rules, _ := RulesFor("douyin")
	issues := validateConverted(Converted{Title: "x", SKUs: []SKU{{SKUCode: "A"}}, Attributes: []Attr{{Name: AttrBrand, Value: "Zippo"}}}, rules)
	codes := map[string]int{}
	for _, i := range issues {
		codes[i.Code]++
	}
	if codes["attribute_missing"] != 2 || codes["image_missing"] != 1 || codes["price_invalid"] != 1 {
		t.Fatalf("codes = %v", codes)
	}
	if got := validateConverted(Converted{Title: "x"}, rules); len(got) == 0 {
		t.Fatal("no SKU must be reported")
	}
}

func TestMigrationFlowSimulatedPublish(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestService(t, SimulatedPublisher{})

	okTB := seedProduct(t, db, 1, seed{title: "Zippo打火机 经典哑光铬 200", source: "taobao", raw: fullAttrs, price: 199, images: 3})
	okDY := seedProduct(t, db, 1, seed{title: "ZIPPO之宝 200 哑光铬打火机", source: "douyin", raw: fullAttrs, price: 189, images: 3})
	spuReady := seedStandard(t, db, 1, "Zippo 200", okTB, okDY)

	// Source product exists but is missing a required attribute and images.
	thin := seedProduct(t, db, 1, seed{title: "黑色打火机 煤油 防风", source: "taobao", raw: `{"attributes":[{"name":"品牌","value":"Zippo"}]}`, price: 59, images: 0})
	spuBlocked := seedStandard(t, db, 1, "Zippo 黑冰", thin)

	// Floor price above the converted price fails at publish time.
	floor := seedProduct(t, db, 1, seed{title: "Zippo打火机 250 镜面铬", source: "taobao", raw: fullAttrs, price: 100, minPublish: f(150), images: 3})
	spuFloor := seedStandard(t, db, 1, "Zippo 250", floor)

	// Nothing on the source platform at all.
	spuNoSource := seedStandard(t, db, 1, "Zippo 火石", seedProduct(t, db, 1, seed{title: "Zippo 火石", source: "pinduoduo", raw: fullAttrs, price: 35, images: 3}))

	task, err := svc.CreateTask(ctx, 1, nil, CreateInput{SourcePlatform: "taobao", TargetPlatform: "douyin", StandardProductIDs: []uuid.UUID{spuReady, spuBlocked, spuFloor, spuNoSource, spuReady}})
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != TaskDraft || task.TotalCount != 4 || task.BlockedCount != 1 || task.Mode != ModeSimulated {
		t.Fatalf("task after create = %#v", task.Task)
	}

	if _, err := svc.Validate(ctx, 1, task.ID); !errors.Is(err, ErrState) {
		t.Fatalf("validate before convert err=%v", err)
	}
	if _, err := svc.Publish(ctx, 1, task.ID, PublishInput{Confirm: true}); !errors.Is(err, ErrState) {
		t.Fatalf("publish before validate err=%v", err)
	}

	task, err = svc.Convert(ctx, 1, task.ID)
	if err != nil || task.Status != TaskConverted {
		t.Fatalf("convert: %#v err=%v", task, err)
	}
	task, err = svc.Validate(ctx, 1, task.ID)
	if err != nil || task.Status != TaskValidated || task.ReadyCount != 2 || task.BlockedCount != 2 {
		t.Fatalf("validate: %#v err=%v", task.Task, err)
	}

	byStandard := map[uuid.UUID]ItemView{}
	for _, it := range task.Items {
		byStandard[it.StandardProductID] = it
	}
	if byStandard[spuReady].Status != ItemReady || byStandard[spuBlocked].Status != ItemBlocked || byStandard[spuNoSource].Status != ItemBlocked {
		t.Fatalf("item states: %v", map[string]string{"ready": byStandard[spuReady].Status, "blocked": byStandard[spuBlocked].Status, "nosource": byStandard[spuNoSource].Status})
	}
	var issues []Issue
	_ = json.Unmarshal(byStandard[spuReady].Issues, &issues)
	if len(issues) != 1 || issues[0].Code != "already_on_target" || issues[0].Severity != SeverityWarning {
		t.Fatalf("a duplicate on the target is a warning, not a blocker: %#v", issues)
	}

	// Revalidating is idempotent and never duplicates issues.
	again, err := svc.Validate(ctx, 1, task.ID)
	if err != nil || again.ReadyCount != 2 {
		t.Fatalf("revalidate: %#v err=%v", again, err)
	}

	if _, err := svc.Publish(ctx, 1, task.ID, PublishInput{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("publish without confirmation err=%v", err)
	}
	task, err = svc.Publish(ctx, 1, task.ID, PublishInput{Confirm: true})
	if err != nil || task.Status != TaskCompleted || task.SuccessCount != 1 || task.FailedCount != 1 || task.PublishedAt == nil {
		t.Fatalf("publish: %#v err=%v", task, err)
	}
	for _, it := range task.Items {
		var res map[string]any
		_ = json.Unmarshal(it.Result, &res)
		switch it.StandardProductID {
		case spuReady:
			if it.Status != ItemPublished || res["simulated"] != true || res["externalRef"] == nil {
				t.Fatalf("ready item: %#v %v", it.Status, res)
			}
		case spuFloor:
			if it.Status != ItemFailed || res["code"] != "below_min_publish_price" {
				t.Fatalf("floor item: %#v %v", it.Status, res)
			}
		}
	}

	// A completed task is final.
	for name, call := range map[string]func() error{
		"convert":  func() error { _, err := svc.Convert(ctx, 1, task.ID); return err },
		"validate": func() error { _, err := svc.Validate(ctx, 1, task.ID); return err },
		"publish":  func() error { _, err := svc.Publish(ctx, 1, task.ID, PublishInput{Confirm: true}); return err },
	} {
		if err := call(); !errors.Is(err, ErrState) {
			t.Errorf("%s after completion err=%v", name, err)
		}
	}

	// Tenant isolation.
	if _, err := svc.GetTask(ctx, 2, task.ID); !errors.Is(err, ErrTaskAbsent) {
		t.Fatalf("cross-tenant get err=%v", err)
	}
	if _, err := svc.Convert(ctx, 2, task.ID); !errors.Is(err, ErrTaskAbsent) {
		t.Fatalf("cross-tenant convert err=%v", err)
	}
	if _, err := svc.CreateTask(ctx, 2, nil, CreateInput{SourcePlatform: "taobao", TargetPlatform: "douyin", StandardProductIDs: []uuid.UUID{spuReady}}); !errors.Is(err, ErrStandardAbsent) {
		t.Fatalf("cross-tenant standard product err=%v", err)
	}
	list, total, _, err := svc.ListTasks(ctx, 1, Page{})
	if err != nil || total != 1 || len(list) != 1 {
		t.Fatalf("list: total=%d err=%v", total, err)
	}
}

func TestPublishFailsClosedWithoutPublisher(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestService(t, nil)
	pid := seedProduct(t, db, 1, seed{title: "Zippo打火机 200", source: "taobao", raw: fullAttrs, price: 100, images: 3})
	spu := seedStandard(t, db, 1, "Zippo 200", pid)
	task, err := svc.CreateTask(ctx, 1, nil, CreateInput{SourcePlatform: "taobao", TargetPlatform: "pinduoduo", StandardProductIDs: []uuid.UUID{spu}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, 1, task.ID, PublishInput{Confirm: true}); !errors.Is(err, ErrPublisherUnavailable) {
		t.Fatalf("err=%v, want ErrPublisherUnavailable", err)
	}
	if opts := svc.Options(); opts.Publish || opts.Mode != ModeSimulated {
		t.Fatalf("options = %#v", opts)
	}
}

func TestCreateTaskValidation(t *testing.T) {
	ctx := context.Background()
	svc, db := newTestService(t, SimulatedPublisher{})
	spu := seedStandard(t, db, 1, "Zippo 200")
	valid := CreateInput{SourcePlatform: "taobao", TargetPlatform: "douyin", StandardProductIDs: []uuid.UUID{spu}}
	cases := map[string]func(CreateInput) CreateInput{
		"same platform":    func(in CreateInput) CreateInput { in.TargetPlatform = "taobao"; return in },
		"unknown platform": func(in CreateInput) CreateInput { in.TargetPlatform = "shopee"; return in },
		"no products":      func(in CreateInput) CreateInput { in.StandardProductIDs = nil; return in },
		"markup too high":  func(in CreateInput) CreateInput { in.PriceMarkupPct = 150; return in },
		"markup too low":   func(in CreateInput) CreateInput { in.PriceMarkupPct = -80; return in },
		"too many": func(in CreateInput) CreateInput {
			for i := 0; i < maxItemsPerTask+1; i++ {
				in.StandardProductIDs = append(in.StandardProductIDs, uuid.New())
			}
			return in
		},
	}
	for name, mutate := range cases {
		if _, err := svc.CreateTask(ctx, 1, nil, mutate(valid)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err=%v, want ErrInvalid", name, err)
		}
	}
	if _, err := svc.CreateTask(ctx, 1, nil, CreateInput{SourcePlatform: "taobao", TargetPlatform: "douyin", StandardProductIDs: []uuid.UUID{uuid.New()}}); !errors.Is(err, ErrStandardAbsent) {
		t.Fatalf("unknown standard product err=%v", err)
	}
}

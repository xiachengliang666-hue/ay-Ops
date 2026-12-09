package pricemonitor

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/modules/product"
	"github.com/trademind-ai/trademind/backend/internal/modules/standardproduct"
	"github.com/trademind-ai/trademind/backend/internal/pkg/model"
	"gorm.io/gorm"
)

var testNow = time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)

func newTestService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:price_%s?mode=memory&cache=shared", uuid.NewString())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&product.Product{}, &standardproduct.StandardProduct{}, &standardproduct.Link{}, &Monitor{}, &Point{}, &Alert{}, &Guide{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sqlDB, _ := db.DB()
		_ = sqlDB.Close()
	})
	return &Service{Repo: &GormRepository{DB: db}, Now: func() time.Time { return testNow }}, db
}

func seedProduct(t *testing.T, db *gorm.DB, tenantID int64, title, source string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	p := product.Product{Base: model.Base{ID: id}, TenantID: tenantID, Source: source, Title: title, Status: "draft", Currency: "CNY"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

func seedStandard(t *testing.T, db *gorm.DB, tenantID int64, name string, productIDs ...uuid.UUID) uuid.UUID {
	t.Helper()
	id := uuid.New()
	sp := standardproduct.StandardProduct{Base: model.Base{ID: id}, TenantID: tenantID, Code: "SPU-" + id.String()[:8], Name: name, Status: standardproduct.StatusActive}
	if err := db.Create(&sp).Error; err != nil {
		t.Fatal(err)
	}
	for _, pid := range productIDs {
		link := standardproduct.Link{TenantID: tenantID, ProductID: pid, StandardProductID: id, Confidence: 90, Status: standardproduct.LinkAutoMatched, MatchedBy: standardproduct.MatchedByRule}
		if err := db.Create(&link).Error; err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func f(v float64) *float64 { return &v }

func TestDetectBreachesRules(t *testing.T) {
	m := &Monitor{TargetPrice: f(100), DropThresholdPct: 10}
	guide := &Guide{GuidePrice: 200, GapPct: 10}

	if got := detectBreaches(m, f(150), 140, nil); len(got) != 0 {
		t.Fatalf("no rule should trigger: %#v", got)
	}
	got := detectBreaches(m, f(150), 99, nil)
	if len(got) != 2 || got[0].Kind != AlertBelowTarget || got[1].Kind != AlertPriceDrop {
		t.Fatalf("below target and 34%% drop expected: %#v", got)
	}
	if got := detectBreaches(&Monitor{DropThresholdPct: 10}, f(100), 90, nil); len(got) != 1 || got[0].Detail["dropPct"] != 10.0 {
		t.Fatalf("exactly-at-threshold drop must trigger: %#v", got)
	}
	if got := detectBreaches(&Monitor{DropThresholdPct: 10}, nil, 50, nil); len(got) != 0 {
		t.Fatalf("a first price has nothing to drop from: %#v", got)
	}
	if got := detectBreaches(&Monitor{}, f(100), 90, guide); len(got) != 1 || got[0].Kind != AlertBelowGuide || got[0].Severity != SeverityCritical {
		t.Fatalf("90 is under the 180 floor: %#v", got)
	}
	if got := detectBreaches(&Monitor{}, f(100), 180, guide); len(got) != 0 {
		t.Fatalf("the floor itself is allowed: %#v", got)
	}
}

func TestCreateMonitorValidation(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	bad := []CreateInput{
		{Name: "", Platform: "taobao"},
		{Name: "x", Platform: "Tao Bao!"},
		{Name: "x", Platform: "taobao", SourceURL: "javascript:alert(1)"},
		{Name: "x", Platform: "taobao", TargetPrice: f(-1)},
		{Name: "x", Platform: "taobao", DropThresholdPct: 95},
		{Name: "x", Platform: "taobao", InitialPrice: f(0)},
		{Name: "x"},
	}
	for i, in := range bad {
		if _, _, err := svc.CreateMonitor(ctx, 1, nil, in); !errors.Is(err, ErrInvalid) {
			t.Errorf("case %d: err=%v, want ErrInvalid", i, err)
		}
	}
	foreign := seedProduct(t, db, 2, "foreign", "taobao")
	if _, _, err := svc.CreateMonitor(ctx, 1, nil, CreateInput{Name: "x", ProductID: &foreign}); !errors.Is(err, ErrProductAbsent) {
		t.Fatalf("a product of another tenant must look absent, err=%v", err)
	}
	own := seedProduct(t, db, 1, "Zippo 200", "pinduoduo")
	v, _, err := svc.CreateMonitor(ctx, 1, nil, CreateInput{Name: "Zippo 200 拼多多", ProductID: &own})
	if err != nil || v.Platform != "pinduoduo" || v.Currency != "CNY" {
		t.Fatalf("platform should default from the product: %#v err=%v", v, err)
	}
}

func TestRecordPointsAlertsAndBackfill(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	v, alerts, err := svc.CreateMonitor(ctx, 1, nil, CreateInput{Name: "m", Platform: "taobao", TargetPrice: f(150), DropThresholdPct: 10, InitialPrice: f(200)})
	if err != nil || alerts != 0 || v.LastPrice == nil || *v.LastPrice != 200 {
		t.Fatalf("create: %#v alerts=%d err=%v", v, alerts, err)
	}

	// Backfilled history older than the latest point never alerts or moves the latest price.
	old := testNow.AddDate(0, 0, -5)
	res, err := svc.RecordPoints(ctx, 1, v.ID, RecordInput{Points: []PointInput{{Price: 90, ObservedAt: old, Source: SourceImport}}})
	if err != nil || res.AlertsCreated != 0 || *res.Monitor.LastPrice != 200 {
		t.Fatalf("backfill: %#v err=%v", res, err)
	}

	// A new low raises both a target alert and a drop alert.
	res, err = svc.RecordPoints(ctx, 1, v.ID, RecordInput{Points: []PointInput{{Price: 140}}})
	if err != nil || res.AlertsCreated != 2 || !res.Monitor.BelowTarget {
		t.Fatalf("drop: %#v err=%v", res, err)
	}
	// The level-triggered target alert is not duplicated while open; a further drop still is.
	res, err = svc.RecordPoints(ctx, 1, v.ID, RecordInput{Points: []PointInput{{Price: 120, ObservedAt: testNow.Add(time.Minute)}}})
	if err != nil || res.AlertsCreated != 1 {
		t.Fatalf("second low should only add the drop alert: %#v err=%v", res, err)
	}

	list, total, _, err := svc.ListAlerts(ctx, 1, AlertOpen, Page{})
	if err != nil || total != 3 || len(list) != 3 || list[0].MonitorName != "m" {
		t.Fatalf("alerts total=%d err=%v %#v", total, err, list)
	}
	if _, err := svc.AcknowledgeAlert(ctx, 1, nil, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if sum, _ := svc.Summary(ctx, 1); sum.OpenAlerts != 2 {
		t.Fatalf("open alerts = %d", sum.OpenAlerts)
	}
	if _, err := svc.AcknowledgeAlert(ctx, 2, nil, list[1].ID); !errors.Is(err, ErrAlertAbsent) {
		t.Fatalf("cross-tenant acknowledge err=%v", err)
	}

	for _, in := range []RecordInput{
		{},
		{Points: []PointInput{{Price: -5}}},
		{Points: []PointInput{{Price: 10, ObservedAt: testNow.Add(time.Hour)}}},
		{Points: []PointInput{{Price: 10, ObservedAt: testNow.AddDate(-2, 0, 0)}}},
		{Points: []PointInput{{Price: 10, Source: "crawler"}}},
	} {
		if _, err := svc.RecordPoints(ctx, 1, v.ID, in); !errors.Is(err, ErrInvalid) {
			t.Errorf("input %#v: err=%v, want ErrInvalid", in, err)
		}
	}
	if _, err := svc.RecordPoints(ctx, 2, v.ID, RecordInput{Points: []PointInput{{Price: 10}}}); !errors.Is(err, ErrMonitorAbsent) {
		t.Fatalf("cross-tenant record err=%v", err)
	}
}

func TestPausedMonitorRecordsButDoesNotAlert(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	v, _, err := svc.CreateMonitor(ctx, 1, nil, CreateInput{Name: "m", Platform: "douyin", TargetPrice: f(100), InitialPrice: f(150)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateMonitor(ctx, 1, v.ID, UpdateInput{Name: "m", TargetPrice: f(100), Status: StatusPaused}); err != nil {
		t.Fatal(err)
	}
	res, err := svc.RecordPoints(ctx, 1, v.ID, RecordInput{Points: []PointInput{{Price: 80}}})
	if err != nil || res.Added != 1 || res.AlertsCreated != 0 {
		t.Fatalf("paused: %#v err=%v", res, err)
	}
	detail, err := svc.GetMonitor(ctx, 1, v.ID, 30)
	if err != nil || detail.Stats == nil || detail.Stats.Min != 80 || detail.Stats.Count != 2 {
		t.Fatalf("detail: %#v err=%v", detail, err)
	}
}

func TestCrossPlatformComparisonAndGuide(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	tb := seedProduct(t, db, 1, "Zippo 200 淘宝", "taobao")
	pdd := seedProduct(t, db, 1, "Zippo 200 拼多多", "pinduoduo")
	dy := seedProduct(t, db, 1, "Zippo 200 抖音", "douyin")
	spu := seedStandard(t, db, 1, "Zippo 200", tb, pdd, dy)
	seedStandard(t, db, 2, "Foreign", seedProduct(t, db, 2, "x", "taobao"))

	for _, c := range []struct {
		pid   uuid.UUID
		price float64
	}{{tb, 199}, {pdd, 169}} {
		if _, _, err := svc.CreateMonitor(ctx, 1, nil, CreateInput{Name: "m", ProductID: &c.pid, InitialPrice: f(c.price)}); err != nil {
			t.Fatal(err)
		}
	}

	cmps, err := svc.Comparisons(ctx, 1, nil, 14)
	if err != nil || len(cmps) != 1 {
		t.Fatalf("only this tenant's standard products: %#v err=%v", cmps, err)
	}
	cmp := cmps[0]
	if len(cmp.Rows) != 3 || *cmp.LowestPrice != 169 || *cmp.HighestPrice != 199 || *cmp.SpreadPct != 15.08 {
		t.Fatalf("comparison: %#v", cmp)
	}
	states := map[string]string{}
	for _, r := range cmp.Rows {
		states[r.Platform] = r.Status
	}
	if states["douyin"] != RowNoMonitor || states["taobao"] != RowOK || len(cmp.Series) != 2 {
		t.Fatalf("states=%v series=%d", states, len(cmp.Series))
	}

	// Guide 200 with a 10%% gap puts the floor at 180: pdd (169) breaches, taobao (199) does not.
	saved, created, err := svc.SaveGuide(ctx, 1, spu, GuideInput{GuidePrice: 200})
	if err != nil || created != 1 || saved.BelowGuideCount != 1 || saved.Guide.FloorPrice != 180 {
		t.Fatalf("guide: %#v created=%d err=%v", saved, created, err)
	}
	// Re-saving the same guide does not duplicate the open alert.
	if _, created, err = svc.SaveGuide(ctx, 1, spu, GuideInput{GuidePrice: 200}); err != nil || created != 0 {
		t.Fatalf("re-save created=%d err=%v", created, err)
	}
	// A new price below the floor on a linked monitor alerts through the guide.
	var tbMonitor Monitor
	if err := db.Where("product_id = ?", tb).First(&tbMonitor).Error; err != nil {
		t.Fatal(err)
	}
	res, err := svc.RecordPoints(ctx, 1, tbMonitor.ID, RecordInput{Points: []PointInput{{Price: 150}}})
	if err != nil || res.AlertsCreated != 1 {
		t.Fatalf("taobao breach: %#v err=%v", res, err)
	}
	list, _, _, _ := svc.ListAlerts(ctx, 1, AlertOpen, Page{})
	if len(list) != 2 || list[0].StandardName != "Zippo 200" || list[0].Kind != AlertBelowGuide {
		t.Fatalf("alerts: %#v", list)
	}

	if _, _, err := svc.SaveGuide(ctx, 1, spu, GuideInput{GuidePrice: 0}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("zero guide err=%v", err)
	}
	if _, _, err := svc.SaveGuide(ctx, 2, spu, GuideInput{GuidePrice: 100}); !errors.Is(err, ErrStandardAbsent) {
		t.Fatalf("cross-tenant guide err=%v", err)
	}
	if _, err := svc.Comparisons(ctx, 2, &spu, 14); !errors.Is(err, ErrStandardAbsent) {
		t.Fatalf("cross-tenant comparison err=%v", err)
	}
}

func TestListMonitorsFilterAndDelete(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	a, _, _ := svc.CreateMonitor(ctx, 1, nil, CreateInput{Name: "Zippo_100% 淘宝", Platform: "taobao", TargetPrice: f(100)})
	if _, err := svc.RecordPoints(ctx, 1, a.ID, RecordInput{Points: []PointInput{{Price: 90}}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.CreateMonitor(ctx, 1, nil, CreateInput{Name: "其它", Platform: "douyin"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.CreateMonitor(ctx, 2, nil, CreateInput{Name: "Zippo_100% 别家", Platform: "taobao"}); err != nil {
		t.Fatal(err)
	}
	rows, total, _, err := svc.ListMonitors(ctx, 1, MonitorFilter{Keyword: "zippo_100%"}, Page{})
	if err != nil || total != 1 || rows[0].ID != a.ID {
		t.Fatalf("keyword must be escaped and tenant scoped: total=%d err=%v", total, err)
	}
	if _, _, _, err := svc.ListMonitors(ctx, 1, MonitorFilter{Status: "bogus"}, Page{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("status err=%v", err)
	}
	if err := svc.DeleteMonitor(ctx, 2, a.ID); !errors.Is(err, ErrMonitorAbsent) {
		t.Fatalf("cross-tenant delete err=%v", err)
	}
	if err := svc.DeleteMonitor(ctx, 1, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetMonitor(ctx, 1, a.ID, 14); !errors.Is(err, ErrMonitorAbsent) {
		t.Fatalf("deleted monitor err=%v", err)
	}
	if _, total, _, err := svc.ListAlerts(ctx, 1, "", Page{}); err != nil || total != 0 {
		t.Fatalf("deleting a monitor must remove its alerts: total=%d err=%v", total, err)
	}
}

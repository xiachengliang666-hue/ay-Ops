package standardproduct

import (
	"testing"

	"github.com/google/uuid"
	"github.com/trademind-ai/trademind/backend/internal/modules/product"
	"github.com/trademind-ai/trademind/backend/internal/pkg/model"
	"gorm.io/datatypes"
)

func rawJSON(s string) datatypes.JSON { return datatypes.JSON(s) }

func zippoProduct(title, source, raw string, skuCodes ...string) product.Product {
	p := product.Product{
		Base: model.Base{ID: uuid.New()}, TenantID: 1, Source: source, Title: title,
		Currency: "CNY", RawData: rawJSON(raw),
	}
	for _, code := range skuCodes {
		price := 199.0
		p.SKUs = append(p.SKUs, product.ProductSKU{SKUCode: code, Price: &price})
	}
	return p
}

func TestStandardizeReadsBrandCodeAndAttrs(t *testing.T) {
	p := zippoProduct("Zippo 之宝 黑冰 打火机", "taobao",
		`{"attributes":[{"name":"品牌","value":"Zippo"},{"name":"型号","value":"Z-150"},{"name":"材质","value":"黄铜"}]}`,
		"150-A")
	n := Standardize(p)
	if n.Brand != "Zippo" || n.ModelCode != "Z-150" {
		t.Fatalf("brand/model = %q/%q", n.Brand, n.ModelCode)
	}
	if n.Attrs["材质"] != "黄铜" || len(n.Attrs) != 1 {
		t.Fatalf("attrs should hold only non brand/code keys: %#v", n.Attrs)
	}
	if len(n.Codes) != 2 || n.Codes[0] != "z150" || n.Codes[1] != "150a" {
		t.Fatalf("codes = %#v", n.Codes)
	}
	if n.MinPrice == nil || *n.MinPrice != 199 {
		t.Fatalf("minPrice = %v", n.MinPrice)
	}
}

func TestStandardizeAcceptsMapAttributesAndTopLevelBrand(t *testing.T) {
	n := Standardize(zippoProduct("t", "pinduoduo", `{"brand":"Zippo","attributes":{"货号":"Z150"}}`))
	if n.Brand != "Zippo" || n.ModelCode != "Z150" {
		t.Fatalf("brand/model = %q/%q", n.Brand, n.ModelCode)
	}
}

func TestStandardizeIgnoresInvalidRaw(t *testing.T) {
	n := Standardize(zippoProduct("only title", "douyin", `not-json`))
	if n.Title != "only title" || n.Brand != "" || len(n.Attrs) != 0 {
		t.Fatalf("unexpected normalized: %#v", n)
	}
}

func TestScoreSameProductAcrossPlatformsIsAutoMatched(t *testing.T) {
	spu := Normalized{Title: "Zippo 黑冰 经典 煤油打火机", Brand: "Zippo", ModelCode: "Z-150", Codes: []string{"z150"}, Attrs: map[string]string{"材质": "黄铜"}}
	platform := Normalized{Title: "zippo之宝 黑冰 煤油打火机 正品", Brand: "ZIPPO", Codes: []string{"z150"}, Attrs: map[string]string{"材质": "黄铜"}}
	score, sig := Score(platform, spu)
	if sig.Code != weightCode || sig.Brand != weightBrand || sig.BrandConflict {
		t.Fatalf("signals = %#v", sig)
	}
	if status, ok := Decide(score); !ok || status != LinkAutoMatched {
		t.Fatalf("score %d decided %q ok=%v", score, status, ok)
	}
}

func TestScoreBrandAndTitleWithoutCodeNeedsReview(t *testing.T) {
	spu := Normalized{Title: "Zippo 黑冰 经典 煤油打火机", Brand: "Zippo"}
	platform := Normalized{Title: "Zippo 黑冰 煤油打火机", Brand: "Zippo"}
	score, _ := Score(platform, spu)
	if status, ok := Decide(score); !ok || status != LinkPendingReview {
		t.Fatalf("score %d decided %q ok=%v", score, status, ok)
	}
}

func TestScoreBrandConflictNeverReachesReview(t *testing.T) {
	spu := Normalized{Title: "Zippo 黑冰 打火机", Brand: "Zippo", Codes: []string{"z150"}}
	platform := Normalized{Title: "Zippo 黑冰 打火机", Brand: "Other", Codes: []string{"z150"}}
	score, sig := Score(platform, spu)
	if !sig.BrandConflict {
		t.Fatal("expected brand conflict")
	}
	if _, ok := Decide(score); ok {
		t.Fatalf("conflicting brand must not produce a candidate, score=%d", score)
	}
}

func TestScoreUnrelatedProductsAreUnmatched(t *testing.T) {
	score, _ := Score(
		Normalized{Title: "不锈钢保温杯 500ml", Brand: "Acme"},
		Normalized{Title: "Zippo 黑冰 打火机", Brand: "Zippo"},
	)
	if _, ok := Decide(score); ok {
		t.Fatalf("unrelated products matched with score %d", score)
	}
}

func TestDecideBoundaries(t *testing.T) {
	cases := []struct {
		score  int
		status string
		ok     bool
	}{
		{AutoThreshold, LinkAutoMatched, true},
		{AutoThreshold - 1, LinkPendingReview, true},
		{ReviewThreshold, LinkPendingReview, true},
		{ReviewThreshold - 1, "", false},
		{0, "", false},
	}
	for _, tc := range cases {
		status, ok := Decide(tc.score)
		if status != tc.status || ok != tc.ok {
			t.Errorf("Decide(%d) = %q,%v want %q,%v", tc.score, status, ok, tc.status, tc.ok)
		}
	}
}

func TestNormalizeCodeDropsShortAndDuplicates(t *testing.T) {
	codes := appendCode(nil, "ab")
	codes = appendCode(codes, "Z-150")
	codes = appendCode(codes, "z150 ")
	if len(codes) != 1 || codes[0] != "z150" {
		t.Fatalf("codes = %#v", codes)
	}
}

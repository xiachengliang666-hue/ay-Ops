package productmigration

import (
	"math"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/trademind-ai/trademind/backend/internal/modules/product"
	"github.com/trademind-ai/trademind/backend/internal/modules/standardproduct"
)

const maxConvertedImages = 9

var bracketed = regexp.MustCompile(`【[^】]*】|\[[^\]]*\]`)

// CategoryRef is the recommended target category.
type CategoryRef struct {
	Code string `json:"code"`
	Path string `json:"path"`
}

// Attr is one converted attribute.
type Attr struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// SKU is one converted SKU. Prices carry the task's markup.
type SKU struct {
	SourceSKUCode   string   `json:"sourceSkuCode"`
	SKUCode         string   `json:"skuCode"`
	Name            string   `json:"name"`
	Price           *float64 `json:"price,omitempty"`
	MinPublishPrice *float64 `json:"minPublishPrice,omitempty"`
}

// Converted is the target-platform listing built from a source product.
type Converted struct {
	Title       string       `json:"title"`
	Description string       `json:"description,omitempty"`
	Category    *CategoryRef `json:"category,omitempty"`
	Attributes  []Attr       `json:"attributes"`
	SKUs        []SKU        `json:"skus"`
	Images      []string     `json:"images"`
	Currency    string       `json:"currency"`
}

// Issue is a finding about an item. Text is rendered by the client from
// Code and Params.
type Issue struct {
	Code     string         `json:"code"`
	Severity string         `json:"severity"`
	Phase    string         `json:"phase"`
	Params   map[string]any `json:"params,omitempty"`
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func cleanTitle(s string) string {
	s = bracketed.ReplaceAllString(s, " ")
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n]))
}

// convertProduct standardizes a source product and maps it to the target
// platform's shape. It never mutates the source product.
func convertProduct(p product.Product, standardName string, rules TargetRules, markupPct float64) (Converted, []Issue) {
	var issues []Issue
	norm := standardproduct.Standardize(p)

	title := cleanTitle(norm.Title)
	if n := utf8.RuneCountInString(title); n > rules.TitleMax {
		issues = append(issues, Issue{Code: "title_truncated", Severity: SeverityWarning, Phase: PhaseConvert, Params: map[string]any{"max": rules.TitleMax, "length": n}})
		title = truncateRunes(title, rules.TitleMax)
	}

	out := Converted{Title: title, Description: strings.TrimSpace(p.Description), Currency: p.Currency, Attributes: []Attr{}, SKUs: []SKU{}, Images: []string{}}
	if out.Currency == "" {
		out.Currency = "CNY"
	}

	if norm.Brand != "" {
		out.Attributes = append(out.Attributes, Attr{Name: AttrBrand, Value: norm.Brand})
	}
	if norm.ModelCode != "" {
		out.Attributes = append(out.Attributes, Attr{Name: AttrModel, Value: norm.ModelCode})
	}
	raw := standardproduct.RawAttributes(p)
	names := make([]string, 0, len(raw))
	for name := range raw {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if isBrandOrModelKey(name) {
			continue
		}
		out.Attributes = append(out.Attributes, Attr{Name: name, Value: raw[name]})
	}

	if cat := rules.categoryFor(title + " " + standardName); cat != nil {
		out.Category = cat
	} else {
		issues = append(issues, Issue{Code: "category_unmapped", Severity: SeverityError, Phase: PhaseConvert})
	}

	for _, sku := range p.SKUs {
		c := SKU{SourceSKUCode: sku.SKUCode, SKUCode: sku.SKUCode, Name: sku.SKUName, MinPublishPrice: sku.MinPublishPrice}
		if sku.Price != nil {
			price := round2(*sku.Price * (1 + markupPct/100))
			c.Price = &price
		}
		out.SKUs = append(out.SKUs, c)
	}

	imgs := append([]product.ProductImage(nil), p.Images...)
	sort.SliceStable(imgs, func(i, j int) bool { return imgs[i].SortOrder < imgs[j].SortOrder })
	for _, img := range imgs {
		url := img.PublicURL
		if url == "" {
			url = img.OriginURL
		}
		if url != "" && len(out.Images) < maxConvertedImages {
			out.Images = append(out.Images, url)
		}
	}
	return out, issues
}

func isBrandOrModelKey(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "品牌", "品牌名称", "brand", "型号", "货号", "款号", "款式编号", "model", "model_code", "sku":
		return true
	}
	return false
}

// validateConverted checks a converted listing against the target rules.
func validateConverted(c Converted, rules TargetRules) []Issue {
	var issues []Issue
	add := func(code string, params map[string]any) {
		issues = append(issues, Issue{Code: code, Severity: SeverityError, Phase: PhaseValidate, Params: params})
	}
	if strings.TrimSpace(c.Title) == "" {
		add("title_missing", nil)
	}
	have := map[string]bool{}
	for _, a := range c.Attributes {
		if strings.TrimSpace(a.Value) != "" {
			have[a.Name] = true
		}
	}
	for _, name := range rules.RequiredAttrs {
		if !have[name] {
			add("attribute_missing", map[string]any{"attribute": name})
		}
	}
	if len(c.Images) < rules.MinImages {
		add("image_missing", map[string]any{"min": rules.MinImages, "have": len(c.Images)})
	}
	if len(c.SKUs) == 0 {
		add("sku_missing", nil)
	}
	for _, sku := range c.SKUs {
		if sku.Price == nil || *sku.Price <= 0 {
			add("price_invalid", map[string]any{"skuCode": sku.SKUCode})
		}
	}
	return issues
}

func hasError(issues []Issue) bool {
	for _, i := range issues {
		if i.Severity == SeverityError {
			return true
		}
	}
	return false
}

func withoutPhase(issues []Issue, phase string) []Issue {
	out := make([]Issue, 0, len(issues))
	for _, i := range issues {
		if i.Phase != phase {
			out = append(out, i)
		}
	}
	return out
}

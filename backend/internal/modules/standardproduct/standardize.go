package standardproduct

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/trademind-ai/trademind/backend/internal/modules/product"
	"gorm.io/datatypes"
)

const (
	maxAttrs        = 30
	maxAttrValueLen = 128
	minCodeLen      = 3
)

var (
	brandKeys = map[string]struct{}{"品牌": {}, "品牌名称": {}, "brand": {}}
	codeKeys  = map[string]struct{}{
		"型号": {}, "货号": {}, "款号": {}, "商品编号": {}, "商品编码": {},
		"model": {}, "modelcode": {}, "model_code": {}, "itemno": {}, "item_no": {},
	}
)

// Normalized is the platform-neutral view of a product or standard product that
// the matcher compares. It is derived data and never persisted.
type Normalized struct {
	Title     string
	Brand     string
	ModelCode string
	Codes     []string
	Attrs     map[string]string
	ImageURL  string
	MinPrice  *float64
}

// Standardize converts a collected platform product into the comparable form.
func Standardize(p product.Product) Normalized {
	n := Normalized{Title: strings.TrimSpace(p.Title), Attrs: map[string]string{}}
	if n.Title == "" {
		n.Title = strings.TrimSpace(p.OriginalTitle)
	}
	raw := rawAttributes(p.RawData)
	keys := make([]string, 0, len(raw))
	for key := range raw {
		keys = append(keys, key)
	}
	sort.Strings(keys) // deterministic when several keys compete for brand/code
	for _, key := range keys {
		value := raw[key]
		nk := normalizeKey(key)
		switch {
		case isIn(brandKeys, nk):
			if n.Brand == "" {
				n.Brand = value
			}
		case isIn(codeKeys, nk):
			if n.ModelCode == "" {
				n.ModelCode = value
			}
		default:
			if len(n.Attrs) < maxAttrs {
				n.Attrs[nk] = value
			}
		}
	}
	if n.Brand == "" {
		n.Brand = rawTopLevelString(p.RawData, "brand")
	}
	n.Codes = appendCode(n.Codes, n.ModelCode)
	for _, sku := range p.SKUs {
		n.Codes = appendCode(n.Codes, sku.SKUCode)
		if sku.Price != nil && (n.MinPrice == nil || *sku.Price < *n.MinPrice) {
			price := *sku.Price
			n.MinPrice = &price
		}
	}
	n.ImageURL = firstImageURL(p)
	return n
}

// standardizeStandard converts a stored standard product to the same form.
func standardizeStandard(sp StandardProduct) Normalized {
	n := Normalized{
		Title:     strings.TrimSpace(sp.Name),
		Brand:     strings.TrimSpace(sp.Brand),
		ModelCode: strings.TrimSpace(sp.ModelCode),
		Attrs:     map[string]string{},
		ImageURL:  sp.MainImageURL,
	}
	if len(sp.Attrs) > 0 {
		var stored map[string]string
		if err := json.Unmarshal(sp.Attrs, &stored); err == nil {
			for k, v := range stored {
				n.Attrs[normalizeKey(k)] = v
			}
		}
	}
	n.Codes = appendCode(nil, sp.ModelCode)
	return n
}

func firstImageURL(p product.Product) string {
	var best *product.ProductImage
	for i := range p.Images {
		img := &p.Images[i]
		if img.PublicURL == "" && img.OriginURL == "" {
			continue
		}
		if best == nil || img.SortOrder < best.SortOrder {
			best = img
		}
	}
	if best == nil {
		for _, sku := range p.SKUs {
			if sku.ImageURL != "" {
				return sku.ImageURL
			}
		}
		return ""
	}
	if best.PublicURL != "" {
		return best.PublicURL
	}
	return best.OriginURL
}

// RawAttributes exposes the collector attributes of a product as name/value
// pairs so other modules (for example migration) read them the same way.
func RawAttributes(p product.Product) map[string]string { return rawAttributes(p.RawData) }

// rawAttributes reads collector `attributes` (array of name/value pairs or a map).
func rawAttributes(raw datatypes.JSON) map[string]string {
	out := map[string]string{}
	if len(raw) == 0 {
		return out
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return out
	}
	switch attrs := doc["attributes"].(type) {
	case map[string]any:
		for k, v := range attrs {
			if s, ok := scalarString(v); ok {
				out[k] = s
			}
		}
	case []any:
		for _, item := range attrs {
			pair, ok := item.(map[string]any)
			if !ok {
				continue
			}
			name := firstString(pair, "name", "key", "label")
			value := firstString(pair, "value", "val")
			if name != "" && value != "" {
				out[name] = value
			}
		}
	}
	return out
}

func rawTopLevelString(raw datatypes.JSON, key string) string {
	if len(raw) == 0 {
		return ""
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return ""
	}
	s, _ := scalarString(doc[key])
	return s
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := scalarString(m[k]); ok {
			return s
		}
	}
	return ""
}

func scalarString(v any) (string, bool) {
	var s string
	switch t := v.(type) {
	case string:
		s = t
	case float64:
		s = fmt.Sprint(t)
	case bool:
		s = fmt.Sprint(t)
	default:
		return "", false
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "", false
	}
	if r := []rune(s); len(r) > maxAttrValueLen {
		s = string(r[:maxAttrValueLen])
	}
	return s, true
}

func isIn(set map[string]struct{}, key string) bool {
	_, ok := set[key]
	return ok
}

func normalizeKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.NewReplacer(" ", "", ":", "", "：", "").Replace(s)
}

// normalizeCode keeps letters, digits and Han so "Z-200 " equals "z200".
func normalizeCode(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func appendCode(codes []string, raw string) []string {
	code := normalizeCode(raw)
	if len([]rune(code)) < minCodeLen {
		return codes
	}
	for _, existing := range codes {
		if existing == code {
			return codes
		}
	}
	return append(codes, code)
}

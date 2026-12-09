package productmigration

import "strings"

// RulesVersion marks the bundled target-platform rules. They are demonstration
// rules to exercise the workflow, not the platforms' official listing rules;
// real rules must come from each platform's open API before real publishing.
const RulesVersion = "demo-1"

// CategoryRule maps title keywords to a target category. Codes are
// placeholders, not real platform category IDs.
type CategoryRule struct {
	Keywords []string
	Code     string
	Path     string
}

// TargetRules is what a target platform requires of a listing.
type TargetRules struct {
	Platform      string
	TitleMax      int
	MinImages     int
	RequiredAttrs []string
	Categories    []CategoryRule
}

// Attribute names used in converted listings.
const (
	AttrBrand = "品牌"
	AttrModel = "型号"
)

var targetRules = map[string]TargetRules{
	"taobao": {
		Platform: "taobao", TitleMax: 60, MinImages: 1,
		RequiredAttrs: []string{AttrBrand, AttrModel},
		Categories: []CategoryRule{
			{Keywords: []string{"打火机油", "专用油", "133ml"}, Code: "demo-taobao-fuel", Path: "烟具配件/打火机油"},
			{Keywords: []string{"火石", "棉芯", "配件"}, Code: "demo-taobao-parts", Path: "烟具配件/火石棉芯"},
			{Keywords: []string{"打火机", "zippo"}, Code: "demo-taobao-lighter", Path: "烟具/打火机"},
		},
	},
	"pinduoduo": {
		Platform: "pinduoduo", TitleMax: 60, MinImages: 3,
		RequiredAttrs: []string{AttrBrand, AttrModel},
		Categories: []CategoryRule{
			{Keywords: []string{"打火机油", "专用油", "133ml"}, Code: "demo-pdd-fuel", Path: "男士配饰/打火机油"},
			{Keywords: []string{"火石", "棉芯", "配件"}, Code: "demo-pdd-parts", Path: "男士配饰/烟具配件"},
			{Keywords: []string{"打火机", "zippo"}, Code: "demo-pdd-lighter", Path: "男士配饰/打火机"},
		},
	},
	"douyin": {
		Platform: "douyin", TitleMax: 30, MinImages: 2,
		RequiredAttrs: []string{AttrBrand, AttrModel, "材质"},
		Categories: []CategoryRule{
			{Keywords: []string{"打火机油", "专用油", "133ml"}, Code: "demo-douyin-fuel", Path: "烟具/打火机油"},
			{Keywords: []string{"火石", "棉芯", "配件"}, Code: "demo-douyin-parts", Path: "烟具/配件"},
			{Keywords: []string{"打火机", "zippo"}, Code: "demo-douyin-lighter", Path: "烟具/打火机"},
		},
	},
}

// Platforms returns the supported platform codes in a stable order.
func Platforms() []string { return []string{"taobao", "pinduoduo", "douyin"} }

// RulesFor returns the rules for a platform code.
func RulesFor(platform string) (TargetRules, bool) {
	r, ok := targetRules[platform]
	return r, ok
}

// categoryFor picks the first rule whose keyword appears in the text.
func (r TargetRules) categoryFor(text string) *CategoryRef {
	text = strings.ToLower(text)
	for _, rule := range r.Categories {
		for _, kw := range rule.Keywords {
			if strings.Contains(text, strings.ToLower(kw)) {
				return &CategoryRef{Code: rule.Code, Path: rule.Path}
			}
		}
	}
	return nil
}

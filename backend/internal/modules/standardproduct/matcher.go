package standardproduct

import (
	"math"
	"strings"
	"unicode"
)

// Scoring weights (sum 100) and decision thresholds. The matcher is the
// deterministic rule layer; AI semantic / image recognition can later add a
// signal without changing the link states or API.
const (
	weightCode  = 50
	weightBrand = 20
	weightTitle = 20
	weightAttrs = 10

	// AutoThreshold links automatically; ReviewThreshold sends to human review.
	AutoThreshold   = 80
	ReviewThreshold = 35

	// conflictCap keeps conflicting-brand pairs below the review threshold.
	conflictCap = ReviewThreshold - 1
)

// Signals explains how a confidence score was built (stored on the link).
type Signals struct {
	Code          int  `json:"code"`
	Brand         int  `json:"brand"`
	Title         int  `json:"title"`
	Attrs         int  `json:"attrs"`
	BrandConflict bool `json:"brandConflict,omitempty"`
}

// Score compares a platform product with a standard product, returning 0..100.
func Score(p, s Normalized) (int, Signals) {
	var sig Signals
	if codesIntersect(p.Codes, s.Codes) {
		sig.Code = weightCode
	}
	switch {
	case p.Brand == "" || s.Brand == "":
		// brand unknown on one side: neither evidence nor conflict
	case normalizeCode(p.Brand) == normalizeCode(s.Brand):
		sig.Brand = weightBrand
	default:
		sig.BrandConflict = true
	}
	sig.Title = int(math.Round(tokenJaccard(p.Title, s.Title) * weightTitle))
	sig.Attrs = attrsScore(p.Attrs, s.Attrs)
	total := sig.Code + sig.Brand + sig.Title + sig.Attrs
	if sig.BrandConflict && total > conflictCap {
		total = conflictCap
	}
	if total > 100 {
		total = 100
	}
	return total, sig
}

// Decide maps a score to a link state; ok=false means no usable candidate.
func Decide(score int) (status string, ok bool) {
	switch {
	case score >= AutoThreshold:
		return LinkAutoMatched, true
	case score >= ReviewThreshold:
		return LinkPendingReview, true
	default:
		return "", false
	}
}

func codesIntersect(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

func attrsScore(a, b map[string]string) int {
	shared, equal := 0, 0
	for k, av := range a {
		bv, ok := b[k]
		if !ok {
			continue
		}
		shared++
		if strings.EqualFold(strings.TrimSpace(av), strings.TrimSpace(bv)) {
			equal++
		}
	}
	if shared == 0 {
		return 0
	}
	return int(math.Round(float64(equal) / float64(shared) * weightAttrs))
}

// tokenize splits into lowercase alphanumeric words and single Han characters.
func tokenize(text string) map[string]struct{} {
	tokens := map[string]struct{}{}
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			tokens[word.String()] = struct{}{}
			word.Reset()
		}
	}
	for _, r := range strings.ToLower(text) {
		switch {
		case unicode.Is(unicode.Han, r):
			flush()
			tokens[string(r)] = struct{}{}
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			word.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	return tokens
}

func tokenJaccard(a, b string) float64 {
	ta, tb := tokenize(a), tokenize(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter := 0
	for t := range ta {
		if _, ok := tb[t]; ok {
			inter++
		}
	}
	union := len(ta) + len(tb) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

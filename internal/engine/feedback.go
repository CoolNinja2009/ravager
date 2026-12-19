package engine

// The why codes of the exclusion list (DESIGN.md sections 7 and 9.5).
const (
	// WhyExcluded: the path is on the exclusion list (keep-always), or inside a path on it.
	WhyExcluded = "excluded"
	// WhyContainsExcluded: a path on the exclusion list is inside the path. The move of the path would take it.
	WhyContainsExcluded = "contains_excluded"
)

// excludedWhy gives the why code of a path that the exclusion list stops, or an empty text.
func (r *run) excludedWhy(path string) string {
	b := r.e.Feedback
	if b == nil {
		return ""
	}
	if _, ok := b.Excluded(path); ok {
		return WhyExcluded
	}
	if _, ok := b.ContainsExcluded(path); ok {
		return WhyContainsExcluded
	}
	return ""
}

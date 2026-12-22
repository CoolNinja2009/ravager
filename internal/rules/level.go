package rules

import "fmt"

// Levels are the clean levels, from the least to the most. A scan with a level gives the items of that level
// and of the levels before it (DESIGN.md section 6, "Level").
var Levels = []string{"surface", "mid", "deep", "extreme", "all"}

// LevelRank gives the place of a level in Levels, or -1 for a name that is not a level.
func LevelRank(level string) int {
	for i, l := range Levels {
		if l == level {
			return i
		}
	}
	return -1
}

// DefaultLevel is the level of a category when a rule or a detector has no key level.
func DefaultLevel(category string) string {
	switch category {
	case "shader", "appcache":
		return "surface"
	case "pkgcache", "leftover":
		return "mid"
	case "build":
		return "deep"
	case "ai", "orphan", "stale":
		return "extreme"
	}
	return "all"
}

// LevelOf gives the level of a key value and a category: the key when it is set, else the default.
func LevelOf(key, category string) string {
	if key != "" {
		return key
	}
	return DefaultLevel(category)
}

// EffectiveLevel is the level of the rule.
func (r *Rule) EffectiveLevel() string { return LevelOf(r.Level, r.Category) }

// EffectiveLevel is the level of the detector.
func (d *Project) EffectiveLevel() string { return LevelOf(d.Level, d.Category) }

func checkLevel(level string) error {
	if level != "" && LevelRank(level) < 0 {
		return fmt.Errorf("unknown level %q (use surface, mid, deep, extreme or all)", level)
	}
	return nil
}

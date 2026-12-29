// Package rank gives the scores and the text of a candidate. Version 1 of this package has the fixed table of
// DESIGN.md section 9 only: there are no models yet. The Models constant tells this.
package rank

import (
	"fmt"
	"math"
	"strings"
)

// Models is the value of the field "models" when no model is loaded (the fixed table).
const Models = "none"

// Scores gives score_safe and score_want from the fixed table. A safe item has 0.95 and a review item has
// 0.5. The score_want rises with the size (1 GiB gives the full size part) and with the age (180 days gives
// the full age part). Both scores are rounded to two places.
func Scores(group string, size int64, ageDays int) (safe, want float64) {
	safe = 0.5
	if group == "safe" {
		safe = 0.95
	}
	sizePart := math.Min(1, math.Log10(float64(size)/(1<<20)+1)/math.Log10(1025))
	if size <= 0 {
		sizePart = 0
	}
	agePart := math.Min(1, math.Max(0, float64(ageDays))/180)
	want = 0.1 + 0.5*sizePart + 0.4*agePart
	return round2(safe), round2(math.Min(1, want))
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// Text writes the sentences for a person.
func Text(category, app, group string, reasons []string, ageDays int) string {
	var b strings.Builder
	switch category {
	case "shader":
		fmt.Fprintf(&b, "Shader cache of %s. Made again when necessary.", app)
	case "pkgcache":
		fmt.Fprintf(&b, "Package cache of %s. Downloaded again when necessary.", app)
	case "appcache":
		fmt.Fprintf(&b, "Cache of %s. The app makes it again when necessary.", app)
	case "build":
		fmt.Fprintf(&b, "Build output of a %s project. Made again by the next build.", app)
	case "leftover":
		fmt.Fprintf(&b, "Files that %s left. Nothing needs them.", app)
	default:
		fmt.Fprintf(&b, "Data of %s.", app)
	}
	b.WriteString(" Last used " + Ago(ageDays) + ".")
	for _, r := range reasons {
		switch r {
		case "git_tracked":
			b.WriteString(" Git tracks files in this folder.")
		case "git_unknown":
			b.WriteString(" Git is not available, so it is not known if git tracks files here.")
		case "project_active":
			b.WriteString(" A source file of the project changed in the last 14 days.")
		case "mount_inside":
			b.WriteString(" Another file system is mounted inside this folder, so clean keeps it.")
		case "model_doubt":
			b.WriteString(" The models doubt that this is safe to remove, so look at it first.")
		}
	}
	if group == "review" && len(reasons) > 0 && reasons[0] == "rule" {
		b.WriteString(" Look at it before you clean it.")
	}
	return b.String()
}

// Ago writes an age in days as a short text.
func Ago(days int) string {
	switch {
	case days < 1:
		return "today"
	case days == 1:
		return "1 day ago"
	case days < 60:
		return fmt.Sprintf("%d days ago", days)
	case days < 730:
		return fmt.Sprintf("%d months ago", days/30)
	}
	return fmt.Sprintf("%d years ago", days/365)
}

// Span writes a number of days as a time span: "3 days", "7 months", "2 years".
func Span(days int) string {
	switch {
	case days == 1:
		return "1 day"
	case days < 60:
		return fmt.Sprintf("%d days", days)
	case days < 730:
		return fmt.Sprintf("%d months", days/30)
	}
	return fmt.Sprintf("%d years", days/365)
}

// NetworkText is the text of a folder that only the name network found (category unknown).
func NetworkText(class, app string) string {
	what := map[string]string{"cache": "a cache", "build": "build output", "log": "logs", "temp": "temporary files"}[class]
	return fmt.Sprintf("The names in this folder of %s look like %s. No rule knows it, so look at it before you clean it.", app, what)
}

// OrphanText is the text of an orphan folder.
func OrphanText(name string, idleDays int) string {
	return fmt.Sprintf("No installed app has the name %s. Nobody used this folder for %s.", name, Span(idleDays))
}

// RemovedText is the text of an orphan folder of an app that the user removed now.
func RemovedText(name, app string) string {
	return fmt.Sprintf("You removed %s, and no installed app has the name %s.", app, name)
}

// StaleText is the text of a stale entry.
func StaleText(idleDays int) string {
	return fmt.Sprintf("Nobody used this for %s.", Span(idleDays))
}

// EmptyText is the text of an empty folder.
func EmptyText() string { return "This folder has no file, and the folders in it have no file." }

// ShortcutText is the text of a broken shortcut.
func ShortcutText(target string) string {
	return fmt.Sprintf("The target of this shortcut is gone: %s.", target)
}

// InstallerText is the text of an old installer.
func InstallerText(app string) string {
	return fmt.Sprintf("The installer of %s, which is installed.", app)
}

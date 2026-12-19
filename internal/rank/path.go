package rank

import (
	"strings"

	"ravager/internal/env"
)

// PathSegments gives the names of a path as the name network sees them (DESIGN.md section 9.1). A path in the
// home folder starts with the name "~", so the name of the user is never an input. On Windows the first name
// of a path outside the home folder is the volume (for example "C:"). The training tools (train/) read the
// paths in this form from the label tool (tools/namedump).
func PathSegments(st env.Style, home, path string) []string {
	path = st.Short(path)
	if home != "" && st.Within(path, home) {
		rest := st.Segments(path)[len(st.Segments(home)):]
		return append([]string{"~"}, rest...)
	}
	segs := st.Segments(path)
	if vol := st.Volume(path); vol != "" {
		segs = append([]string{strings.TrimRight(vol, `\/`)}, segs...)
	}
	return segs
}

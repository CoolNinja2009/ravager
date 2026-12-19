package out

// FeedbackLine is the output line of "ravager feedback keep|clean|keep-always|forget" with --json. The fields
// rule, app, category and group are empty texts when Ravager does not know them.
type FeedbackLine struct {
	Head
	Decision string `json:"decision"`
	Path     string `json:"path"`
	Rule     string `json:"rule"`
	App      string `json:"app"`
	Category string `json:"category"`
	Group    string `json:"group"`
}

// ExcludeLine is one line of "ravager feedback list --json": a path on the exclusion list.
type ExcludeLine struct {
	Head
	Path string `json:"path"`
	Time string `json:"time"`
}

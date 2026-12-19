package apps

import (
	"path"
	"strings"
)

// Desktop holds the keys of a .desktop file that Ravager reads.
type Desktop struct {
	Name    string
	Exec    string
	TryExec string
}

// ParseDesktop reads the keys Name, Exec and TryExec of the group [Desktop Entry]. The first value of a key
// counts. A key with a language (Name[de]) is not read. Bad data gives empty values.
func ParseDesktop(data []byte) Desktop {
	var d Desktop
	in := false
	seen := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '[' {
			if seen && in {
				break // the next group: the entry is complete
			}
			in = line == "[Desktop Entry]"
			seen = seen || in
			continue
		}
		if !in {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "Name":
			if d.Name == "" {
				d.Name = v
			}
		case "Exec":
			if d.Exec == "" {
				d.Exec = v
			}
		case "TryExec":
			if d.TryExec == "" {
				d.TryExec = v
			}
		}
	}
	return d
}

// shells are programs whose option -c has a command text.
var shells = map[string]bool{"sh": true, "bash": true, "dash": true, "zsh": true, "ksh": true, "fish": true}

// ExecPrograms gives the program names of an Exec value: the base name of the first program word, with no
// folder and no field code (%U and so on). It handles "env VAR=x program", a shell with -c, "flatpak run" and
// quotes. When it is not sure, it gives more names, because a wrong name in the evidence only protects more.
func ExecPrograms(exec string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(w string) {
		w = baseWord(w)
		if w != "" && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	execPrograms(exec, 0, add)
	return out
}

// baseWord gives the base name of a program word. A word with a field code inside gives the text before it.
func baseWord(w string) string {
	w = strings.TrimSpace(w)
	if i := strings.Index(w, "%"); i >= 0 {
		w = w[:i]
	}
	w = strings.TrimRight(w, "/")
	if i := strings.LastIndex(w, "/"); i >= 0 {
		w = w[i+1:]
	}
	return strings.TrimSpace(w)
}

// isFieldCode tells if a word is a field code such as %U or %f.
func isFieldCode(w string) bool { return len(w) == 2 && w[0] == '%' }

// isAssign tells if a word has the form NAME=value.
func isAssign(w string) bool {
	i := strings.IndexByte(w, '=')
	if i <= 0 {
		return false
	}
	for j := 0; j < i; j++ {
		c := w[j]
		if !(c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || j > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

const maxExecDepth = 3

func execPrograms(exec string, depth int, add func(string)) {
	words, ok := splitWords(exec)
	var rest []string
	for _, w := range words {
		if !isFieldCode(w) && w != "" {
			rest = append(rest, w)
		}
	}
	if !ok || depth >= maxExecDepth {
		// Not sure: each word that is not an option or an assignment can be the program.
		for _, w := range rest {
			if !strings.HasPrefix(w, "-") && !isAssign(w) {
				add(w)
			}
		}
		return
	}
	for i := 0; i < len(rest); i++ {
		w := rest[i]
		if isAssign(w) {
			continue
		}
		b := baseWord(w)
		switch {
		case b == "env":
			// env [OPTION]... [NAME=value]... program: an option can have an argument, so the word after an
			// option is a name too.
			for j := i + 1; j < len(rest); j++ {
				x := rest[j]
				switch {
				case isAssign(x):
				case strings.HasPrefix(x, "-"):
					if j+1 < len(rest) && !isAssign(rest[j+1]) && !strings.HasPrefix(rest[j+1], "-") {
						add(rest[j+1])
						j++ // the program follows this word
					}
				default:
					add(x)
					return
				}
			}
			return
		case shells[b]:
			for j := i + 1; j+1 < len(rest); j++ {
				if rest[j] == "-c" || (strings.HasPrefix(rest[j], "-") && strings.HasSuffix(rest[j], "c") && !strings.HasPrefix(rest[j], "--")) {
					execPrograms(rest[j+1], depth+1, add)
					return
				}
			}
			for _, x := range rest[i+1:] {
				if !strings.HasPrefix(x, "-") {
					add(x) // a script file
					return
				}
			}
			add(w)
			return
		case b == "flatpak":
			add(w)
			for j := i + 1; j < len(rest); j++ {
				if rest[j] == "run" {
					for _, x := range rest[j+1:] {
						if !strings.HasPrefix(x, "-") {
							add(x) // the app id
							return
						}
					}
				}
			}
			return
		}
		add(w)
		return
	}
}

// splitWords splits a command text in words. A double quote or a single quote groups words. The backslash in
// double quotes escapes the next character. ok is false when a quote does not end.
func splitWords(s string) (words []string, ok bool) {
	var cur strings.Builder
	has := false
	quote := byte(0)
	flush := func() {
		if has {
			words = append(words, cur.String())
		}
		cur.Reset()
		has = false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			switch {
			case c == quote:
				quote = 0
			case c == '\\' && quote == '"' && i+1 < len(s):
				i++
				cur.WriteByte(s[i])
			default:
				cur.WriteByte(c)
			}
		case c == '"' || c == '\'':
			quote, has = c, true
		case c == ' ' || c == '\t':
			flush()
		case c == '\\' && i+1 < len(s):
			i++
			cur.WriteByte(s[i])
			has = true
		default:
			cur.WriteByte(c)
			has = true
		}
	}
	if quote != 0 {
		// Keep the words that we have, and the open word without its quote: more words are safe.
		flush()
		return words, false
	}
	flush()
	return words, true
}

// trimAppImage removes the extension .AppImage (any case) from a program name.
func trimAppImage(n string) string {
	if len(n) > 9 && strings.EqualFold(path.Ext(n), ".AppImage") {
		return n[:len(n)-9]
	}
	return n
}

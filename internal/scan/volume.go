package scan

import "path/filepath"

func volume(p string) string { return filepath.VolumeName(p) }

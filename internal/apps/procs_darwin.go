//go:build darwin

package apps

import "golang.org/x/sys/unix"

// Running returns the names of the processes that run now. The list is from the sysctl kern.proc.all. Each
// process gives its short name p_comm and, when the system allows it, the program path from kern.procargs2
// (the base name, and the name X of each X.app folder in the path). It returns nil when the system gives no
// list.
func Running() []string {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for i := range procs {
		p := &procs[i].Proc
		execPath := ""
		if raw, err := unix.SysctlRaw("kern.procargs2", int(p.P_pid)); err == nil {
			execPath, _ = ParseProcArgs2(raw)
		}
		for _, n := range DarwinProcNames(CString(p.P_comm[:]), execPath) {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

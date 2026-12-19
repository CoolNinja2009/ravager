package rules

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"ravager/internal/env"
)

// The systems that a rule can name, in the order of the checks.
var systems = []env.OS{env.Windows, env.Darwin, env.Linux}

// systemKeys are the keys of a map of systems. "unix" means darwin and linux.
var systemKeys = []string{"windows", "darwin", "linux", "unix"}

// PerSystem is a value that a rule can give for all systems (a plain value) or for each system (a map). The
// keys of the map are windows, darwin, linux and unix. A system never gets a value from two keys.
type PerSystem[T any] struct {
	// Plain is the plain form. It is valid only when HasPlain is true.
	Plain    T
	HasPlain bool
	// Keys is the map form. Its keys are in systemKeys.
	Keys map[string]T
}

// UnmarshalYAML reads a plain value or a map of systems.
func (p *PerSystem[T]) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		var v T
		if err := n.Decode(&v); err != nil {
			return err
		}
		p.Plain, p.HasPlain = v, true
		return nil
	}
	var m map[string]T
	if err := n.Decode(&m); err != nil {
		return err
	}
	for k := range m {
		if !oneOf(k, systemKeys) {
			return fmt.Errorf("line %d: %q is not a system (use %s)", n.Line, k, strings.Join(systemKeys, ", "))
		}
	}
	p.Keys = m
	return nil
}

// IsSet is true when the rule gave the value in any form.
func (p PerSystem[T]) IsSet() bool { return p.HasPlain || len(p.Keys) > 0 }

// Conflict returns an error when one system gets values from two keys.
func (p PerSystem[T]) Conflict() error {
	if _, ok := p.Keys["unix"]; !ok {
		return nil
	}
	for _, k := range []string{"darwin", "linux"} {
		if _, ok := p.Keys[k]; ok {
			return fmt.Errorf("the keys unix and %s name the system %s twice", k, k)
		}
	}
	return nil
}

// ForSystem returns the value of the map form for a system. ok is false when the map has no key for it.
func (p PerSystem[T]) ForSystem(os env.OS) (v T, ok bool) {
	if v, ok = p.Keys[string(os)]; ok {
		return v, true
	}
	if os == env.Darwin || os == env.Linux {
		v, ok = p.Keys["unix"]
	}
	return v, ok
}

// pathsFor gives the raw paths of a rule for a system. The plain form is a list of the system that loads the
// file (host). The embedded pack never has the plain form.
func (r *Rule) pathsFor(os, host env.OS) []string {
	if r.PathSpec.HasPlain {
		if os == host {
			return r.PathSpec.Plain
		}
		return nil
	}
	v, _ := r.PathSpec.ForSystem(os)
	return v
}

// runningFor gives the process names of a rule for a system. A plain list is for all systems.
func (r *Rule) runningFor(os env.OS) []string {
	if r.RunningSpec.HasPlain {
		return r.RunningSpec.Plain
	}
	v, _ := r.RunningSpec.ForSystem(os)
	return v
}

// sourceFor gives the source of a rule for a system. A plain text is for all systems.
func (r *Rule) sourceFor(os env.OS) string {
	if r.SourceSpec.HasPlain {
		return r.SourceSpec.Plain
	}
	v, _ := r.SourceSpec.ForSystem(os)
	return v
}

// ruleSystems lists the systems that have at least one path, in the order of the checks.
func (r *Rule) ruleSystems(host env.OS) []env.OS {
	var out []env.OS
	for _, os := range systems {
		if len(r.pathsFor(os, host)) > 0 {
			out = append(out, os)
		}
	}
	return out
}

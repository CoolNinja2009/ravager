package main

import (
	"context"
	"fmt"
	"io"

	"ravager/internal/env"
	"ravager/internal/feedback"
	"ravager/internal/out"
	"ravager/internal/rules"
)

// loadBook reads the feedback file for scan and explain. A file that cannot be read gives a warning and an
// empty book.
func loadBook(e env.Env, stderr io.Writer) *feedback.Book {
	b, err := feedback.LoadFile(e)
	if err != nil {
		fmt.Fprintf(stderr, "warning: %v. The feedback of the user is not used.\n", err)
		return nil
	}
	return b
}

// cmdFeedback records a decision of the user, or lists the exclusion list.
//
//	feedback keep|clean|keep-always|forget <path> [--json]
//	feedback list [--json]
func cmdFeedback(ctx context.Context, a args, e env.Env, p *rules.Pack, stdout, stderr io.Writer) int {
	if len(a.paths) == 0 {
		fmt.Fprintln(stderr, "ravager feedback: give keep, clean, keep-always, forget or list")
		return exitUsage
	}
	action, rest := a.paths[0], a.paths[1:]
	if action == "list" {
		if len(rest) != 0 {
			fmt.Fprintln(stderr, "ravager feedback: list takes no path")
			return exitUsage
		}
		return feedbackList(a, e, stdout, stderr)
	}
	if !feedback.ValidDecision(action) {
		fmt.Fprintf(stderr, "ravager feedback: %q is not keep, clean, keep-always, forget or list\n", action)
		return exitUsage
	}
	if len(rest) != 1 {
		fmt.Fprintf(stderr, "ravager feedback %s: give one path\n", action)
		return exitUsage
	}
	path, err := absPath(rest[0])
	if err != nil {
		fmt.Fprintf(stderr, "ravager feedback: %v\n", err)
		return exitUsage
	}
	book, err := feedback.LoadFile(e)
	if err != nil {
		fmt.Fprintf(stderr, "ravager feedback: %v\n", err)
		return exitFailure
	}
	line := feedback.Line{Decision: action, Path: path}
	switch action {
	case feedback.Forget:
		if !book.Listed(path) {
			if inner, ok := book.Excluded(path); ok {
				fmt.Fprintf(stderr, "ravager feedback: %s is not on the exclusion list. It is inside %s: forget that path.\n", path, inner)
			} else {
				fmt.Fprintf(stderr, "ravager feedback: %s is not on the exclusion list. Nothing was written.\n", path)
			}
			return exitUsage
		}
	default:
		line.Rule, line.App, line.Category, line.Group = describe(ctx, e, p, book, path)
	}
	if err := feedback.Append(e, line); err != nil {
		fmt.Fprintf(stderr, "ravager feedback: %v\n", err)
		return exitFailure
	}
	if a.json {
		j := out.NewJSON(stdout, nil)
		j.Line(out.FeedbackLine{Head: out.NewHead("feedback"), Decision: line.Decision, Path: line.Path, Rule: line.Rule,
			App: line.App, Category: line.Category, Group: line.Group})
		if j.Err() != nil {
			fmt.Fprintf(stderr, "ravager feedback: cannot write the output: %v\n", j.Err())
			return exitFailure
		}
		return exitOK
	}
	more := ""
	if line.Rule != "" {
		more = " (rule " + line.Rule + ")"
	}
	fmt.Fprintf(stdout, "Recorded %s: %s%s\n", line.Decision, line.Path, more)
	return exitOK
}

// describe gives the rule, app, category and group of a path for the line of a decision. A candidate gives them
// through explain. Else the rule that names the path gives them (the folder can be gone after a clean, or it can
// be on the exclusion list now). Else they are empty.
func describe(ctx context.Context, e env.Env, p *rules.Pack, book *feedback.Book, path string) (rule, app, category, group string) {
	eng := newEngine(e, p, out.Discard{})
	eng.Feedback = book
	if ex := eng.Explain(ctx, path); ex.Candidate && ex.Item != nil {
		return ex.Item.Rule, ex.Item.App, ex.Item.Category, ex.Item.Group
	}
	if r := p.Find(path); r != nil {
		return r.ID, r.App, r.Category, r.Group
	}
	return "", "", "", ""
}

// feedbackList writes the exclusion list.
func feedbackList(a args, e env.Env, stdout, stderr io.Writer) int {
	book, err := feedback.LoadFile(e)
	if err != nil {
		fmt.Fprintf(stderr, "ravager feedback: %v\n", err)
		return exitFailure
	}
	if book.Bad > 0 {
		fmt.Fprintf(stderr, "warning: %d lines of %s are not valid and are ignored\n", book.Bad, feedback.FileName)
	}
	list := book.Exclusions()
	if a.json {
		j := out.NewJSON(stdout, nil)
		for _, l := range list {
			j.Line(out.ExcludeLine{Head: out.NewHead("exclude"), Path: l.Path, Time: l.Time})
		}
		if j.Err() != nil {
			fmt.Fprintf(stderr, "ravager feedback: cannot write the output: %v\n", j.Err())
			return exitFailure
		}
		return exitOK
	}
	if len(list) == 0 {
		fmt.Fprintln(stdout, "The exclusion list is empty.")
		return exitOK
	}
	for _, l := range list {
		fmt.Fprintln(stdout, l.Path)
	}
	return exitOK
}

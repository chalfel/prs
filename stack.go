package main

import (
	"fmt"
	"strings"
)

type stackRow struct {
	pr     pull
	prefix string
	hint   string
}

// A base branch belongs to the current repository. A fork's head with the
// same name cannot be the parent. Multiple local candidates are ambiguous.
func stackRows(items []pull, filter string) []stackRow {
	heads := make(map[string]int)
	for _, p := range items {
		if p.IsCrossRepository || p.HeadRefName == "" {
			continue
		}
		if _, ok := heads[p.HeadRefName]; ok {
			heads[p.HeadRefName] = 0
		} else {
			heads[p.HeadRefName] = p.Number
		}
	}
	parent := make(map[int]int)
	byID := make(map[int]pull)
	for _, p := range items {
		byID[p.Number] = p
		if id := heads[p.BaseRefName]; id != 0 && id != p.Number {
			parent[p.Number] = id
		}
	}

	// Drop only the circular edges. A descendant may still have a clear base.
	for _, p := range items {
		seen := map[int]bool{}
		for id := p.Number; id != 0; id = parent[id] {
			if seen[id] {
				for parent[id] != 0 {
					next := parent[id]
					delete(parent, id)
					id = next
				}
				break
			}
			seen[id] = true
		}
	}
	children := make(map[int][]int)
	for _, p := range items {
		if id := parent[p.Number]; id != 0 {
			children[id] = append(children[id], p.Number)
		}
	}
	var out []stackRow
	var visit func(int, string, string)
	visit = func(id int, indent, edge string) {
		hint := ""
		if parent[id] != 0 {
			hint = fmt.Sprintf(" ← #%d", parent[id])
		} else if len(children[id]) > 0 {
			hint = " · stack"
		}
		out = append(out, stackRow{byID[id], indent + edge, hint})
		if edge == "├─ " {
			indent += "│  "
		} else if edge != "" {
			indent += "   "
		}
		for i, child := range children[id] {
			branch := "├─ "
			if i == len(children[id])-1 {
				branch = "└─ "
			}
			visit(child, indent, branch)
		}
	}
	// Rank each group by its newest member, keeping independent PRs in order.
	emitted := make(map[int]bool)
	for _, p := range items {
		if filter != "" && filter != "all" && fmt.Sprint(p.Number) != filter {
			continue
		}
		id := p.Number
		for parent[id] != 0 {
			id = parent[id]
		}
		if emitted[id] || (filter == "all" && len(children[id]) == 0) {
			continue
		}
		emitted[id] = true
		visit(id, "", "")
	}
	return out
}

func rows(items []stackRow, keys bool) string {
	var b strings.Builder
	for _, row := range items {
		p := row.pr
		if keys {
			fmt.Fprintf(&b, "%d\t%s\t", p.Number, p.snapshot())
		}
		draft := ""
		if p.IsDraft {
			draft = "[draft] "
		}
		fmt.Fprintf(&b, "%s#%d%s  %s%s  ·  @%s  → %s  ·  +%d −%d\n", row.prefix, p.Number, row.hint, draft, line(p.Title), line(p.Author.Login), line(p.BaseRefName), p.Additions, p.Deletions)
	}
	return b.String()
}

package main

import (
	"strings"
	"testing"
)

func TestStacks(t *testing.T) {
	pulls := []pull{
		{Number: 5, BaseRefName: "api", HeadRefName: "docs"},
		{Number: 4, BaseRefName: "main", HeadRefName: "other"},
		{Number: 3, BaseRefName: "api", HeadRefName: "web"},
		{Number: 2, BaseRefName: "storage", HeadRefName: "api"},
		{Number: 1, BaseRefName: "main", HeadRefName: "storage"},
	}
	for filter, want := range map[string]string{"": "12534", "all": "1253", "5": "1253", "2": "1253", "1": "1253", "4": "4", "6": ""} {
		var ids string
		for _, r := range stackRows(pulls, filter) {
			ids += string(rune('0' + r.pr.Number))
		}
		if ids != want {
			t.Errorf("filter %q got %s want %s", filter, ids, want)
		}
	}
	tree := rows(stackRows(pulls, ""), true)
	for _, s := range []string{"1\t#1 · stack", "2\t└─ #2 ← #1", "5\t   ├─ #5 ← #2", "3\t   └─ #3 ← #2"} {
		if !strings.Contains(tree, s) {
			t.Errorf("missing %q in %q", s, tree)
		}
	}
}
func TestUncertainBases(t *testing.T) {
	cases := [][]pull{
		{{Number: 1, HeadRefName: "fix", IsCrossRepository: true}, {Number: 2, BaseRefName: "fix"}},
		{{Number: 1, HeadRefName: "fix"}, {Number: 2, HeadRefName: "fix"}, {Number: 3, BaseRefName: "fix"}},
		{{Number: 1, HeadRefName: "a", BaseRefName: "b"}, {Number: 2, HeadRefName: "b", BaseRefName: "a"}},
	}
	for _, ps := range cases {
		if len(stackRows(ps, "all")) != 0 || len(stackRows(ps, "")) != len(ps) {
			t.Errorf("incorrect links: %+v", ps)
		}
	}
}

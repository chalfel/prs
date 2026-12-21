package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApproval(t *testing.T) {
	for _, tc := range []struct {
		name, input, want string
		submit            bool
	}{
		{"approve", "y\n", "Approved #8", true},
		{"cancel", "\n", "Canceled", false},
		{"eof", "y", "Canceled", false},
		{"stale", "y\n", "changed since listing", false},
		{"push", "y\n", "PR changed", false},
		{"retarget", "y\n", "PR changed", false},
		{"self", "y\n", "own PR", false},
		{"draft", "y\n", "non-draft", false},
		{"closed", "y\n", "non-draft", false},
		{"mismatch", "y\n", "could not verify", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := t.TempDir()
			t.Setenv("PATH", d)
			t.Setenv("D", d)
			t.Setenv("MODE", tc.name)
			mock := `#!/bin/sh
case "$*" in
 *mutation*)
  echo "$*" > "$D/post"
  sha=abc
  if [ "$MODE" = mismatch ]; then sha=xyz; fi
  echo '{"data":{"addPullRequestReview":{"pullRequestReview":{"state":"APPROVED","commit":{"oid":"'"$sha"'"}}}}}'
  exit ;;
esac
head=abc; base=main; self=false; draft=false; state=OPEN
case "$MODE" in
 push) if [ -f "$D/get" ]; then head=new; fi ;;
 retarget) if [ -f "$D/get" ]; then base=other; fi ;;
 self) self=true ;;
 draft) draft=true ;;
 closed) state=CLOSED ;;
esac
echo get > "$D/get"
echo '{"data":{"viewer":{"login":"dev"},"repository":{"pullRequest":{"id":"PR_8","number":8,"headRefOid":"'"$head"'","baseRefOid":"def","baseRefName":"'"$base"'","state":"'"$state"'","viewerDidAuthor":'"$self"',"isDraft":'"$draft"'}}}}'
`
			if err := os.WriteFile(filepath.Join(d, "gh"), []byte(mock), 0755); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			expected := pull{ID: "PR_8", HeadRefOid: "abc", BaseRefOid: "def", BaseRefName: "main"}.snapshot()
			if tc.name == "stale" {
				expected = "old"
			}
			err := review("8", expected, strings.NewReader(tc.input), &out)
			if err != nil {
				out.WriteString(err.Error())
			}
			if !strings.Contains(out.String(), tc.want) {
				t.Errorf("got %q, want %q", out.String(), tc.want)
			}
			b, err := os.ReadFile(filepath.Join(d, "post"))
			if (err == nil) != tc.submit {
				t.Fatalf("unexpected submission state: %v", err)
			}
			if tc.submit {
				for _, s := range []string{"id=PR_8", "sha=abc", "event:APPROVE", "commitOID:$sha"} {
					if !strings.Contains(string(b), s) {
						t.Errorf("missing %q", s)
					}
				}
			}
		})
	}
}

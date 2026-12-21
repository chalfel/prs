package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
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
			gets := 0
			var post string
			serve(t, func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				if strings.Contains(string(b), "mutation") {
					post = string(b)
					sha := "abc"
					if tc.name == "mismatch" {
						sha = "xyz"
					}
					fmt.Fprintf(w, `{"data":{"addPullRequestReview":{"pullRequestReview":{"state":"APPROVED","commit":{"oid":%q}}}}}`, sha)
					return
				}
				gets++
				head, base, state := "abc", "main", "OPEN"
				if tc.name == "push" && gets > 1 {
					head = "new"
				}
				if tc.name == "retarget" && gets > 1 {
					base = "other"
				}
				if tc.name == "closed" {
					state = "CLOSED"
				}
				fmt.Fprintf(w, `{"data":{"viewer":{"login":"dev"},"repository":{"pullRequest":{"id":"PR_8","number":8,"headRefOid":%q,"baseRefOid":"def","baseRefName":%q,"state":%q,"viewerDidAuthor":%t,"isDraft":%t}}}}`,
					head, base, state, tc.name == "self", tc.name == "draft")
			})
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
			if (post != "") != tc.submit {
				t.Fatalf("unexpected submission: %q", post)
			}
			if tc.submit {
				for _, s := range []string{`"id":"PR_8"`, `"sha":"abc"`, "event:APPROVE", "commitOID:$sha"} {
					if !strings.Contains(post, s) {
						t.Errorf("missing %q", s)
					}
				}
			}
		})
	}
}

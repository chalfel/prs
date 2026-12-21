package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestPRNumbers(t *testing.T) {
	for _, s := range []string{"", "-1", "0", "01", "2;echo", "3 4", "--web"} {
		if number(s) {
			t.Errorf("accepted %q", s)
		}
	}
	if !number("123") {
		t.Fatal("rejected valid PR")
	}
}

func TestPickerRows(t *testing.T) {
	p := pull{Number: 12, Title: "Fix\nissue\t\x1b[31m", IsDraft: true, BaseRefName: "main", Additions: 2}
	p.Author.Login = "sam"
	got := rows(stackRows([]pull{p}, ""), true)
	if got != "12\t"+p.snapshot()+"\t#12  [draft] Fix issue [31m  ·  @sam  → main  ·  +2 −0\n" {
		t.Fatal(got)
	}
}

func TestArtifactSources(t *testing.T) {
	serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/example/test/pulls/12/artifacts":
			fmt.Fprint(w, `[{"number":2,"type":"generic","name":"Overview","body":"hello","commit_oid":"abc"},{"number":3,"type":"embedded_html","body":"<script>"}]`)
		case "/repos/example/test/actions/runs":
			if r.URL.Query().Get("head_sha") != "abc" {
				t.Errorf("wrong commit: %s", r.URL)
			}
			fmt.Fprint(w, `{"workflow_runs":[{"id":13}]}`)
		case "/repos/example/test/actions/runs/13/artifacts":
			if r.URL.Query().Get("page") == "2" {
				fmt.Fprint(w, `{"artifacts":[{"name":"logs","id":22,"expired":true}]}`)
				return
			}
			w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?page=2>; rel="next"`, r.Host, r.URL.Path))
			fmt.Fprint(w, `{"artifacts":[{"name":"build","id":42}]}`)
		default:
			http.NotFound(w, r)
		}
	})
	p := pull{Number: 12, HeadRefOid: "abc", URL: "https://github.com/example/test/pull/12"}
	docs := documents(p)
	if !strings.Contains(docs, "hello") || !strings.Contains(docs, p.URL+"/artifacts/2") || strings.Contains(docs, "<script>") {
		t.Fatal(docs)
	}
	files := actions(p)
	if !strings.Contains(files, "https://github.com/example/test/actions/runs/13/artifacts/42") || !strings.Contains(files, "logs (expired)") {
		t.Fatal(files)
	}
}

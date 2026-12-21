package main

import (
	"os"
	"path/filepath"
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
	d := t.TempDir()
	script := `#!/bin/sh
case "$1" in
 pr-artifact) echo '[{"number":2,"type":"generic","name":"Overview","body":"hello"},{"number":3,"type":"embedded_html","body":"<script>"}]' ;;
 run) echo '[{"databaseId":13}]' ;;
 api) echo '[{"artifacts":[{"name":"build","id":42}]},{"artifacts":[{"name":"logs","id":22,"expired":true}]}]' ;;
esac
`
	if err := os.WriteFile(filepath.Join(d, "gh"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", d)
	docs := documents("12")
	if !strings.Contains(docs, "hello") || strings.Contains(docs, "<script>") {
		t.Fatal(docs)
	}
	files := actions(pull{URL: "https://github.com/example/test/pull/12"})
	if !strings.Contains(files, "https://github.com/example/test/actions/runs/13/artifacts/42") || !strings.Contains(files, "logs (expired)") {
		t.Fatal(files)
	}
}

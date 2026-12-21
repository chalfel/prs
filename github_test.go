package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// serve points the client at a fake API for example/test.
func serve(t *testing.T, h http.HandlerFunc) *github {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("missing token for %s", r.URL)
		}
		h(w, r)
	}))
	g := &github{repository{"github.com", "example", "test"}, "secret", s.URL, s.URL + "/graphql", s.Client()}
	old := client
	client = func() (*github, error) { return g, nil }
	t.Cleanup(func() { client = old; s.Close() })
	return g
}

func TestParseRemote(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:a/b.git":              "github.com a b",
		"github-work:a/b":                     "github-work a b",
		"ssh://git@ssh.github.com:443/a/b":    "ssh.github.com a b",
		"https://user:pw@GitHub.com/a/b.git/": "github.com a b",
		"https://git.corp:8443/a/b":           "git.corp:8443 a b",
		"/srv/a/b":                            "",
		"file:///srv/a/b":                     "",
		"-oProxyCommand=x:a/b":                "",
		"https://github.com/a/b/c":            "",
		"https://github.com/a/..":             "",
		"https://github.com/a":                "",
	} {
		got := ""
		if r, ok := parseRemote(in); ok {
			got = r.host + " " + r.owner + " " + r.name
		}
		if got != want {
			t.Errorf("%s: got %q want %q", in, got, want)
		}
	}
}

func TestCurrentRepo(t *testing.T) {
	t.Setenv("GH_REPO", "")
	t.Setenv("GH_HOST", "")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Chdir(t.TempDir())
	git := func(args ...string) {
		t.Helper()
		if b, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %s", err, b)
		}
	}
	check := func(want repository) {
		t.Helper()
		if got, err := currentRepo(); err != nil || got != want {
			t.Fatalf("got %v %v, want %v", got, err, want)
		}
	}
	if _, err := currentRepo(); err == nil {
		t.Fatal("accepted a folder without a repository")
	}
	git("init", "-q")
	git("remote", "add", "lab", "https://gitlab.com/x/y")
	check(repository{"gitlab.com", "x", "y"})
	git("remote", "add", "origin", "git@github.com:fork/app.git")
	check(repository{"github.com", "fork", "app"})
	git("remote", "add", "upstream", "https://github.com/main/app")
	check(repository{"github.com", "main", "app"})
	git("config", "remote.origin.gh-resolved", "base")
	check(repository{"github.com", "fork", "app"}) // a saved choice beats upstream
	git("remote", "remove", "upstream")
	git("config", "remote.origin.gh-resolved", "other/app")
	check(repository{"github.com", "other", "app"})
	t.Setenv("GH_REPO", "git.corp/a/b")
	check(repository{"git.corp", "a", "b"})
	t.Setenv("GH_REPO", "a/b")
	check(repository{"github.com", "a", "b"})
}

func TestTokenSources(t *testing.T) {
	d := t.TempDir()
	t.Setenv("PATH", d)
	for _, name := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"} {
		t.Setenv(name, "")
	}
	script := func(name, body string) {
		if err := os.WriteFile(filepath.Join(d, name), []byte("#!/bin/sh\n"+body+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	check := func(host, want string) {
		t.Helper()
		if got, err := findToken(repository{host, "a", "b"}); got != want || (err == nil) != (want != "") {
			t.Errorf("%s: got %q %v, want %q", host, got, err, want)
		}
	}
	check("github.com", "")
	script("git", "echo username=x; echo password=stored")
	check("github.com", "stored")
	script("gh", "exit 1")
	check("github.com", "stored")
	script("gh", "echo fromgh")
	check("github.com", "fromgh")
	t.Setenv("GH_TOKEN", "env")
	check("github.com", "env")
	check("corp.ghe.com", "env")
	check("gitlab.com", "fromgh") // GH_TOKEN stays on GitHub's own hosts
}

func TestOpenPulls(t *testing.T) {
	calls := 0
	g := serve(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), `"after":"c`) != (calls > 1) {
			t.Errorf("wrong cursor in call %d: %s", calls, b)
		}
		fmt.Fprintf(w, `{"data":{"repository":{"pullRequests":{"nodes":[{"number":%d,"author":null}],"pageInfo":{"hasNextPage":true,"endCursor":"c%d"}}}}}`, calls, calls)
	})
	pulls, err := g.openPulls()
	if err != nil || len(pulls) != 2 || pulls[1].Number != 2 || calls != 2 {
		t.Fatal(pulls, err, calls)
	}
}

func TestAPIErrors(t *testing.T) {
	g := serve(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/graphql":
			fmt.Fprint(w, `{"data":{"repository":null},"errors":[{"message":"Not here"}]}`)
		case "/away":
			w.Header().Set("Link", `<https://evil.example/x>; rel="next"`)
			fmt.Fprint(w, `[]`)
		default:
			w.Header().Set("X-GitHub-SSO", "required; url=https://github.com/orgs/a/sso")
			w.WriteHeader(403)
			fmt.Fprint(w, `{"message":"SAML"}`)
		}
	})
	_, list := g.openPulls()
	_, away := getAll[[]int](g, g.rest+"/away")
	for want, err := range map[string]error{"Not here": list, "another host": away, "SAML (HTTP 403)\nAuthorize SSO: https://github.com/orgs/a/sso": g.get(g.rest+"/x", nil)} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

type repository struct{ host, owner, name string }

// github calls the API of the host that serves the current repository.
type github struct {
	repo          repository
	token         string
	rest, graphql string
	http          *http.Client
}

// client finds the repository and credentials once. Tests replace it.
var client = sync.OnceValues(func() (*github, error) {
	r, err := currentRepo()
	if err != nil {
		return nil, err
	}
	token, err := findToken(r)
	if err != nil {
		return nil, err
	}
	rest, graphql := endpoints(r.host)
	return &github{r, token, rest, graphql, &http.Client{Timeout: 2 * time.Minute}}, nil
})

func endpoints(host string) (rest, graphql string) {
	if host == "github.com" {
		return "https://api.github.com", "https://api.github.com/graphql"
	}
	if strings.HasSuffix(host, ".ghe.com") {
		return "https://api." + host, "https://api." + host + "/graphql"
	}
	return "https://" + host + "/api/v3", "https://" + host + "/api/graphql"
}

// cloud hosts share GH_TOKEN. It must never reach any other server.
func cloud(host string) bool { return host == "github.com" || strings.HasSuffix(host, ".ghe.com") }

func findToken(r repository) (string, error) {
	names := []string{"GH_TOKEN", "GITHUB_TOKEN"}
	if !cloud(r.host) {
		names = []string{"GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"}
	}
	for _, name := range names {
		if token := strings.TrimSpace(os.Getenv(name)); token != "" {
			return token, nil
		}
	}
	if b, err := exec.Command("gh", "auth", "token", "--hostname", r.host).Output(); err == nil {
		if token := strings.TrimSpace(string(b)); token != "" {
			return token, nil
		}
	}
	// Use a stored credential only. Never let git or its helper prompt.
	cmd := exec.Command("git", "credential", "fill")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "GCM_INTERACTIVE=never")
	cmd.Stdin = strings.NewReader(fmt.Sprintf("protocol=https\nhost=%s\npath=%s/%s.git\n\n", r.host, r.owner, r.name))
	if b, err := cmd.Output(); err == nil {
		for _, s := range strings.Split(string(b), "\n") {
			if token, ok := strings.CutPrefix(s, "password="); ok && token != "" {
				return token, nil
			}
		}
	}
	return "", fmt.Errorf("no GitHub credentials for %s. Set %s, or sign in with gh auth login", r.host, names[0])
}

func currentRepo() (repository, error) {
	defaultHost := strings.ToLower(os.Getenv("GH_HOST"))
	if s := os.Getenv("GH_REPO"); s != "" {
		if !strings.Contains(s, ":") {
			if strings.Count(s, "/") == 1 {
				host := defaultHost
				if host == "" {
					host = "github.com"
				}
				s = host + "/" + s
			}
			s = "https://" + s
		}
		if r, ok := parseRemote(s); ok {
			return r, nil
		}
		return repository{}, errors.New("GH_REPO must be [HOST/]OWNER/REPO")
	}
	b, err := exec.Command("git", "remote").Output()
	if err != nil {
		return repository{}, errors.New("run prs in a git repository, or set GH_REPO=OWNER/REPO")
	}
	names := append([]string{"upstream", "github", "origin"}, strings.Fields(string(b))...)
	var found []repository
	for _, name := range names {
		raw, err := exec.Command("git", "remote", "get-url", "--", name).Output()
		if err != nil {
			continue
		}
		r, ok := parseRemote(strings.TrimSpace(string(raw)))
		if !ok {
			continue
		}
		r.host = sshHost(r.host, string(raw))
		// Honor the choice saved by gh repo set-default.
		if b, err := exec.Command("git", "config", "--get", "remote."+name+".gh-resolved").Output(); err == nil {
			choice := strings.TrimSpace(string(b))
			if choice == "base" {
				return r, nil
			}
			if chosen, ok := parseRemote("https://" + r.host + "/" + choice); ok {
				return chosen, nil
			}
		}
		found = append(found, r)
	}
	for _, r := range found {
		if cloud(r.host) || r.host == defaultHost {
			return r, nil
		}
	}
	if len(found) > 0 {
		return found[0], nil
	}
	return repository{}, errors.New("no GitHub remote found. Set GH_REPO=OWNER/REPO")
}

var (
	hostPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*(:[0-9]+)?$`)
	namePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// parseRemote reads https://host/owner/repo, ssh://git@host/owner/repo and
// git@host:owner/repo.
func parseRemote(s string) (repository, bool) {
	var host, path string
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return repository{}, false
		}
		host, path = u.Host, u.Path
		if u.Scheme != "https" && u.Scheme != "http" {
			host = u.Hostname()
		}
	} else {
		var ok bool
		if host, path, ok = strings.Cut(s, ":"); !ok {
			return repository{}, false
		}
		host = host[strings.LastIndex(host, "@")+1:]
	}
	host = strings.TrimPrefix(strings.ToLower(host), "www.")
	owner, name, _ := strings.Cut(strings.Trim(path, "/"), "/")
	name = strings.TrimSuffix(name, ".git")
	for _, part := range []string{owner, name} {
		if !namePattern.MatchString(part) || part == "." || part == ".." {
			return repository{}, false
		}
	}
	return repository{host, owner, name}, hostPattern.MatchString(host)
}

// sshHost resolves an alias from ~/.ssh/config, such as github-work.
func sshHost(host, remote string) string {
	if strings.HasPrefix(remote, "http") {
		return host
	}
	if host != "github.com" {
		if b, err := exec.Command("ssh", "-G", host).Output(); err == nil {
			for _, s := range strings.Split(string(b), "\n") {
				if name, ok := strings.CutPrefix(s, "hostname "); ok && hostPattern.MatchString(strings.ToLower(name)) {
					host = strings.ToLower(name)
					break
				}
			}
		}
	}
	if host == "ssh.github.com" {
		return "github.com"
	}
	return host
}

func (g *github) do(method, target, accept string, body io.Reader) ([]byte, http.Header, error) {
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.token)
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "prs/"+version)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := g.http.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, nil, err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var e struct{ Message string }
		_ = json.Unmarshal(b, &e)
		msg := fmt.Sprintf("GitHub: %s (HTTP %d)", line(e.Message), res.StatusCode)
		if e.Message == "" {
			msg = "GitHub: " + res.Status
		}
		if _, link, ok := strings.Cut(res.Header.Get("X-GitHub-SSO"), "url="); ok {
			msg += "\nAuthorize SSO: " + line(link)
		}
		return nil, nil, errors.New(msg)
	}
	return b, res.Header, nil
}

const jsonType = "application/vnd.github+json"

func (g *github) path(format string, args ...any) string {
	return g.rest + "/repos/" + g.repo.owner + "/" + g.repo.name + fmt.Sprintf(format, args...)
}

func (g *github) get(target string, out any) error {
	b, _, err := g.do("GET", target, jsonType, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

var nextLink = regexp.MustCompile(`<([^>]+)>;\s*rel="next"`)

// getAll decodes every page of a list. Pages must stay on the API host,
// because each request carries the token.
func getAll[T any](g *github, target string) ([]T, error) {
	var pages []T
	for target != "" {
		b, header, err := g.do("GET", target, jsonType, nil)
		if err != nil {
			return nil, err
		}
		var page T
		if err = json.Unmarshal(b, &page); err != nil {
			return nil, err
		}
		pages = append(pages, page)
		target = ""
		if m := nextLink.FindStringSubmatch(header.Get("Link")); m != nil {
			if !strings.HasPrefix(m[1], g.rest+"/") {
				return nil, errors.New("GitHub returned a page on another host")
			}
			target = m[1]
		}
	}
	return pages, nil
}

// query decodes the data field. Any GraphQL error fails the whole call.
func (g *github) query(query string, vars map[string]any, out any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return err
	}
	b, _, err := g.do("POST", g.graphql, jsonType, bytes.NewReader(body))
	if err != nil {
		return err
	}
	var r struct {
		Data   json.RawMessage
		Errors []struct{ Message string }
	}
	if err = json.Unmarshal(b, &r); err != nil {
		return err
	}
	if len(r.Errors) > 0 {
		var messages []string
		for _, e := range r.Errors {
			messages = append(messages, line(e.Message))
		}
		return errors.New("GitHub: " + strings.Join(messages, "; "))
	}
	return json.Unmarshal(r.Data, out)
}

const listPRs = `query($owner:String!, $repo:String!, $after:String) {
 repository(owner:$owner, name:$repo) {
  pullRequests(states:OPEN, first:100, after:$after, orderBy:{field:CREATED_AT, direction:DESC}) {
   nodes {
    id number title isDraft additions deletions isCrossRepository
    baseRefName headRefName headRefOid baseRefOid author { login }
   }
   pageInfo { hasNextPage endCursor }
  }
 }
}`

// openPulls returns the 200 most recent open PRs.
func (g *github) openPulls() ([]pull, error) {
	var pulls []pull
	vars := map[string]any{"owner": g.repo.owner, "repo": g.repo.name}
	for range 2 {
		var r struct {
			Repository struct {
				PullRequests struct {
					Nodes    []pull
					PageInfo struct {
						HasNextPage bool
						EndCursor   string
					}
				}
			}
		}
		if err := g.query(listPRs, vars, &r); err != nil {
			return nil, err
		}
		page := r.Repository.PullRequests
		pulls = append(pulls, page.Nodes...)
		if !page.PageInfo.HasNextPage {
			break
		}
		vars["after"] = page.PageInfo.EndCursor
	}
	return pulls, nil
}

package main

import (
	"fmt"
	"slices"
	"strings"
)

func details(n string) (pull, error) {
	g, err := client()
	if err != nil {
		return pull{}, err
	}
	var r struct {
		Number      int
		Title, Body string
		URL         string `json:"html_url"`
		User        struct{ Login string }
		Head, Base  struct{ Ref, SHA string }
	}
	if err = g.get(g.path("/pulls/%s", n), &r); err != nil {
		return pull{}, err
	}
	p := pull{Number: r.Number, Title: r.Title, Body: r.Body, URL: r.URL, BaseRefName: r.Base.Ref, HeadRefName: r.Head.Ref, HeadRefOid: r.Head.SHA}
	p.Author.Login = r.User.Login
	return p, nil
}

func description(n string) error {
	p, err := details(n)
	if err != nil {
		return err
	}
	body := strings.TrimSpace(clean(p.Body))
	if body == "" {
		body = "No description provided."
	}
	return read(fmt.Sprintf("#%d  %s\n@%s  ·  %s → %s\n%s\n\n%s\n", p.Number, line(p.Title), line(p.Author.Login), line(p.HeadRefName), line(p.BaseRefName), line(p.URL), body))
}

type prDocument struct {
	Number           int
	Name, Body, Type string
	CommitOid        string `json:"commit_oid"`
}

func document(n, id string) error {
	g, err := client()
	if err != nil {
		return err
	}
	var r struct{ Artifact prDocument }
	if err = g.get(g.path("/pulls/%s/artifacts/%s", n, id), &r); err != nil {
		return err
	}
	return read(clean(r.Artifact.Body) + "\n")
}

func documents(p pull) string {
	g, err := client()
	if err != nil {
		return err.Error() + "\n"
	}
	pages, err := getAll[[]prDocument](g, g.path("/pulls/%d/artifacts?per_page=100", p.Number))
	if err != nil {
		return "PR documents are in preview. Check that your account and token have access.\n" + err.Error() + "\n"
	}
	docs := slices.Concat(pages...)
	if len(docs) == 0 {
		return "No PR documents for this version.\n"
	}
	var b strings.Builder
	for _, doc := range docs {
		commit := doc.CommitOid
		if commit == "" {
			commit = "unversioned"
		}
		fmt.Fprintf(&b, "\n[%d] %s  ·  %.12s\n%s\n", doc.Number, line(doc.Name), line(commit), fmt.Sprintf("%s/artifacts/%d", line(p.URL), doc.Number))
		if doc.Type == "embedded_html" {
			b.WriteString("HTML document — open the link above to view it.\n")
		} else {
			fmt.Fprintln(&b, strings.TrimSpace(clean(doc.Body)))
		}
	}
	return b.String()
}

func actions(p pull) string {
	g, err := client()
	if err != nil {
		return err.Error() + "\n"
	}
	var runs struct {
		Runs []struct{ ID int64 } `json:"workflow_runs"`
	}
	if err = g.get(g.path("/actions/runs?per_page=30&head_sha=%s", p.HeadRefOid), &runs); err != nil {
		return err.Error() + "\n"
	}
	var b strings.Builder
	root, _, found := strings.Cut(p.URL, "/pull/")
	if !found {
		return "Missing repository URL.\n"
	}
	for _, run := range runs.Runs {
		pages, err := getAll[struct {
			Artifacts []struct {
				ID      int64
				Name    string
				Expired bool
			}
		}](g, g.path("/actions/runs/%d/artifacts?per_page=100", run.ID))
		if err != nil {
			fmt.Fprintln(&b, err)
			continue
		}
		for _, page := range pages {
			for _, a := range page.Artifacts {
				if a.Expired {
					fmt.Fprintf(&b, "• %s (expired)\n", line(a.Name))
					continue
				}
				fmt.Fprintf(&b, "• %s\n  %s/actions/runs/%d/artifacts/%d\n", line(a.Name), line(root), run.ID, a.ID)
			}
		}
	}
	if b.Len() == 0 {
		return "No Actions artifacts found for this commit.\n"
	}
	return b.String()
}
func artifacts(n string) error {
	p, err := details(n)
	if err != nil {
		return err
	}
	docs := make(chan string, 1)
	go func() { docs <- documents(p) }()
	files := actions(p)
	return read(fmt.Sprintf("#%d  %s\n%s\n\nPR DOCUMENTS\n%s\nACTIONS  ·  %.12s  ·  last 30 runs\n%s", p.Number, line(p.Title), line(p.URL), <-docs, p.HeadRefOid, files))
}

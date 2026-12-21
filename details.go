package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

func details(n string) (pull, error) {
	var p pull
	data, err := gh("pr", "view", n, "--json", "number,title,body,author,baseRefName,headRefName,headRefOid,url")
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(data, &p)
	return p, err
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

func documents(n string) string {
	data, err := gh("pr-artifact", "list", n, "--json", "number,name,body,url,type,commitOid")
	if err != nil {
		return "Check repository access and the gh-pr-artifact extension.\n" + err.Error() + "\n"
	}
	var docs []struct {
		Number                           int
		Name, Body, URL, Type, CommitOid string
	}
	if err = json.Unmarshal(data, &docs); err != nil {
		return err.Error() + "\n"
	}
	if len(docs) == 0 {
		return "No PR documents for this version.\n"
	}
	var b strings.Builder
	for _, doc := range docs {
		commit := doc.CommitOid
		if commit == "" {
			commit = "unversioned"
		}
		fmt.Fprintf(&b, "\n[%d] %s  ·  %.12s\n%s\n", doc.Number, line(doc.Name), line(commit), line(doc.URL))
		if doc.Type == "embedded_html" {
			b.WriteString("HTML document — open the link above to view it.\n")
		} else {
			fmt.Fprintln(&b, strings.TrimSpace(clean(doc.Body)))
		}
	}
	return b.String()
}

func actions(p pull) string {
	data, err := gh("run", "list", "--commit", p.HeadRefOid, "--limit", "30", "--json", "databaseId")
	if err != nil {
		return err.Error() + "\n"
	}
	var runs []struct{ DatabaseID int64 }
	if err = json.Unmarshal(data, &runs); err != nil {
		return err.Error() + "\n"
	}
	var b strings.Builder
	root, _, found := strings.Cut(p.URL, "/pull/")
	if !found {
		return "Missing repository URL.\n"
	}
	for _, run := range runs {
		api := fmt.Sprintf("repos/{owner}/{repo}/actions/runs/%d/artifacts?per_page=100", run.DatabaseID)
		raw, err := gh("api", api, "--paginate", "--slurp")
		if err != nil {
			fmt.Fprintln(&b, err)
			continue
		}
		var pages []struct {
			Artifacts []struct {
				ID      int64
				Name    string
				Expired bool
			}
		}
		if err = json.Unmarshal(raw, &pages); err != nil {
			fmt.Fprintln(&b, err)
			continue
		}
		for _, page := range pages {
			for _, a := range page.Artifacts {
				if a.Expired {
					fmt.Fprintf(&b, "• %s (expired)\n", line(a.Name))
					continue
				}
				fmt.Fprintf(&b, "• %s\n  %s/actions/runs/%d/artifacts/%d\n", line(a.Name), line(root), run.DatabaseID, a.ID)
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
	go func() { docs <- documents(n) }()
	files := actions(p)
	return read(fmt.Sprintf("#%d  %s\n%s\n\nPR DOCUMENTS\n%s\nACTIONS  ·  %.12s  ·  last 30 runs\n%s", p.Number, line(p.Title), line(p.URL), <-docs, p.HeadRefOid, files))
}

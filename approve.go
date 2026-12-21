package main

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

func (p pull) snapshot() string {
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join([]string{p.ID, p.HeadRefOid, p.BaseRefOid, p.BaseRefName}, "\x00")))
}

const checkPR = `query($owner:String!, $repo:String!, $n:Int!) {
 viewer { login }
 repository(owner:$owner, name:$repo) {
  pullRequest(number:$n) {
   id number title url state isDraft viewerDidAuthor headRefOid baseRefOid baseRefName author { login }
  }
 }
}`

const approvePR = `mutation($id:ID!, $sha:GitObjectID!) {
 addPullRequestReview(input:{pullRequestId:$id, commitOID:$sha, event:APPROVE}) {
  pullRequestReview { state url commit { oid } }
 }
}`

func reviewTarget(n string) (pull, string, error) {
	var result struct {
		Data struct {
			Repository struct{ PullRequest pull }
			Viewer     struct{ Login string }
		}
	}
	b, err := gh("api", "graphql", "-F", "owner={owner}", "-F", "repo={repo}", "-F", "n="+n, "-f", "query="+checkPR)
	if err != nil {
		return pull{}, "", err
	}
	if err = json.Unmarshal(b, &result); err != nil {
		return pull{}, "", err
	}
	p := result.Data.Repository.PullRequest
	login := result.Data.Viewer.Login
	switch {
	case p.ID == "" || p.HeadRefOid == "" || p.BaseRefOid == "" || login == "" || fmt.Sprint(p.Number) != n:
		return p, login, errors.New("could not verify the PR and signed-in account")
	case p.State != "OPEN" || p.IsDraft:
		return p, login, errors.New("only open, non-draft PRs can be approved")
	case p.ViewerDidAuthor:
		return p, login, errors.New("you cannot approve your own PR")
	}
	return p, login, nil
}

func review(n, expected string, in io.Reader, out io.Writer) error {
	p, login, err := reviewTarget(n)
	if err != nil {
		return err
	}
	if expected != "" && p.snapshot() != expected {
		return errors.New("PR changed since listing. Refresh with Ctrl-R and review again")
	}
	fmt.Fprintf(out, "\n%s\n#%d  %s\n@%s → %s  ·  %s\n\nApprove only this PR as @%s? [y/N] ", line(p.URL), p.Number, line(p.Title), line(p.Author.Login), line(p.BaseRefName), line(p.HeadRefOid), line(login))
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil || !strings.EqualFold(strings.TrimSpace(answer), "y") {
		fmt.Fprintln(out, "Canceled.")
		return nil
	}
	current, user, err := reviewTarget(n)
	if err != nil {
		return err
	}
	if user != login || current.snapshot() != p.snapshot() {
		return errors.New("account or PR changed. Review again before approving")
	}
	b, err := gh("api", "graphql", "-f", "query="+approvePR, "-f", "id="+p.ID, "-f", "sha="+p.HeadRefOid)
	if err != nil {
		return err
	}
	var r struct {
		Data struct {
			AddPullRequestReview struct {
				PullRequestReview struct {
					State, URL string
					Commit     struct{ OID string }
				}
			}
		}
	}
	if err = json.Unmarshal(b, &r); err != nil {
		return err
	}
	verdict := r.Data.AddPullRequestReview.PullRequestReview
	if verdict.State != "APPROVED" || verdict.Commit.OID != p.HeadRefOid {
		return errors.New("could not verify approval. Check GitHub before retrying")
	}
	fmt.Fprintf(out, "Approved #%d at %.12s\n%s\n", p.Number, p.HeadRefOid, line(verdict.URL))
	return nil
}

func approve(n, expected string) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !tty() {
		return errors.New("approval requires an interactive terminal")
	}
	return review(n, expected, os.Stdin, os.Stdout)
}

// fzf restores the picker as soon as the subprocess exits.
func approveSelected(n, expected string) error {
	if expected == "" || !tty() {
		return errors.New("missing picker selection or terminal")
	}
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = review(n, expected, f, f); err != nil {
		fmt.Fprintln(f, "prs:", err)
	}
	fmt.Fprint(f, "Press Enter to return.")
	_, _ = bufio.NewReader(f).ReadString('\n')
	return nil
}

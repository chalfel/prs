// prs is a GitHub pull request browser.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/term"
)

const version = "0.3.0"
const help = `prs — review GitHub pull requests in your terminal

  prs                    Browse open PRs in this repository
  prs stack              Browse linked PRs, base first
  prs stack 55           Focus the open stack containing PR #55
  prs 55                 Read the diff
  prs 55 desc            Read the description
  prs 55 approve         Confirm an approval for this PR only
  prs 55 artifacts       See PR documents and Actions artifacts
  prs 55 artifact 2      Read PR document #2
  prs --version          Print the version

Enter diff • Ctrl-D description • Ctrl-A artifacts • Ctrl-S stack • Ctrl-Y approve • Ctrl-R refresh
Shift + arrows scroll preview • q back from reader • Esc exit`

func main() {
	os.Setenv("GH_PAGER", "cat")
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "prs:", err)
		os.Exit(1)
	}
}

func number(s string) bool {
	n, err := strconv.ParseUint(s, 10, 64)
	return err == nil && n > 0 && strconv.FormatUint(n, 10) == s
}

func run(args []string) error {
	if len(args) == 0 {
		return browse(false, "")
	}
	if args[0] == "stack" || args[0] == "--list" {
		filter := "all"
		if args[0] == "--list" {
			filter = ""
		}
		if len(args) == 2 && (number(args[1]) || args[1] == "all") {
			filter = args[1]
		} else if len(args) > 1 {
			return errors.New("usage: prs stack [number]")
		}
		return browse(args[0] == "--list", filter)
	}
	if len(args) == 1 {
		switch args[0] {
		case "-h", "--help":
			fmt.Println(help)
			return nil
		case "--version":
			fmt.Println("prs", version)
			return nil
		}
	}
	n := args[0]
	if !number(n) {
		return errors.New("expected a PR number (see prs --help)")
	}
	if len(args) == 1 {
		return diff(n, false)
	}
	if len(args) == 2 {
		switch args[1] {
		case "--preview":
			return diff(n, true)
		case "approve":
			return approve(n, "")
		case "desc":
			return description(n)
		case "artifacts":
			return artifacts(n)
		}
	}
	if len(args) == 3 && args[1] == "--approve-selected" {
		return approveSelected(n, args[2])
	}
	if len(args) == 3 && args[1] == "artifact" && number(args[2]) {
		b, err := gh("pr-artifact", "view", n, args[2], "--json", "body", "--jq", ".body")
		if err != nil {
			return err
		}
		return read(clean(string(b)))
	}
	return errors.New("unknown command (see prs --help)")
}

func gh(args ...string) ([]byte, error) {
	b, err := exec.Command("gh", args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nil, fmt.Errorf("gh %s: %s", args[0], strings.TrimSpace(clean(string(exit.Stderr))))
	}
	return b, err
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
}
func line(s string) string { return strings.Join(strings.Fields(clean(s)), " ") }
func tty() bool            { return term.IsTerminal(int(os.Stdout.Fd())) }
func has(name string) bool { _, err := exec.LookPath(name); return err == nil }

type pull struct {
	Number, Additions, Deletions                           int
	Title, BaseRefName, HeadRefName, Body, URL, HeadRefOid string
	ID, BaseRefOid, State                                  string
	ViewerDidAuthor                                        bool
	Author                                                 struct{ Login string }
	IsDraft, IsCrossRepository                             bool
}

func browse(reload bool, filter string) error {
	data, err := gh("pr", "list", "--state", "open", "--limit", "200", "--json", "number,title,author,isDraft,additions,deletions,baseRefName,headRefName,isCrossRepository,id,headRefOid,baseRefOid")
	if err != nil {
		return err
	}
	var prs []pull
	if err = json.Unmarshal(data, &prs); err != nil {
		return err
	}
	items := stackRows(prs, filter)
	if len(items) == 0 {
		if !reload {
			switch filter {
			case "":
				fmt.Println("No open pull requests.")
			case "all":
				fmt.Println("No linked stacks in the latest 200 open PRs.")
			default:
				return fmt.Errorf("PR #%s not found in the latest 200 open PRs", filter)
			}
		}
		return nil
	}
	if reload {
		fmt.Print(rows(items, true))
		return nil
	}
	if !tty() || !has("fzf") {
		fmt.Print(rows(items, false))
		if tty() {
			fmt.Fprintln(os.Stderr, "Install fzf for the picker, or run prs NUMBER.")
		}
		return nil
	}
	bin, err := os.Executable()
	if err != nil {
		return err
	}
	prompt := "PR › "
	header := "Enter diff   Ctrl-D desc   Ctrl-A artifacts   Ctrl-Y approve   Ctrl-R refresh"
	binds := `enter:execute("$PRS_BIN" {1}),ctrl-y:execute("$PRS_BIN" {1} --approve-selected {2}),ctrl-d:execute("$PRS_BIN" {1} desc),ctrl-a:execute("$PRS_BIN" {1} artifacts),shift-down:preview-down,shift-up:preview-up`
	refresh := `"$PRS_BIN" --list`
	if filter != "" {
		prompt = "Stack › "
		refresh += " " + filter
	}
	if filter == "" || filter == "all" {
		header += "   Ctrl-S stack"
		binds += `,ctrl-s:execute("$PRS_BIN" stack {1})`
	} else {
		prompt = "Stack #" + filter + " › "
	}
	binds += ",ctrl-r:reload(" + refresh + ")"
	picker := exec.Command("fzf", "--no-sort", "--layout=reverse", "--border=rounded", "--delimiter=\t", "--with-nth=3..",
		"--prompt="+prompt, "--header="+header+"   Esc back",
		`--preview="$PRS_BIN" {1} --preview`, "--preview-window=down,65%,border-top",
		"--bind="+binds)
	picker.Env = append(os.Environ(), "PRS_BIN="+bin, "SHELL=/bin/sh", "FZF_DEFAULT_OPTS=", "FZF_DEFAULT_OPTS_FILE=")
	picker.Stdin = strings.NewReader(rows(items, true))
	picker.Stdout = os.Stdout
	picker.Stderr = os.Stderr
	err = picker.Run()
	var e *exec.ExitError
	if errors.As(err, &e) && (e.ExitCode() == 130 || e.ExitCode() == 1) {
		return nil
	}
	return err
}

func read(s string) error {
	if !tty() || !has("less") {
		_, err := fmt.Print(s)
		return err
	}
	cmd := exec.Command("less", "-R")
	cmd.Stdin = strings.NewReader(s)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
func diff(n string, preview bool) error {
	width, _, _ := term.GetSize(int(os.Stdout.Fd()))
	if preview {
		width, _ = strconv.Atoi(os.Getenv("FZF_PREVIEW_COLUMNS"))
	}
	if width < 1 {
		width = 100
	}
	b, err := gh("pr", "diff", n, "--color", "never")
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return read("Empty diff.\n")
	}
	if !has("delta") || (!tty() && !preview) {
		return read(clean(string(b)))
	}
	args := []string{"--no-gitconfig", "--dark", "--line-numbers", "--wrap-max-lines", "unlimited", "--width", strconv.Itoa(width)}
	if width >= 112 {
		args = append(args, "--side-by-side")
	}
	if !preview && has("less") {
		args = append(args, "--paging", "always", "--pager", "less -R")
	} else {
		args = append(args, "--paging", "never")
	}
	cmd := exec.Command("delta", args...)
	cmd.Stdin = bytes.NewReader(b)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

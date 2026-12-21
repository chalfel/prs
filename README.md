# prs

Browse open GitHub pull requests, read descriptions, and review colored diffs without changing branches.

```text
PR › checkout
  #84  Simplify checkout    ·  @alex  → main  ·  +12 −28
  #79  [draft] Fix totals   ·  @sam   → main  ·  +4 −1
──────────────────────────────────────────────────────────────
  src/checkout.ts
  18 │ const total = sum(items)  │ 18 │ const total = cart.total
```

## Install

Download a [release](https://github.com/chalfel/prs/releases/latest) for macOS or Linux, on Apple Silicon / ARM64 or Intel / AMD64. Prebuilt binaries don't require Go. For the full experience on macOS:

```sh
brew install fzf git-delta
```

On Linux install [fzf](https://github.com/junegunn/fzf), [delta](https://github.com/dandavison/delta), and less.

Run this in a POSIX shell to install the latest binary in `~/.local/bin`:

```sh
(
  set -eu
  case "$(uname -m)" in
    arm64|aarch64) arch=arm64 ;;
    x86_64|amd64) arch=amd64 ;;
    *) echo "Unsupported CPU"; exit 1 ;;
  esac
  asset="prs-$(uname -s | tr '[:upper:]' '[:lower:]')-$arch"
  cd "$(mktemp -d)"
  url=https://github.com/chalfel/prs/releases/latest/download
  curl -fsSLO "$url/$asset"
  curl -fsSLO "$url/checksums.txt"
  grep "  $asset$" checksums.txt > selected.txt
  if command -v sha256sum >/dev/null; then
    sha256sum -c selected.txt
  else
    shasum -a 256 -c selected.txt
  fi
  mkdir -p "$HOME/.local/bin"
  install -m 755 "$asset" "$HOME/.local/bin/prs"
)
```

Ensure `~/.local/bin` is on your PATH. Alternatively, with Go 1.26 or newer:

```sh
go install github.com/chalfel/prs@latest
```

## Sign in

`prs` calls the GitHub API directly. The [GitHub CLI](https://cli.github.com/) is optional. The first token found is used:

1. `GH_TOKEN` or `GITHUB_TOKEN`. For GitHub Enterprise Server, `GH_ENTERPRISE_TOKEN` or `GITHUB_ENTERPRISE_TOKEN`.
2. The account signed in with `gh auth login`, if `gh` is installed.
3. The HTTPS credential stored by git for that host. It may lack permission for some actions.

The repository comes from `GH_REPO=[HOST/]OWNER/REPO`, then the choice saved by `gh repo set-default`, then the `upstream`, `github`, or `origin` remote. In a fork without an `upstream` remote, set `GH_REPO` to review the parent's PRs.

## Review a PR

Run `prs` in a GitHub repository. Type to filter the 200 most recent open PRs by number, title, author, or base branch. The preview follows the selection. At 112 columns or wider, delta shows changes side by side.

| Key | Action |
| --- | --- |
| ↑ / ↓ | Select a pull request |
| Shift + ↑ / ↓ | Scroll the preview |
| Enter | Read the diff full screen |
| Ctrl-D | Read the PR description |
| Ctrl-A | Read PR documents and list Actions artifacts |
| Ctrl-S | Focus the selected stack, starting at its base |
| Ctrl-Y | Confirm approval of the selected PR only |
| Ctrl-R | Refresh the list |
| q | Return from less to the picker |
| Esc | Exit |

### Review a stack

`prs` groups linked PRs automatically. Review from the top of the tree down. Each row opens the GitHub diff against that PR's own base. Press `q` to return, then move down to the next change.

```text
#41 · stack  Add the checkout flag
└─ #42 ← #41  Calculate fees
   ├─ #43 ← #42  Show fees in checkout
   └─ #44 ← #42  Document the fee breakdown
```

`prs stack` shows only linked groups. `prs stack 43` shows the whole group above, including the sibling PR #44. Ctrl-S opens this focused picker from the list. Esc returns to the previous picker.

The tree matches each base branch to a unique open PR head in the same repository, among the latest 200 open PRs. Fork heads, ambiguous matches and circular links are excluded as parents. Merged ancestors, dependencies expressed only in descriptions and independent branches targeting main are not inferred. A standalone PR can still be opened by number.

Direct commands work for open and closed PRs:

```sh
prs 84
prs 84 desc
prs 84 approve
prs 84 artifacts
prs 84 artifact 2
```

Markdown appears as text. HTML documents include links for viewing on GitHub. Actions artifacts link to the files from up to 30 workflow runs matching the current head SHA. Runs on merge commits can be absent. No attachments are executed or downloaded automatically.

Only git and a GitHub token are required for basic use. Without fzf the list prints to stdout. Without delta the diff is plain text. Pipe `prs` or `prs 84` to another command for plain output. It never checks out code. Approval is the only action that writes to GitHub.

## Approving a pull request

Press Ctrl-Y in the list or stack picker, or run `prs 84 approve` in an interactive terminal. Check the repository, PR number, target branch, commit and account. Type `y` and press Enter to submit a GitHub approval. Any other response cancels. No merge is performed.

Approval applies only to the selected PR and the displayed head commit. If the base or head changes after listing, refresh with Ctrl-R and review again. The direct command starts from the current GitHub version. Both paths recheck the PR and account before submission. Drafts, closed PRs and self-approvals are blocked. GitHub permissions and branch rules still apply.

## Build

```sh
go test ./...
go build .
./build.sh
```

The release script builds four binaries and writes SHA-256 checksums in `dist/`.

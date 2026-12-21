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
brew install gh fzf git-delta
gh auth login
gh extension install github/gh-pr-artifact
```

Skip login if already authenticated. On Linux install [GitHub CLI](https://cli.github.com/), [fzf](https://github.com/junegunn/fzf), [delta](https://github.com/dandavison/delta), and less. The [PR artifact extension](https://github.com/github/gh-pr-artifact) adds support for documents attached to PRs.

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
  gh release download -R chalfel/prs -p "$asset" -p checksums.txt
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

## Review a PR

Run `prs` in a GitHub repository. Type to filter the 200 most recent open PRs by number, title, author, or base branch. The preview follows the selection. At 112 columns or wider, delta shows changes side by side.

| Key | Action |
| --- | --- |
| ↑ / ↓ | Select a pull request |
| Shift + ↑ / ↓ | Scroll the preview |
| Enter | Read the diff full screen |
| Ctrl-D | Read the PR description |
| Ctrl-A | Read PR documents and list Actions artifacts |
| Ctrl-R | Refresh the list |
| q | Return from less to the picker |
| Esc | Exit |

Direct commands work for open and closed PRs:

```sh
prs 84
prs 84 desc
prs 84 artifacts
prs 84 artifact 2
```

Markdown appears as text. HTML documents include links for viewing on GitHub. Actions artifacts link to the files from up to 30 workflow runs matching the current head SHA. Runs on merge commits can be absent. No attachments are executed or downloaded automatically.

Only `gh` is required for basic use. Without fzf the list prints to stdout. Without delta the diff is plain text. Pipe `prs` or `prs 84` to another command for plain output. The tool uses your existing GitHub CLI authentication and the repository selected by gh. It never checks out code or writes to GitHub.

## Build

```sh
go test ./...
go build .
./build.sh
```

The release script builds four binaries and writes SHA-256 checksums in `dist/`.

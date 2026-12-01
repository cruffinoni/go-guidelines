# gg-lint

`gg-lint` is a Go-native analyzer for the selected Go Guidelines rule set. It scans Go files, reports stable rule IDs and locations, supports project configuration and Git-changes scans, and manages opt-in Claude/Codex instruction blocks. Scans never modify source files.

## Install

One-line installers for Linux, macOS, and Windows download the release
archive, verify it against `checksums.txt`, and install the binary. The Unix
installer targets `~/.local/bin` (or `$XDG_BIN_HOME`) and prints the `PATH`
line when needed; the Windows installer updates the user `PATH`.

**Linux / macOS**

```sh
curl -fsSL https://raw.githubusercontent.com/cruffinoni/go-guidelines/master/install.sh | sh
```

**Windows (PowerShell 5.1+)**

```powershell
irm https://raw.githubusercontent.com/cruffinoni/go-guidelines/master/install.ps1 | iex
```

Pin a release by passing the tag to the Unix installer, or by setting
`GG_LINT_VERSION` before the Windows installer runs. Replace `vX.Y.Z` with
the release tag you want:

```sh
curl -fsSL https://raw.githubusercontent.com/cruffinoni/go-guidelines/master/install.sh \
  | sh -s -- --version vX.Y.Z
```

```powershell
$env:GG_LINT_VERSION = 'vX.Y.Z'
irm https://raw.githubusercontent.com/cruffinoni/go-guidelines/master/install.ps1 | iex
```

See [INSTALL.md](INSTALL.md) for manual installs, custom directories, CI
examples, and uninstall steps.

Check the installed build:

```sh
gg-lint version
```

Once installed, `gg-lint update` installs the latest stable release into the
same directory as the install scripts (`$XDG_BIN_HOME` or `~/.local/bin` on
Linux and macOS, `%LOCALAPPDATA%\Programs\gg-lint` on Windows) after
verifying its SHA-256 checksum. Pass `--version` to install a specific tag,
including prereleases such as `v1.2.3-rc.1`, and `--bin-dir` or
`GG_LINT_BIN_DIR` to choose another directory. The install directory must be
writable by the current user. On an interactive terminal it shows a
step-by-step progress log with a download progress bar; `--quiet` prints only
the final result and errors.

### Local build

From a checkout of this repository:

```sh
./install.sh --local
./install.sh --local --bin-dir "$HOME/.local/bin"
```

```powershell
.\install.ps1 -Local
.\install.ps1 -Local -BinDir C:\tools\bin
```

Local mode builds `./cmd/gg-lint` with Go, skips the release download and
checksum verification, and installs over the `gg-lint` found on PATH (or the
default install directory). It never edits PATH. `GG_LINT_VERSION` is ignored
in local mode; passing `--version` or `-Version` is an error.

## Use

```sh
gg-lint scan .
gg-lint scan --format=json --git-changes
gg-lint scan --no-config --fail-on=error .   # CI: ignore repository config
gg-lint rules
gg-lint rules --format=markdown
gg-lint harness setup claude                # updates ~/.claude/CLAUDE.md (see below)
gg-lint harness setup claude --local        # updates ./CLAUDE.md instead
gg-lint harness remove claude               # removes the managed block from ~/.claude/CLAUDE.md
gg-lint harness remove claude --local       # removes it from ./CLAUDE.md instead
gg-lint update
gg-lint update --version v1.2.3-rc.1
gg-lint version
```

Every rule is enabled by default. Disable one with `--disable-rule GBP001`
(repeatable), or in `gg-lint.yaml`:

```yaml
format: text    # text or json
fail_on: error  # none, info, warning, or error
rules:
  GBP001: false
```

`--exclude` (repeatable) narrows every scan, not only `--git-changes` scans.

Unless `--config` names a file explicitly, `gg-lint` loads the first config
file it finds among `gg-lint.yaml` at the **scanned target's** Git repository
root and `$XDG_CONFIG_HOME/gg-lint/config.yaml`
(`~/.config/gg-lint/config.yaml` when `XDG_CONFIG_HOME` is unset). Flags always
win over the config file, which wins over the built-in defaults. A scan whose
paths span multiple Git worktrees requires `--config` (or `--no-config`); the
caller's working directory is never used as an implicit fallback.
`--no-config` ignores both project and user configuration.

Repository config is convenient for local development, but it is not a
trustworthy enforcement boundary: a pull request can change it. For CI, use a
trusted config path or disable config entirely:

```sh
gg-lint scan --config=/ci/gg-lint.yaml .
gg-lint scan --no-config --fail-on=error .
```

`--verbose` prints the resolved config path and other scan diagnostics to
stderr without changing the report on stdout.

Finding locations are printed relative to the current directory, like
`go vet`. If the target is on a different Windows volume, the absolute
slash-separated path is used instead.

`gg-lint rules` lists the built-in rule catalog (ID, name, severity, and
summary); pass `--format=markdown` for a documentation-ready rendering with
one section per rule.

The catalog enforces the mechanically checkable project conventions, including
receiver consistency, parameter limits, initializer nil checks, top-down
declaration order, test isolation, error-string style, and `errors.AsType`.
A few conventions remain review criteria because their intent is not reliably
inferable: merging shared test setup into table-driven tests, sorting
map-derived output before assertions, and judging whether a function exists
solely to operate on one struct. GBP018 flags the single-parameter shape, and
GBP027 adds advisory (`info`) ownership-aware diagnostics for helpers whose call
paths and data usage are owned by one local struct; both remain heuristics rather
than enforcement.

Scanning a directory requires it to be inside a Go module (a `go.mod` in that
directory or an ancestor); a single `.go` file can be scanned without one.
Directory scans follow `go build ./...` semantics: files excluded by build
tags, `testdata/` directories, and `.`/`_`-prefixed directories are skipped.
`--git-changes` applies the same exclusions to the changed-file set; if no
lintable Go files changed, it reports zero scanned files and exits
successfully. Files marked `// Code generated … DO NOT EDIT.` are loaded for
analysis (and type-checked when an active rule needs type information) but
are never reported on or counted as scanned.

### Coding-agent instructions

`gg-lint harness setup <harness>` adds or updates a short block telling the
coding agent to run `gg-lint scan --git-changes --fail-on=info` before it finishes
Go changes, fix findings rather than silencing rules, and report false positives.
The block sits between `<!-- gg-lint:start -->` and `<!-- gg-lint:end -->` lines;
everything else in the file is left untouched, and rerunning setup is a no-op.
Harnesses that share a file (for example `AGENTS.md`) share one block. Blocks
written by v0.0.1 and v0.0.2 (`<!-- gg-lint:claude:start -->`) are migrated in
place. If a file has several such blocks, setup replaces them with one block
while keeping the text between them. Pass the harness as a positional argument
instead of v0.0.2's `--harness` flag. The old `gg-lint sync-instructions <harness>`
spelling still works but is deprecated.

Blocks stay current across upgrades: before every other command (`scan`,
`rules`, `update`, `version`, …), gg-lint rewrites any existing block whose text
differs from what this version would write, in every harness's user-level file
and in the project-level files at the Git repository root (or the current
directory outside a repository). It prints each rewritten path on stderr, only
warns on failure, and never creates files or adds a block where there is none.
Project-level symlinks are skipped. `gg-lint harness remove` opts a file out.

`gg-lint harness remove <harness>` removes the managed block, including any
legacy blocks, without deleting the file or altering other content. This also
removes the block for any other harness that shares the file. A missing file
or block is a no-op; removal never creates files or directories.

For both commands, `--user` (the default) selects the harness's user-level
file. For setup, its top-level directory (for example `~/.claude`) must already
exist. A user-level file or directory that is a symlink (as stow or chezmoi
create) is followed, and its target is updated. Relative values for
`$CLAUDE_CONFIG_DIR` and `$CODEX_HOME` are resolved against the current directory.
`--local` selects the file at the Git repository root, or under the current
directory outside a repository. Setup creates subdirectories as needed.

Rewriting an existing file preserves its permission bits and, on Linux, its
owner, group, and POSIX access ACL. Other ACL formats are not preserved.

| Harness | `--user` (default) | `--local` |
|---|---|---|
| `amp` | `~/.config/amp/AGENTS.md` ¹ | `AGENTS.md` |
| `bob` | `~/.bob/rules/gg-lint.md` | `.bob/rules/gg-lint.md` |
| `claude` | `~/.claude/CLAUDE.md` (`$CLAUDE_CONFIG_DIR`) | `CLAUDE.md` |
| `cline` | `~/Documents/Cline/Rules/gg-lint.md` | `.clinerules/gg-lint.md` |
| `codex` | `~/.codex/AGENTS.md` (`$CODEX_HOME`) | `AGENTS.md` |
| `continue` | `~/.continue/rules/gg-lint.md` | `.continue/rules/gg-lint.md` |
| `copilot` | `~/.copilot/copilot-instructions.md` | `.github/copilot-instructions.md` |
| `devin` | `~/.config/devin/AGENTS.md` ² | `AGENTS.md` |
| `dsh` | `~/.dsh/AGENTS.md` | `AGENTS.md` |
| `factory` | `~/.factory/AGENTS.md` | `AGENTS.md` |
| `gemini` | `~/.gemini/GEMINI.md` | `GEMINI.md` |
| `goose` | `~/.config/goose/.goosehints` ¹ | `.goosehints` |
| `openclaw` | `~/.openclaw/workspace/AGENTS.md` | — |
| `opencode` | `~/.config/opencode/AGENTS.md` ¹ | `AGENTS.md` |
| `openhands` | `~/.openhands/microagents/gg-lint.md` | `.openhands/microagents/repo.md` |
| `pi` | `~/.pi/agent/AGENTS.md` | `AGENTS.md` |
| `qwen` | `~/.qwen/QWEN.md` | `QWEN.md` |
| `roo` | `~/.roo/rules/gg-lint.md` | `.roo/rules/gg-lint.md` |
| `vibe` | `~/.vibe/AGENTS.md` | `AGENTS.md` |

¹ `$XDG_CONFIG_HOME` replaces `~/.config` when set. The Continue rule file is
created with front matter that applies it to every request.
² On Windows, Devin reads `%APPDATA%\devin\AGENTS.md`.

Run the Go checks with `go test ./...`, `go vet ./...`, and `go build -buildvcs=false ./...`. GitHub Actions also runs native Linux, macOS, and Windows tests.

## Build from source

Go 1.27.3 is required (see `go.mod`):

```sh
go test ./...
go build -buildvcs=false -o gg-lint ./cmd/gg-lint
```

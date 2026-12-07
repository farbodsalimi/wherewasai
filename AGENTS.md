# AGENTS.md

This file provides guidance to AI coding assistants working in this repository.

## Commands

```sh
make build      # ./wherewasai
make install    # ~/bin/wherewasai (override with PREFIX=/usr/local/bin)
make test       # go test ./...
make lint       # go vet + gofmt check
make fmt        # gofmt -w
make clean
go test -run TestUserPrompts ./internal/claude   # single test
```

## What it does

A Go CLI that lists AI coding sessions for the current working directory and lets you fuzzy-find and resume one. The current provider integration supports Claude Code.

- `cmd/wherewasai/main.go` is the process entrypoint and delegates command execution to the internal package.
- `internal/wherewasai` coordinates command behavior.
- `internal/claude` contains the current provider's session discovery, parsing, preview, and resume behavior.
- `internal/picker` contains the embedded fzf integration.

- `wherewasai` prints a table: session ID, last-modified time, first prompt.
- `wherewasai -f` / `--find` opens an embedded fzf picker. Selecting a row resumes it with the provider CLI; the current integration `syscall.Exec`s `claude --resume <id>`, replacing the process.
- `wherewasai preview <id>` prints a session's user/assistant text. The picker's `--preview` calls the binary itself (via `os.Executable()`) with this subcommand, so no external tools like `jq` are needed.

## Architecture notes

- **Current provider session location**: for Claude Code, `claude.Locate()` maps the cwd (symlinks resolved) to `$CLAUDE_CONFIG_DIR` (default `~/.claude`) `/projects/<cwd with / replaced by ->`. Each session is a `<id>.jsonl` file there.
- **Prompt extraction**: `userPrompts()` streams the JSONL and keeps only `type == "user"` entries that are not `isSidechain` (subagents) or `isMeta` (skill expansions). Tool-result-only messages yield no text and are dropped. `cleanPrompt()` strips harness-injected tags (`system-reminder`, `ide_opened_file`, `command-message`, `local-command-*`, `task-notification`) and unwraps `command-name`/`command-args` so slash commands read as `/name args`. Add new noise tags to the `noiseTags` regexp (Go regexp has no backreferences, so the tag list appears twice).
- **Embedded fzf**: fzf is imported as a library (`github.com/junegunn/fzf/src`), not shelled out. Options come from `fzf.ParseOptions(true, args)`, which also applies the user's `FZF_DEFAULT_OPTS`. Lines go in through `opts.Input` and the selection comes back on `opts.Output`. The `src` package isn't a documented stable API, so pin the version and recheck after upgrades.
- **Picker rows**: one row per prompt, formatted `id\tdate\tprompt`. `--with-nth=2..` hides the ID, and `--nth=2` restricts matching to the prompt text. `--nth` field indexes are relative to the `--with-nth`-transformed line. Results are ranked by score with `--tiebreak=index` (recency, because `claude.LoadSessions()` sorts newest first).
- The table view truncates prompts to 80 runes (`normalizePrompt`). The picker uses full prompt text.

## Testing the picker

The interactive picker can't be exercised with `go test`. To check matching non-interactively, pass `--filter=<query>` through `fzf.ParseOptions` and read `opts.Output`. To check the real UI, run it in a terminal pane and type a query.

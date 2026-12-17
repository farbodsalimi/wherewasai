# AGENTS.md

This file provides guidance to AI coding assistants working in this repository.

## Commands

```sh
make build      # ./wherewasai
make install    # go install into $GOBIN (default $GOPATH/bin)
make test       # go test -race ./...
make lint       # go vet + gofmt check
make fmt        # gofmt -w
make clean
go test -run TestUserPrompts ./internal/claude   # single test
```

## What it does

A Go CLI that lists AI coding sessions for the current working directory and lets you fuzzy-find and resume one. Supported providers: Claude Code, OpenCode, pi, and Codex.

- `main.go` is the process entrypoint; `cmd/root.go` defines the Cobra root command and its flags, and delegates to `internal/wherewasai`.
- `internal/wherewasai` coordinates command behavior: one file per command (`list.go`, `find.go`, `backup.go`), plus `sessions.go` (loading and merging every provider's sessions) and `provider.go` (provider wiring).
- `internal/claude`, `internal/opencode`, `internal/pi`, and `internal/codex` contain each provider's session discovery, parsing, preview, and resume behavior. `internal/session` holds the shared `Session` type and `session.New`. `internal/transcript` holds the JSONL helpers shared by Claude Code and pi (file listing, tolerant line reading, content text, cwd matching, preview turns).
- `internal/search` wraps `sahilm/fuzzy` with multi-term matching, stable recency ties, and rune indexes for highlighting.
- `internal/tui` contains the Bubble Tea model and Lip Gloss rendering.

- `wherewasai` opens the terminal picker. Selecting a row resumes it with the provider CLI via `syscall.Exec` (`claude --resume <id>`, `opencode --session <id>`, `pi --session <id>`, or `codex resume <id>`), replacing the process.
- `wherewasai -l` / `--list` prints a table: provider, session ID, last-modified time, first prompt.
- `wherewasai backup [-o file.zip] [--all]` writes each session's `Export` output to `<provider>/<id>.jsonl` in a new zip, plus `manifest.json`. `--all` loads every directory's sessions: providers treat an empty current directory as "match everything", and `allProviders` spans every Claude and pi session directory.

## Architecture notes

- **Current provider session location**: for Claude Code, `claude.Locate()` maps the cwd (symlinks resolved) to `$CLAUDE_CONFIG_DIR` (default `~/.claude`) `/projects/<cwd with every non-alphanumeric character replaced by ->` (keys over 200 characters are truncated with a hash suffix, matched by prefix). Each session is a `<id>.jsonl` file there. Different directories can share a key, so sessions also match on the first recorded `cwd` (sessions with none are kept); when several hashed directories share a prefix, the one holding a matching session wins. Last-updated is the newest conversation entry timestamp, falling back to file mtime.
- **OpenCode session location**: `$XDG_DATA_HOME` (default `~/.local/share`) `/opencode/opencode.db`, opened read-only. Sessions match on `session.directory`; child (`parent_id`) and archived sessions are skipped. Prompts are non-synthetic `text` parts of `user` messages. A missing database yields no sessions; a provider error is printed to stderr and that provider is skipped.
- **pi session location**: `$PI_CODING_AGENT_DIR` (default `~/.pi/agent`) `/sessions/--<cwd without leading /, with / \ : replaced by ->--/<timestamp>_<id>.jsonl`. `$PI_CODING_AGENT_SESSION_DIR` or `sessionDir` in the agent `settings.json` replaces that directory with one shared by all projects. Either way, sessions match on the header line's `cwd` (symlinks resolved). Prompts are `text` parts of `message` entries with role `user`; last-updated is the newest message timestamp.
- **Codex session location**: the highest-numbered `$CODEX_HOME` (default `~/.codex`) `/state_<n>.sqlite`, opened read-only. Sessions are `threads` rows matching `cwd`; archived threads and subagents (`agent_role` or `attached_thread_parent_id` set) are skipped. Each row's `rollout_path` is a JSONL transcript under `sessions/YYYY/MM/DD/`. Prompts and replies come from `item_completed` events (`UserMessage`, and `AgentMessage` outside the `commentary` phase), falling back to `response_item` messages with injected AGENTS.md and `<environment_context>` blocks dropped. An unreadable rollout falls back to the row's `first_user_message`.
- **Prompt extraction**: Claude's `readSession()` streams the JSONL and keeps only `type == "user"` entries that are not `isSidechain` (subagents) or `isMeta` (skill expansions). All `text` blocks of a message are joined (`transcript.Text`); tool-result-only messages yield no text and are dropped. `cleanPrompt()` strips harness-injected tags (`system-reminder`, `ide_opened_file`, `command-message`, `local-command-*`, `task-notification`) and unwraps `command-name`/`command-args` so slash commands read as `/name args`. Add new noise tags to the `noiseTags` regexp (Go regexp has no backreferences, so the tag list appears twice).
- **Search**: one item is created per prompt. Every whitespace-separated query term must fuzzy-match the prompt. Scores are combined across terms, with source order breaking ties (recency, because sessions from all providers are merged and sorted newest first).
- **Terminal UI**: the Bubble Tea model owns filtering, navigation, responsive layout, and asynchronous preview caching. Wide terminals show results and preview side by side; narrow terminals use Tab to switch panes.
- The table view truncates prompts to 80 runes (`session.Summary`). The picker uses full prompt text.

## Testing

Tests use `github.com/stretchr/testify` (`require` for setup and fatal checks, `assert` for comparisons) and are table-driven: a `tests := []struct{ name string; ... }` slice run with `t.Run(tt.name, ...)`. Add new cases as rows rather than new test functions.

## Testing the picker

Search ranking and picker state transitions are covered by unit tests in `internal/search` and `internal/tui`. To check rendering and terminal behavior, run the picker in a terminal pane and test typing, navigation, resizing, pane switching, cancellation, and selection.

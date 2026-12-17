# wherewasai

Pick up an old AI coding session where you left off.

Using more than one AI coding agent? Run `wherewasai` in any repo to fuzzy-search your past prompts across all your sessions for that project, then jump back into one with a keypress.

It works with Claude Code, OpenCode, pi, and Codex, and support for more agents is planned. See [Provider Support](#provider-support).

![wherewasai picker searching prompts, with matching sessions on the left and a Markdown preview of the conversation on the right](docs/img.png)

## Features

- Lists sessions for the current project from every supported provider, newest first
- Searches across every user prompt in every session
- Previews the full conversation while you browse
- Resumes the selected session in its AI coding assistant
- Includes a responsive terminal UI with built-in fuzzy search
- Filters out tool results, subagent messages, and harness metadata

## Provider Support

Sessions from every installed provider are merged into one list. Each picker row shows its provider's icon and name.

| Provider | Status | Sessions read from | Resumed with |
| --- | --- | --- | --- |
| ✻ [Claude Code](https://docs.anthropic.com/en/docs/claude-code) | Supported | `~/.claude/projects/<project>/*.jsonl` (respects `CLAUDE_CONFIG_DIR`) | `claude --resume <id>` |
| ▣ [OpenCode](https://opencode.ai) | Supported | `~/.local/share/opencode/opencode.db`, read-only (respects `XDG_DATA_HOME`) | `opencode --session <id>` |
| π [pi](https://github.com/earendil-works/pi) | Supported | `~/.pi/agent/sessions/<project>/*.jsonl` (respects `PI_CODING_AGENT_DIR`, `PI_CODING_AGENT_SESSION_DIR`, and `sessionDir` in pi's `settings.json`) | `pi --session <id>` |
| ◎ [Codex](https://github.com/openai/codex) | Supported | `~/.codex/state_<n>.sqlite`, read-only, and the rollout files it lists (respects `CODEX_HOME`) | `codex resume <id>` |
| [Google Antigravity](https://antigravity.google) | Planned | — | — |

A provider that isn't installed simply contributes no sessions. If one fails to load, `wherewasai` prints a warning and shows the rest.

## Requirements

- At least one supported AI coding assistant: Claude Code (`claude`), OpenCode (`opencode`), pi (`pi`), or Codex (`codex`)
- Go 1.27 or later to install with `go install` or build from source

## Install

Install a release by its tag from the [releases page](https://github.com/farbodsalimi/wherewasai/releases):

```sh
go install github.com/farbodsalimi/wherewasai@v0.1.0
```

Use `@latest` for the newest release. This needs Go 1.27 or later. Make sure Go's install directory (`$(go env GOPATH)/bin` by default) is on your `PATH`.

Prebuilt binaries for macOS and Linux are on the same page.

To build from a clone instead:

```sh
git clone https://github.com/farbodsalimi/wherewasai.git
cd wherewasai
make install
```

## Usage

Run `wherewasai` from a project directory to open the interactive session picker:

```sh
wherewasai
```

Type in the search box to filter by your previous prompts; every space-separated word must match. Results are grouped by session, and the preview lists each matching prompt above the conversation.

| Key | Action |
| --- | --- |
| Type | Search prompts (←/→, Home/End, Ctrl+W, and other usual editing keys work) |
| ↑/↓ or Ctrl+P/Ctrl+N | Move through results, or scroll the preview when it has focus |
| PgUp/PgDn | Page through results or the preview |
| Tab | Focus the preview; on narrow terminals, switch between panes |
| Ctrl+U | Clear the search |
| Enter | Resume the selected session |
| Esc or Ctrl+C | Quit |

To print the sessions instead, with their provider, ID, last-updated time, and first prompt:

```sh
wherewasai --list
```

The shorter `-l` flag works too.

To save the sessions to a zip file:

```sh
wherewasai backup                        # sessions for the current directory
wherewasai backup --all -o sessions.zip  # every session from every directory
```

Each session is stored as `<provider>/<id>.jsonl`, with a `manifest.json` listing each session's provider, ID, last-updated time, and first prompt. Claude Code, pi, and Codex transcripts are copied as is. OpenCode sessions are exported from its database as JSON lines. An existing file is never overwritten.

## How It Works

`wherewasai` resolves the current directory (following symlinks), asks each provider for the sessions started there, and keeps only the prompts you typed, dropping tool results, subagent messages, and harness metadata.

The picker uses Bubble Tea, Bubbles, and Lip Gloss for its terminal UI and `sahilm/fuzzy` for ranked prompt matching. Previews are loaded from the provider's session data and rendered as Markdown. Selecting a result replaces `wherewasai` with the provider's resume command from the table above.

## Development

```sh
make build   # ./wherewasai
make test
make lint    # go vet + gofmt check
```

GitHub Actions runs `make lint` and `make test` on every push to `main` and every pull request.

## License

[MIT](LICENSE)

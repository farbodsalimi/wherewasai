# wherewasai

Pick up an old AI coding session where you left off.

`wherewasai` lists the AI coding sessions associated with your current directory. Its interactive picker searches every prompt you wrote, previews the conversation, and resumes the selected session.

## Features

- Lists sessions for the current project, newest first
- Searches across every user prompt in every session
- Previews the full conversation while you browse
- Resumes the selected session in its AI coding assistant
- Embeds fzf, so no separate fzf installation is required
- Filters out tool results, subagent messages, and harness metadata

## Provider Support

The interface is provider-agnostic, but the current session adapter supports [Claude Code](https://docs.anthropic.com/en/docs/claude-code). Support for additional AI coding assistants can be added through their session storage and resume commands.

## Requirements

- A supported AI coding assistant (currently Claude Code, available as `claude`)
- Go 1.26 or later to build from source

## Install

```sh
git clone https://github.com/farbodsalimi/wherewasai.git
cd wherewasai
go build -o wherewasai ./cmd/wherewasai
install wherewasai ~/bin/wherewasai
```

Make sure `~/bin` is on your `PATH`.

## Usage

Run `wherewasai` from a project directory to list its sessions:

```sh
wherewasai
```

Open the interactive session picker:

```sh
wherewasai --find
```

The shorter `-f` flag works too. Type to search your previous prompts, use the arrow keys to browse matches, and press Enter to resume a session.

## How It Works

`wherewasai` resolves the current directory, finds the corresponding session data for the configured AI coding assistant, and extracts the useful conversation text. The current Claude Code adapter reads JSONL files under `~/.claude/projects`.

The interactive picker runs fzf as an embedded Go library. Selecting a result replaces `wherewasai` with:

```sh
claude --resume <session-id>
```

Provider-specific behavior: the Claude Code adapter resumes sessions with `claude --resume <session-id>` and respects `CLAUDE_CONFIG_DIR` when locating session data.

## Development

```sh
make test
make lint
```

## License

No license has been specified yet.

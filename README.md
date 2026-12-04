# Herdr Auto Title

A Linux Herdr 0.9.5+ plugin written in Go. An interactive Zsh hook reports
the command before execution and the current directory at the next prompt.
The plugin names the pane and tab, prefixes tab names with their current
1-based position, and limits each displayed name to 32 Unicode characters.

Tab creation, closing and moving trigger an immediate renumber. Each
participating shell also starts a watcher that restores the expected tab
names every 10 seconds. With several panes in a tab, the latest shell event
sets the tab title; each pane keeps its own title. A manual tab rename is
overwritten on the next refresh.

## Build and link

```sh
task test
task build
herdr plugin link "$PWD"
```

Local linking does not build the binary. GitHub installation builds with Go
1.23 or newer; a prebuilt release installer is intentionally not configured
until there is a published release. `task package` creates a Linux amd64
archive.

To exercise the real 10-second watcher and Zsh/Herdr restarts in a separate
temporary Herdr session (requires `herdr`, `zsh`, and `/tmp/opencode`):

```sh
HERDR_AUTO_TITLE_INTEGRATION=1 go test -v -run '^TestHerdrWatcherRestarts$' -count=1 -timeout=120s ./cmd/herdr-auto-title
```

Source the script from `.zshrc`, using the path to the linked checkout:

```zsh
[[ -r "$HOME/dev/_/herdr-auto-title/scripts/herdr-auto-title.zsh" ]] &&
  source "$HOME/dev/_/herdr-auto-title/scripts/herdr-auto-title.zsh"
```

For a different installation, change that path to its plugin root. Restart
Zsh after rebuilding or changing the hook. The hook is inactive outside a
Herdr pane or when the binary is unavailable. The shell's and Herdr server's
`HOME`/`XDG_CACHE_HOME` must resolve to the same cache directory.

Add the actions to `~/.config/herdr/config.toml` and reload the config:

```toml
[[keys.command]]
key = "ctrl+alt+t"
type = "plugin_action"
command = "herdr-auto-title.new-tab"
description = "new tab after current"

[[keys.command]]
key = "ctrl+alt+w"
type = "plugin_action"
command = "herdr-auto-title.close-pane"
description = "close pane and refresh tab numbers"
```

`new-tab` creates a tab after the action's original pane's tab and focuses
it. If a later step fails, the newly created tab is left intact and its ID is
reported in the plugin log. `close-pane` closes the original pane and refreshes
remaining tabs. Context is checked before either action.

```sh
herdr server reload-config
herdr plugin log list --plugin herdr-auto-title
```

Existing Zsh shells still have their old hooks. Before replacing an existing
`herdr-title` integration, stop its watchdog in each such shell and restart:

```zsh
(( $+functions[_herdr_tab_title_watch_stop] )) && _herdr_tab_title_watch_stop
exec zsh
```

## Security and lifecycle

The exact command is displayed in the UI. Commands containing passwords,
tokens, or other sensitive information can therefore be visible to other
viewers. The first 32 characters of each expected base title are stored in a
private per-socket cache under `${XDG_CACHE_HOME:-~/.cache}/herdr-auto-title`;
the cache is not a secret store. No command text is put in plugin command logs
or passed as process arguments.

The Zsh watcher stops at shell exit, detects an exited shell, and replaces an
older watcher for the same shell PID. `[[startup]]` is a one-shot refresh,
not a managed daemon. Event hooks and actions require the plugin to be linked
and enabled; the sourced Zsh hook runs independently, so remove it from
`.zshrc` and restart existing shells when unlinking the plugin.

To undo the installation, restore the prior keybindings, remove the source
line from `.zshrc`, restart the affected shells, and unlink the plugin with
`herdr plugin unlink herdr-auto-title`. The plugin cache is left in place.

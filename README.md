# Herdr Auto Title

A Herdr plugin written in Go for naming panes and numbered tabs from shell
activity. An interactive Zsh hook reports the current command and directory.

## Install from GitHub

The published binary supports **Linux amd64**. Installation requires Herdr
0.9.5 or newer, Git, curl, tar, and sha256sum; Go is not needed.

```sh
herdr plugin install psauxwwf/herdr-auto-title
```

Herdr checks out the plugin and runs `scripts/install-release.sh`, which
downloads the pinned `v0.0.2` release, verifies its SHA-256 checksum, and
installs the binary into the plugin directory.

The existing `v0.0.2` Git tag still points to an installer pinned to `v0.0.1`;
install from the default branch to get the `v0.0.2` binary.

If a local copy is already linked, unlink it first with
`herdr plugin unlink herdr-auto-title`.

## Build and link locally

```sh
go build -o bin/herdr-auto-title ./cmd/herdr-auto-title
herdr plugin link "$PWD"
```

Building locally requires Go 1.23 or newer. `herdr plugin link` does not run the
manifest's install step; rebuild after changing the Go code. Linking changes
the current Herdr installation.

Install the Oh My Zsh wrapper (requires `jq`):

```zsh
plugin_root=$(herdr plugin list --json | jq -er '.result.plugins[] | select(.plugin_id == "herdr-auto-title" and .enabled == true) | .plugin_root')
mkdir -p "${ZSH_CUSTOM:-$HOME/.oh-my-zsh/custom}/plugins/herdr-title"
cp "$plugin_root/scripts/herdr-title.plugin.zsh" "${ZSH_CUSTOM:-$HOME/.oh-my-zsh/custom}/plugins/herdr-title/herdr-title.plugin.zsh"
```

Add `herdr-title` to the Oh My Zsh `plugins` array and restart Zsh. The hook is
inactive outside a Herdr pane or when the plugin is disabled. The shell and
Herdr server must use the same `HOME`/`XDG_CACHE_HOME`.

Add bindings of your choice to `~/.config/herdr/config.toml`:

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

Replace the keys if they are already in use, then reload:

```sh
herdr server reload-config
```

The plugin numbers tabs by their current position and refreshes them when tabs
are created, closed, or moved. Each shell also starts a watcher that restores
titles every 10 seconds. With several panes in a tab, the latest shell event
sets the tab title; each pane keeps its own title. Manual tab names are
overwritten on refresh.

`new-tab` creates and focuses a tab after the current one; `close-pane` closes
the current pane and refreshes the remaining tabs. If tab creation partially
fails, the new tab is left intact and its ID is reported in the plugin log:

```sh
herdr plugin log list --plugin herdr-auto-title
```

Commands can contain passwords or tokens: their text is visible in titles,
and the first 32 characters of expected titles are stored in a private cache
under `${XDG_CACHE_HOME:-~/.cache}/herdr-auto-title`.

When replacing the old `herdr-title` integration, stop its watcher and restart
each existing Zsh:

```zsh
(( $+functions[_herdr_tab_title_watch_stop] )) && _herdr_tab_title_watch_stop
exec zsh
```

## Development

```sh
task check
task test
task build
```

`task build-linux` produces a static Linux amd64 binary. `task release
VERSION=<tag>` packages that binary and publishes a GitHub release.
After publishing a new release, update `version` and `checksum` in
`scripts/install-release.sh` and the version in `herdr-plugin.toml`, then
commit and push those changes. Installation from a Git ref uses the installer
at that ref; the `v0.0.1` tag contains the old Go build step and `v0.0.2`
pins the `v0.0.1` binary.

To unregister a linked plugin, use `herdr plugin unlink herdr-auto-title`.
Remove `herdr-title` from the Oh My Zsh plugins array and restart existing
shells to stop their hooks. The plugin cache is left in place.

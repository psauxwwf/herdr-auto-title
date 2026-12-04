[[ -o interactive && -n ${HERDR_ENV:-} && -n ${HERDR_PANE_ID:-} && -n ${HERDR_SOCKET_PATH:-} ]] || return 0

() {
	emulate -L zsh
	local root
	root="$(command "${HERDR_BIN_PATH:-herdr}" plugin list --json 2>/dev/null |
		command jq -er '.result.plugins[] | select(.plugin_id == "herdr-auto-title" and .enabled == true) | .plugin_root' 2>/dev/null)" || return 0
	[[ -n $root && -r $root/scripts/herdr-auto-title.zsh ]] || return 0
	source "$root/scripts/herdr-auto-title.zsh"
}

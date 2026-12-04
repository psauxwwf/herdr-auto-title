# Source from an interactive Zsh inside a Herdr pane.
[[ -o interactive && -n ${HERDR_ENV:-} && -n ${HERDR_PANE_ID:-} && -n ${HERDR_SOCKET_PATH:-} ]] || return 0

typeset -g _HERDR_AUTO_TITLE_BIN="${${(%):-%x}:A:h:h}/bin/herdr-auto-title"
[[ -x $_HERDR_AUTO_TITLE_BIN ]] || return 0
autoload -Uz add-zsh-hook

_herdr_auto_title_update() {
	emulate -L zsh
	print -rn -- "$1" | command "$_HERDR_AUTO_TITLE_BIN" update >/dev/null 2>&1
	return 0
}

_herdr_auto_title_preexec() {
	_herdr_auto_title_update "$1"
}

_herdr_auto_title_precmd() {
	_herdr_auto_title_update "${PWD:t}"
}

_herdr_auto_title_stop() {
	[[ -z ${_HERDR_AUTO_TITLE_WATCH_PID:-} ]] || kill "$_HERDR_AUTO_TITLE_WATCH_PID" 2>/dev/null
	unset _HERDR_AUTO_TITLE_WATCH_PID
}

add-zsh-hook -d preexec _herdr_auto_title_preexec 2>/dev/null
add-zsh-hook -d precmd _herdr_auto_title_precmd 2>/dev/null
add-zsh-hook -d zshexit _herdr_auto_title_stop 2>/dev/null
_herdr_auto_title_stop
add-zsh-hook preexec _herdr_auto_title_preexec
add-zsh-hook precmd _herdr_auto_title_precmd
add-zsh-hook zshexit _herdr_auto_title_stop
command "$_HERDR_AUTO_TITLE_BIN" watch "$$" >/dev/null 2>&1 &!
typeset -g _HERDR_AUTO_TITLE_WATCH_PID=$!

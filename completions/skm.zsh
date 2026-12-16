#compdef skm
# zsh completion for skm. Load it with: source <(skm completion zsh)
#
# Candidates come from the hidden `skm __complete` command, one per line as
# "value<TAB>description", or the single line ":files" to ask for file names.

_skm() {
  local out line value
  local -a items

  out="$(command skm __complete "${(@Q)words[2,CURRENT]}" 2>/dev/null)" || return 1
  if [[ "$out" == ":files" ]]; then
    [[ "$PREFIX" == -*=* ]] && compset -P 1 '*='
    _files
    return
  fi

  for line in "${(@f)out}"; do
    [[ -n "$line" ]] || continue
    value="${line%%$'\t'*}"
    if [[ "$line" == *$'\t'* ]]; then
      items+=("${value//:/\\:}:${line#*$'\t'}")
    else
      items+=("${value//:/\\:}")
    fi
  done
  _describe 'skm' items
}

if [[ "${funcstack[1]}" == "_skm" ]]; then
  # Autoloaded from $fpath: this file is the function body.
  _skm "$@"
else
  (( $+functions[compdef] )) || { autoload -Uz compinit && compinit; }
  compdef _skm skm
fi

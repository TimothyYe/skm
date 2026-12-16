# bash completion for skm. Load it with: eval "$(skm completion bash)"
#
# Candidates come from the hidden `skm __complete` command, one per line as
# "value<TAB>description", or the single line ":files" to ask for file names.

_skm_complete() {
    local line="${COMP_LINE:0:COMP_POINT}" IFS=$' \t\n' cur head out candidate
    local -a words

    # COMP_WORDS splits "--key=work" differently across bash versions, so split
    # the line on whitespace instead.
    read -ra words <<< "$line"
    [[ "$line" == *[[:space:]] ]] && words+=("")
    cur="${words[${#words[@]}-1]}"

    COMPREPLY=()
    out="$(command skm __complete "${words[@]:1}" 2>/dev/null)" || return 0
    if [[ "$out" == ":files" ]]; then
        compopt -o default 2>/dev/null
        return 0
    fi

    # readline only replaces the text after the last word break (such as "="),
    # so drop what comes before it from each candidate. "@" is the exception: it
    # breaks words but is replaced along with the text after it.
    head="${cur%"${cur##*[$COMP_WORDBREAKS]}"}"
    head="${head%@}"
    while IFS= read -r candidate; do
        candidate="${candidate%%$'\t'*}"
        [[ -n "$candidate" && "$candidate" == "$cur"* ]] || continue
        printf -v candidate '%q' "${candidate#"$head"}"
        COMPREPLY+=("$candidate")
    done <<< "$out"
}

if type compopt >/dev/null 2>&1; then
    complete -F _skm_complete skm
else
    # bash 3.2 (macOS) has no compopt, so file names are always the fallback.
    complete -o default -F _skm_complete skm
fi

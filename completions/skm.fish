# fish completion for skm. Load it with: skm completion fish | source
#
# Candidates come from the hidden `skm __complete` command, one per line as
# "value<TAB>description", or the single line ":files" to ask for file names.

function __skm_complete
    set -l words (commandline -opc)
    set -l cur (commandline -ct)
    set -e words[1]

    set -l out (command skm __complete $words "$cur" 2>/dev/null)
    if test "$out" = ":files"
        set -l head (string match -r -- '^-[^=]*=' $cur)
        for path in (__fish_complete_path (string replace -r -- '^-[^=]*=' '' $cur))
            echo "$head$path"
        end
        return
    end
    string join -- \n $out
end

complete -c skm -f -a '(__skm_complete)'

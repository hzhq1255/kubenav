# 入口和参数来自二进制；插件不改写当前终端的环境。
function _kubenav_complete() {
    local -a candidates
    local sub=${words[2]-}
    if (( CURRENT == 2 )); then
        candidates=("${(@f)$(command kubenav __command_metadata commands 2>/dev/null)}")
        compadd -- "${(@)candidates:#}" -h --help
        return
    fi
    if [[ $sub == run && ${words[1,CURRENT-1][(Ie)--]} != 0 ]]; then
        return 0
    fi
    candidates=("${(@f)$(command kubenav __command_metadata flags "$sub" 2>/dev/null)}")
    compadd -- "${(@)candidates:#}" -h --help
    case $sub in
        import|backup|restore) _files ;;
        use|run|shell|show|edit|rm|probe|path|ls)
            candidates=("${(@f)$(command kubenav __complete 2>/dev/null)}")
            (( $#candidates )) && compadd -- "${(@)candidates:#}"
            ;;
    esac
}

function _kubenav_use_complete() {
    local -a words=(kubenav use "${words[@]:1}")
    local -i CURRENT=$(( CURRENT+1 ))
    _kubenav_complete
}

() {
    emulate -L zsh
    local shortcut=${KUBENAV_ALIAS:-kn}
    if (( $+functions[compdef] )) && [[ -z ${_comps[kubenav]-} ]]; then
        compdef _kubenav_complete kubenav
    fi
    if [[ $shortcut != [a-zA-Z_]* || $shortcut == *[^a-zA-Z0-9_-]* || $shortcut == kubenav ]] ||
       whence -w -- "$shortcut" >/dev/null || [[ -n ${_comps[$shortcut]-} ]]; then
        print -ru2 -- 'kubenav: shortcut unavailable; set KUBENAV_ALIAS to another command name'
        return 0
    fi
    functions[$shortcut]='command kubenav use "$@"'
    if (( $+functions[compdef] )); then
        compdef _kubenav_use_complete "$shortcut"
    fi
}

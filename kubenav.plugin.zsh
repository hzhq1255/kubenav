# 只有快捷入口的显式环境操作会改变当前终端的 KUBECONFIG。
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
    # 命名空间值不是环境目标；不查询目录或集群。
    if [[ ( $sub == shell || $sub == run ) && ${words[1,CURRENT-1][(Ie)--]} == 0 ]]; then
        if [[ ${words[CURRENT-1]} == (-n|--namespace) || ${words[CURRENT]} == (--namespace=*|-n?*) ]]; then
            return 0
        fi
    fi
    if [[ $sub == repair ]]; then
        # 不读普通目录补全 ID，以免损坏的 v1 库先尝试迁移。
        if [[ ${words[CURRENT-1]} == --from ]] || compset -P '--from='; then
            _files
            return
        fi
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
    if (( CURRENT == 2 )); then
        compadd -- -e --env --unset
    elif [[ ${words[2]-} == --unset ]]; then
        return 0
    fi
    local -a words=(kubenav use "${words[@]:1}")
    local -i CURRENT=$(( CURRENT+1 ))
    _kubenav_complete
}

function _kubenav_shortcut() {
    emulate -L zsh
    case ${1-} in
        -h|--help)
            command kubenav use "$@" && command kubenav __kn_env help ;;
        --unset)
            shift
            command kubenav __kn_env unset "$@" && unset KUBECONFIG ;;
        -e|--env)
            shift
            if (( $# == 1 )) && [[ $1 == -h || $1 == --help ]]; then
                command kubenav __kn_env help
                return $?
            fi
            local target
            # 保留结尾换行，拒绝多行输出或路径列表，避免意外加载其他配置。
            target=$(command kubenav __kn_env select "$@" && print -rn -- .) || return $?
            if [[ $target != /*$'\n'. ]]; then
                print -ru2 -- 'kubenav: invalid KUBECONFIG response'
                return 1
            fi
            target=${target%$'\n'.}
            if [[ $target == *[:$'\r\n']* || ! -f $target ]]; then
                print -ru2 -- 'kubenav: invalid KUBECONFIG path'
                return 1
            fi
            export KUBECONFIG="$target" ;;
        *) command kubenav use "$@" ;;
    esac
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
    functions[$shortcut]='_kubenav_shortcut "$@"'
    if (( $+functions[compdef] )); then
        compdef _kubenav_use_complete "$shortcut"
    fi
}

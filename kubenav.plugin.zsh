# 仅检查返回路径，不在插件里重复解析 kubeconfig。
function _kubenav_valid_target() {
    local target=$1
    [[ -n $target && $target == /* && $target != *$'\n'* && $target != *$'\r'* &&
       $target != *:* && -f $target ]]
}

function kubenav() {
    local target message
    if [[ ${1-} == -e || ${1-} == --env || ( ${1-} == use && ( ${2-} == -e || ${2-} == --env ) ) ]]; then
        # 保留末尾换行，避免命令替换把多余的空行吞掉。
        target=$(_KSWITCH_ZSH_WRAPPER=1 command kubenav "$@" && print -rn -- .) || return $?
        target=${target%.}
        target=${target%$'\n'}
        if [[ $target == "KSWITCH-ENV "*$'\n'* ]]; then
            message=${target%%$'\n'*}
            message=${message#KSWITCH-ENV }
            target=${target#*$'\n'}
        else
            message="Switched (env): $target"
        fi
        if ! _kubenav_valid_target "$target"; then
            print -u2 -- "kubenav: binary returned an invalid KUBECONFIG target; not switching"
            return 1
        fi
        export KUBECONFIG="$target"
        print -r -- "$message"
        return 0
    fi
    command kubenav "$@"
}

function _kubenav_prompt() {
    local result
    local -a fields
    if result=$(command kubenav current --prompt 2>/dev/null); then
        fields=("${(@f)result}")
        if (( $#fields == 3 )) && [[ -n $fields[1] && -n $fields[2] && -n $fields[3] ]]; then
            unset _KUBENAV_PROMPT_FAILED
            typeset -g +x KUBE_PS1_CLUSTER_FUNCTION=_kubenav_cluster \
                KUBE_PS1_CLUSTER="$fields[1]" KUBE_PS1_CONTEXT="$fields[2]" KUBE_PS1_NAMESPACE="$fields[3]"
            return 0
        fi
    fi
    unset KUBE_PS1_CLUSTER_FUNCTION KUBE_PS1_CLUSTER KUBE_PS1_CONTEXT KUBE_PS1_NAMESPACE
    if [[ -z ${_KUBENAV_PROMPT_FAILED-} ]]; then
        print -ru2 -- 'kubenav: prompt unavailable; run kubenav current --prompt for details'
        typeset -g +x _KUBENAV_PROMPT_FAILED=1
    fi
    return 0
}

function _kubenav_cluster() {
    print -r -- "${KUBE_PS1_CLUSTER-}"
}

# 0.3.x 仍支持已有 kube-ps1 配置，不覆盖旧插件定义。
if (( ! $+functions[_get_current_kswtich_cluster_function] )); then
    function _get_current_kswtich_cluster_function() {
        _kubenav_cluster "$@"
    }
fi

function _kubenav_complete() {
    local -a commands candidates options
    # 去掉空输出产生的空元素，避免 compadd 空候选。
    if (( CURRENT == 2 )); then
        commands=("${(@f)$(command kubenav __command_metadata commands 2>/dev/null)}")
        commands=("${(@)commands:#}")
        options=("${(@f)$(command kubenav __command_metadata flags use 2>/dev/null)}")
        options=("${(@)options:#}")
        compadd -- "${commands[@]}" "${options[@]}"
    else
        options=("${(@f)$(command kubenav __command_metadata flags "${words[2]}" 2>/dev/null)}")
        options=("${(@)options:#}")
        (( $#options )) && compadd -- "${options[@]}"
    fi
    case "${words[2]}" in
        import)
            if (( CURRENT > 2 )); then
                _files
                return
            fi
            ;;
        backup|restore)
            if (( CURRENT > 2 )); then
                _files
                return
            fi
            ;;
        current|ns|tui|help)
            (( CURRENT > 2 )) && return
            ;;
    esac
    candidates=("${(@f)$(command kubenav __complete 2>/dev/null)}")
    candidates=("${(@)candidates:#}")
    (( $#candidates )) && compadd -- "${candidates[@]}"
}

autoload -Uz add-zsh-hook
if [[ -o interactive ]]; then
    add-zsh-hook precmd _kubenav_prompt
fi
if (( $+functions[compdef] )); then
    compdef _kubenav_complete kubenav
fi

#!/usr/bin/env zsh
set -eu
binary=${1:A}
plugin=${0:A:h:h}/kubenav.plugin.zsh
sandbox=$(mktemp -d "${TMPDIR:-/tmp}/kubenav-shell.XXXXXXXX")
trap 'rm -rf -- "$sandbox"' EXIT
export HOME="$sandbox/home" KUBENAV_HOME="$sandbox/library with spaces"
export XDG_CONFIG_HOME="$sandbox/english" PATH="${binary:h}:$PATH" TMPDIR="$sandbox"
unset KUBECONFIG KUBENAV_SESSION KUBENAV_ALIAS
mkdir -p -m 700 "$HOME/.kube" "$XDG_CONFIG_HOME/kswitch"
print -r -- '{"language":"en"}' > "$XDG_CONFIG_HOME/kswitch/config.json"
autoload -Uz compinit
compinit -D -i
export KUBE_PS1_CONTEXT=untouched
source "$plugin"
(( ! $+functions[kubenav] && $+functions[kn] && ! $+functions[_kubenav_prompt] ))
[[ $_comps[kubenav] == _kubenav_complete && $_comps[kn] == _kubenav_use_complete ]]
for name in global alpha beta; do
    cat > "$sandbox/$name.yaml" <<EOF
apiVersion: v1
kind: Config
current-context: context-$name
clusters:
- name: cluster
  cluster: {server: https://$name.example.invalid}
users:
- name: operator
  user: {token: test-only-$name}
contexts:
- name: context-$name
  context: {cluster: cluster, user: operator, namespace: ns-$name}
EOF
    print -r -- y | kubenav import --no-edit "$sandbox/$name.yaml"
done
(
    typeset -a results=()
    function compadd() { results+=("$@"); }
    words=(kn '')
    CURRENT=2
    _kubenav_use_complete
    (( ${results[(Ie)alpha]} && ! ${results[(Ie)--env]} ))
    results=()
    words=(kubenav '')
    _kubenav_complete
    (( ${results[(Ie)run]} && ${results[(Ie)restore]} && ! ${results[(Ie)alpha]} ))
    KUBENAV_ALIAS=knav
    source "$plugin"
    [[ $_comps[knav] == _kubenav_use_complete ]]
    knav alpha
    function knav() { print legacy; }
    compdef _files knav
    source "$plugin" 2>"$sandbox/conflict"
    [[ $(knav) == legacy && $_comps[knav] == _files && -s $sandbox/conflict ]]
)
rm "$HOME/.kube/config"
cp "$sandbox/global.yaml" "$HOME/.kube/config"
if kn global; then exit 1; fi
cmp -s "$sandbox/global.yaml" "$HOME/.kube/config"
mv "$HOME/.kube/config" "$HOME/.kube/config.original"
kn global
initial=$(readlink "$HOME/.kube/config")
for name in alpha beta; do
    kubenav run "$name" -- zsh -fc '
        set -eu
        source "$1"
        [[ $(kubenav current --get-config-name) == "$2" ]]
        [[ $(kubenav path) == "$KUBECONFIG" && $KUBECONFIG != $(kubenav path "$2") ]]
        print -r -- "$KUBECONFIG" > "$3/$2.copy"
        kubenav ns local
        kubenav run global -- kubenav current --get-namespace | grep -qx ns-global
        [[ $(kubenav current --get-namespace) == local ]]
        if kubenav shell global; then exit 1; fi
        if KUBECONFIG=bad kn global; then exit 1; fi
        kn global
        kn "$2"
        [[ $(kubenav current --get-namespace) == ns-$2 ]]
    ' child "$plugin" "$name" "$sandbox" &
    if [[ $name == alpha ]]; then alpha_pid=$!; else beta_pid=$!; fi
done
wait "$alpha_pid"
wait "$beta_pid"
[[ ! -e $(<"$sandbox/alpha.copy") && ! -e $(<"$sandbox/beta.copy") ]]
[[ $(readlink "$HOME/.kube/config") == "$initial" && -z ${KUBECONFIG-} && $KUBE_PS1_CONTEXT == untouched ]]
[[ $(kubenav current --get-config-name) == global ]]
[[ $(kubenav current --get-context) == context-global ]]
[[ $(kubenav current --get-user) == operator ]]
[[ $(kubenav current --get-cluster) == cluster ]]
[[ $(kubenav current --get-namespace) == ns-global ]]
if kn -e beta; then exit 1; fi
[[ $(kn --help) == $(kubenav use -h) ]]

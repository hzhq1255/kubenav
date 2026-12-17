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
    compdef _files kubenav
    source "$plugin" 2>"$sandbox/conflict"
    [[ $_comps[kubenav] == _files ]]
    [[ $(knav) == legacy && $_comps[knav] == _files && -s $sandbox/conflict ]]
)
rm "$HOME/.kube/config"
cp "$sandbox/global.yaml" "$HOME/.kube/config"
if kn global; then exit 1; fi
cmp -s "$sandbox/global.yaml" "$HOME/.kube/config"
mv "$HOME/.kube/config" "$HOME/.kube/config.original"
kn global
initial=$(readlink "$HOME/.kube/config")
kubenav ls -o json | grep -q '"alpha"'
cat > "$sandbox/selected-shell" <<'EOF'
#!/bin/sh
set -eu
test "$#" = 1 && test "$1" = -i || exit 1
test "$(kubenav current --get-namespace)" = selected
echo "$KUBECONFIG"
EOF
chmod 700 "$sandbox/selected-shell"
selected=$(SHELL=/nonexistent kubenav shell alpha --shell "$sandbox/selected-shell" -n selected)
[[ -n $selected && ! -e $selected ]]
selected=$(SHELL="$sandbox/selected-shell" kubenav shell alpha -n selected)
[[ -n $selected && ! -e $selected ]]
if kubenav shell alpha --shell "$sandbox/alpha.yaml"; then exit 1; fi
[[ -z $(find "$sandbox" -name 'kubenav-*' -type d -mindepth 1 -print) ]]
kubenav run alpha -- zsh -fc '
    set -eu
    source "$1"
    print -r -- "$KUBECONFIG" > "$2/edited.copy"
    print -r -- "# valid external edit" >> "$KUBECONFIG"
    kubenav current -o json | grep -Eq "\"scope\"[[:space:]]*:[[:space:]]*\"run\""
    kubenav ns private
    [[ $(kubenav current --get-namespace) == private ]]
    unset KUBENAV_SESSION
    if kn beta || kubenav ns other || kubenav shell beta || kubenav run beta -- true; then exit 1; fi
    if [[ ${KUBECONFIG:h}/CONFIG -ef $KUBECONFIG ]]; then
        if KUBECONFIG="${KUBECONFIG:h}/CONFIG" kn beta; then exit 1; fi
    fi
    ln "$KUBECONFIG" "$2/hard-link"
    ln -s "$KUBECONFIG" "$2/soft-link"
    for alias_path in "$2/hard-link" "$2/soft-link" "$2/global.yaml:$2/hard-link"; do
        if KUBECONFIG="$alias_path" kn beta; then exit 1; fi
    done
    rm "$2/hard-link" "$2/soft-link"
    [[ $(kubenav current --get-namespace) == private ]]
    print -r -- "# edited again" >> "$KUBECONFIG"
    touch "${KUBECONFIG:h}/other"
' child "$plugin" "$sandbox"
edited=$(<"$sandbox/edited.copy")
[[ ! -e $edited && -e ${edited:h}/other && $(readlink "$HOME/.kube/config") == "$initial" ]]
kubenav run alpha -- true
rc=0
print -r -- n | kubenav rm alpha || rc=$?
[[ $rc == 2 ]]
KUBECONFIG="$sandbox/alpha.yaml" kn beta
[[ $(kubenav current --get-config-name) == beta ]]
kn global
for old in -e --env; do
    if kubenav "$old" alpha || kubenav use "$old" alpha; then exit 1; fi
done
[[ $(readlink "$HOME/.kube/config") == "$initial" ]]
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

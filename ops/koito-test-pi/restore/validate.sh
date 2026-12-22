#!/bin/bash
set -euo pipefail
umask 077
ulimit -c 0
cd -- "$(dirname -- "$0")/../../.."
ops=ops/koito-test-pi/restore
[[ $# == 1 && ( $1 == --local || $1 == --pi2 ) ]] || {
  echo "Usage: $0 --local | --pi2" >&2
  exit 2
}
work=$(mktemp -d /tmp/koito-restore.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
echo 'Building the pinned helper and synthetic fixtures offline…'
bash "$ops/prepare.sh" "$work" "$1"
cp "$ops"/{validate,pi}.py "$work/bundle/"
if [[ $1 == --local ]]; then
  python3 -I -S -B -u "$work/bundle/validate.py" --local
  exit
fi
# Two channels, one short-lived authenticated connection. No agent forwarding.
[[ -t 0 && -t 1 ]]
tar -C "$work/bundle" -czf "$work/input.tgz" .
sum=$(sha256sum "$work/input.tgz" | cut -d' ' -f1)
remote=(ssh -o StrictHostKeyChecking=yes -o UpdateHostKeys=no -o ForwardAgent=no
  -o ClearAllForwardings=yes -o ControlMaster=auto -o ControlPersist=15s
  -o ControlPath="$work/socket" -o ConnectTimeout=10)
target=jason@192.168.178.55
identity='test "$(id -un)" = jason && test "$(hostname)" = pi-4-node-02 && test "$(uname -m)" = aarch64 || exit 1'
echo "Staging the synthetic bundle on Pi #2 · SHA-256 $sum"
path=$("${remote[@]}" -T "$target" "set -eu; $identity;"'
  umask 077
  dir=$(mktemp -d /tmp/koito-68.XXXXXXXX)
  trap '\''rm -rf -- "$dir"'\'' EXIT
  cat > "$dir/input.tgz"
  printf "%s" "$dir"
  trap - EXIT' < "$work/input.tgz")
[[ $path =~ ^/tmp/koito-68\.[[:alnum:]]{8}$ ]]
"${remote[@]}" -t "$target" "set -eu; $identity; dir='$path'; sum='$sum';"'
  umask 077
  ulimit -c 0
  test ! -L "$dir" && test "$(stat -c %u:%a "$dir")" = "$(id -u):700" || exit 1
  cd "$dir"
  trap '\''rm -rf -- "$dir"'\'' EXIT
  printf "%s  input.tgz\n" "$sum" | sha256sum -c -
  tar -xzf input.tgz
  sudo -v
  timeout --foreground -k 45s 600s python3 -I -S -B -u validate.py --pi2'

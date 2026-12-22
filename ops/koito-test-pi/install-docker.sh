#!/usr/bin/env bash
set -euo pipefail

fail() {
  printf '%s\n' "$*" >&2
  exit 1
}

test "$(hostname)" = pi-4-node-02 || fail 'Run this on pi-4-node-02.'
read -r _ _ server_address _ <<< "${SSH_CONNECTION:-}"
test "$server_address" = 192.168.178.55 || fail 'Connect to the approved Pi #2 address over SSH.'
model=$(tr -d '\000' </proc/device-tree/model)
[[ "$model" == 'Raspberry Pi 4 Model B'* ]] || fail 'The hardware model does not match Pi #2.'
[[ "$(uname -m)" == aarch64 && "$(dpkg --print-architecture)" == arm64 && "$(getconf LONG_BIT)" == 64 ]] ||
  fail 'This installer requires native 64-bit ARM Debian.'
grep -qx 'ID=debian' /etc/os-release && grep -qx 'VERSION_CODENAME=trixie' /etc/os-release ||
  fail 'This installer requires Debian 13 Trixie.'

sudo -v

umask 077
apt_check=$(mktemp -d)
trap 'rm -rf -- "$apt_check"' EXIT
mkdir "$apt_check/gnupg"
repository=https://download.docker.com/linux/debian
key_path=/etc/apt/keyrings/docker.asc
source_path=/etc/apt/sources.list.d/docker.sources

curl --proto '=https' -fsS --max-time 30 "$repository/gpg" -o "$apt_check/docker.asc"
fingerprint=$(gpg --homedir "$apt_check/gnupg" --batch --with-colons --show-keys "$apt_check/docker.asc" |
  awk -F: '$1 == "pub" {primary=1; next} primary && $1 == "fpr" {print $10; primary=0}')
test "$fingerprint" = 9DC858229FC7DD38854AE2D88D81803C0EBFCD88 ||
  fail 'The Docker APT key fingerprint does not match.'
gpg --homedir "$apt_check/gnupg" --batch --dearmor -o "$apt_check/docker.gpg" "$apt_check/docker.asc"
curl --proto '=https' -fsS --max-time 30 "$repository/dists/trixie/InRelease" -o "$apt_check/InRelease"
gpgv --keyring "$apt_check/docker.gpg" "$apt_check/InRelease"
grep -qx 'Suite: trixie' "$apt_check/InRelease" || fail 'The signed APT suite is not Trixie.'
grep -Eq '^Architectures: .*\barm64\b' "$apt_check/InRelease" ||
  fail 'ARM64 is absent from the signed APT release.'

cat > "$apt_check/docker.sources" <<'APT_SOURCE'
Types: deb
URIs: https://download.docker.com/linux/debian
Suites: trixie
Components: stable
Architectures: arm64
Signed-By: /etc/apt/keyrings/docker.asc
APT_SOURCE

# Permit a retry with the same repository configuration after an interrupted install.
for path in "$key_path" "$source_path"; do
  test ! -L "$path" || fail "Review unexpected symlink $path."
  if [[ -e "$path" ]]; then
    [[ -f "$path" ]] && cmp -s "$path" "$apt_check/${path##*/}" ||
      fail "Review conflicting APT configuration at $path."
  fi
done
legacy_source=/etc/apt/sources.list.d/docker.list
[[ ! -e "$legacy_source" && ! -L "$legacy_source" ]] ||
  fail "Review the existing Docker APT source at $legacy_source."
if [[ ! -d /etc/apt/keyrings ]]; then
  sudo install -d -m 0755 /etc/apt/keyrings
fi
if [[ ! -e "$key_path" ]]; then
  sudo install -m 0644 "$apt_check/docker.asc" "$key_path"
fi
if [[ ! -e "$source_path" ]]; then
  sudo install -m 0644 "$apt_check/docker.sources" "$source_path"
fi

sudo apt-get -o APT::Update::Error-Mode=any update

docker_package_version() {
  local package=$1 pattern=$2 available version best=''
  available=$(apt-cache madison "$package" |
    awk -v pattern="$pattern" '$3 ~ pattern && $5 == "https://download.docker.com/linux/debian" &&
      $6 == "trixie/stable" && $7 == "arm64" {print $3}')
  while IFS= read -r version; do
    if [[ -n "$version" ]] && { [[ -z "$best" ]] || dpkg --compare-versions "$version" gt "$best"; }; then
      best=$version
    fi
  done <<< "$available"
  [[ -n "$best" ]] || fail "No matching official Trixie ARM64 package for $package."
  printf '%s\n' "$best"
}

engine=$(docker_package_version docker-ce '.')
cli=$(docker_package_version docker-ce-cli '.')
containerd=$(docker_package_version containerd.io '.')
compose=$(docker_package_version docker-compose-plugin '^2[.]')
[[ "$engine" == "$cli" ]] || fail 'The official Docker Engine and CLI versions differ.'
dpkg --compare-versions "${engine#*:}" ge 28.0.0 ||
  fail 'The loopback-only TEST plan requires Docker Engine 28.0.0 or later.'

packages=("docker-ce=$engine" "docker-ce-cli=$cli" "containerd.io=$containerd" "docker-compose-plugin=$compose")
sudo apt-get -s --no-install-recommends --no-remove install "${packages[@]}" > "$apt_check/plan"
cat "$apt_check/plan"
if grep -Eq '^Remv |^Inst [^ ]+ \[' "$apt_check/plan"; then
  fail 'APT proposed removals or changes to installed packages. Review the plan before proceeding.'
fi
sudo apt-get --no-install-recommends --no-remove install "${packages[@]}"

sudo systemctl enable --now docker.service
systemctl is-enabled docker.service
systemctl is-active docker.service

docker_cli=(sudo docker --host unix:///var/run/docker.sock)
"${docker_cli[@]}" version
server_platform=$("${docker_cli[@]}" version --format '{{.Server.Os}}/{{.Server.Arch}}')
[[ "$server_platform" == linux/arm64 ]] || fail "Unexpected Docker server platform: $server_platform."
compose_installed=$("${docker_cli[@]}" compose version --short)
[[ "${compose_installed#v}" == 2.* ]] || fail "Expected Compose v2, got $compose_installed."
"${docker_cli[@]}" compose version
"${docker_cli[@]}" info --format 'daemon={{.OSType}}/{{.Architecture}} root={{.DockerRootDir}} cgroups={{.CgroupVersion}} memory={{.MemoryLimit}} swap={{.SwapLimit}}'

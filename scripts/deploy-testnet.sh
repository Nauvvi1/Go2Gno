#!/usr/bin/env bash
# Explicit opt-in; no wallet secret is accepted or stored by the web app.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ $# != 2 ]]; then echo "Usage: $0 <gnokey-key-name> <registered-namespace-or-g1-address>" >&2; exit 1; fi
key=$1; namespace=$2
[[ "$namespace" =~ ^[a-z][a-z0-9_]*$ ]] || { echo "Invalid namespace" >&2; exit 1; }
command -v gnokey >/dev/null; command -v gno >/dev/null
pkg="gno.land/p/$namespace/go2gno_compat"
work=$(mktemp -d); trap 'rm -rf "$work"' EXIT
cp gno/compat/*.gno "$work/"
printf 'module = "%s"\ngno = "0.9"\n' "$pkg" > "$work/gnomod.toml"
(cd "$work" && gno lint . && gno test .)
rpc=https://rpc.onyx.testnets.gno.land:443
printf 'Target: Onyx (onyx-1)\nPackage: %s\nKey: %s\nThis spends testnet gas and may lock a storage deposit.\n' "$pkg" "$key"
read -r -p 'Type DEPLOY to broadcast: ' response
[[ "$response" == DEPLOY ]] || exit 1
gnokey maketx addpkg -pkgpath "$pkg" -pkgdir "$work" -gas-fee "${GAS_FEE:-10000ugnot}" -gas-wanted "${GAS_WANTED:-10000000}" -chainid onyx-1 -remote "$rpc" -broadcast "$key" | tee testnet-deployment.txt
printf '\nCheck activation with:\n  gnokey query vm/qpkgmeta_json -data "%s" -remote "%s"\n' "$pkg" "$rpc"

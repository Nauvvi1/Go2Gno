#!/usr/bin/env bash
# Re-run the public migration corpus using the currently checked-out converter.
# Conversion does not execute downloaded source. Optional --validate uses Docker.
set -u
cd "$(dirname "$0")/.." || exit 1
out="${1:-qa-runs/$(date -u +%Y%m%dT%H%M%SZ)}"
shift 2>/dev/null || true
if [[ -e "$out" ]]; then echo "Choose a new results directory: $out" >&2; exit 1; fi
mkdir -p "$out" || exit 1
out="$(cd "$out" && pwd)"
go build -o "$out/go2gno" ./cmd/go2gno || exit 1
repos=(iancoleman/strcase tidwall/pretty dustin/go-humanize gosimple/slug shopspring/decimal google/uuid tidwall/gjson cespare/xxhash deckarep/golang-set tidwall/btree samber/lo stretchr/testify spf13/cobra go-resty/resty Masterminds/sprig)
for repo in "${repos[@]}"; do
  name="${repo//\//_}"
  printf '\n%s\n' "$repo"
  if "$out/go2gno" convert "$@" -out "$out/$name" "https://github.com/$repo" > "$out/$name.log" 2>&1; then
    echo 'Conversion finished without reported errors.'
  elif [[ -f "$out/$name/go2gno-report.json" ]]; then
    echo 'Manual review required; report saved.'
  else
    echo 'Import/conversion failed; see log.'
  fi
  tail -n 2 "$out/$name.log"
done
printf '\nReports: %s\n' "$out"

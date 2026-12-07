#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ $# != 1 && $# != 2 ]]; then echo "Usage: $0 VERCEL_TEAM_SLUG [VERCEL_PROJECT_SLUG]" >&2; exit 2; fi
team=$1; project=${2:-go2gno}
for s in "$team" "$project"; do [[ $s =~ ^[a-zA-Z0-9][a-zA-Z0-9_-]*$ ]] || { echo 'Invalid Vercel slug' >&2; exit 2; }; done
# The GitHub username is not necessarily the Vercel team slug. The linked
# project must be the one serving go2gno.vercel.app.
npx --yes vercel@latest vcr login docker
ref="vcr.vercel.com/$team/$project/go2gno-gno:v1.8.1"
docker buildx build --platform linux/amd64 --provenance=false --sbom=false --push --tag "$ref" --file deploy/sandbox/Dockerfile deploy/sandbox
printf '\nPublished %s\nWait until the registry image is Ready, then set GO2GNO_SANDBOX_IMAGE=go2gno-gno:v1.8.1 in the linked Vercel project.\n' "$ref"

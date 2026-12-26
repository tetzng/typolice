#!/usr/bin/env bash
# Check an approved v0.1.0 download against a separate, trusted checkout.
set -euo pipefail

tag=v0.1.0
repo=tetzng/typolice
commit=${1:?Pass the approved commit ID}
source_dir=${2:?Pass a fresh asset directory}
[[ "$commit" =~ ^[0-9a-f]{40}$ && "$(git rev-parse HEAD)" == "$commit" ]]
[[ "$(git rev-parse --verify "refs/tags/$tag^{commit}")" == "$commit" ]]
source_dir=$(cd "$source_dir" && pwd)
files=(checksums.txt typolice.rb metadata.json)
for os in darwin linux windows; do
  extension=tar.gz
  if [[ "$os" == windows ]]; then extension=zip; fi
  for arch in amd64 arm64; do
    archive="typolice_${tag#v}_${os}_${arch}.$extension"
    files+=("$archive" "$archive.sbom.json")
  done
done

scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
git clone -c core.autocrlf=false --quiet --local --no-hardlinks . "$scratch/src"
cd "$scratch/src"
git checkout --quiet --detach "$commit"
mkdir -p dist/homebrew/Casks
for name in "${files[@]}"; do
  [[ -f "$source_dir/$name" && ! -L "$source_dir/$name" ]]
  cp "$source_dir/$name" "dist/$name"
  gh attestation verify "dist/$name" --repo "$repo" \
    --bundle "$source_dir/attestation.json" --deny-self-hosted-runners \
    --signer-workflow "$repo/.github/workflows/release.yml" \
    --source-ref "refs/tags/$tag" --source-digest "$commit"
done
mv dist/typolice.rb dist/homebrew/Casks/typolice.rb
unset GH_TOKEN GITHUB_TOKEN
python3 scripts/check-release.py --version "$tag"

#!/usr/bin/env bash
# Signs the draft of a release, so that Strongroom offers it to its users:
#
#   build/sign.sh v2.1.0 ~/.ssh/strongroom-release
#
# The key never leaves your computer. Before it signs, this looks whether GitHub
# has built every file from the tag.
set -euo pipefail

tag=${1:?the tag of the release is missing} key=${2:?the file with your key is missing}
repo=IstvanCsVarga/strongroom
signers=$(cd "$(dirname "$0")/.." && pwd)/internal/update/signers
key=$(cd "$(dirname "$key")" && pwd)/$(basename "$key")
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "$tag is not a version such as v2.1.0" >&2; exit 1; }

cd "$(mktemp -d)"
echo "Downloading $tag to $PWD"
gh release download "$tag" --repo "$repo"

for file in *; do
  case $file in
    SHA256SUMS) continue ;;
    Strongroom-"${tag#v}"[.-]* | strongroom_"${tag#v}"_*) ;;
    *) echo "$file does not belong to $tag" >&2; exit 1 ;;
  esac
  grep -qF "$(shasum -a 256 "$file")" SHA256SUMS || { echo "The checksum of $file is wrong" >&2; exit 1; }
  gh attestation verify "$file" --repo "$repo" --source-ref "refs/tags/$tag" --signer-workflow "$repo/.github/workflows/release.yml" >/dev/null
  echo "$file: GitHub has built it from $tag"
done
[[ $(wc -l < SHA256SUMS) -eq $(($(ls | wc -l) - 1)) ]] || { echo "SHA256SUMS lists files that are not there" >&2; exit 1; }

ssh-keygen -Y sign -f "$key" -n strongroom-release SHA256SUMS
# As the app will do it. If your key is not in the app, nobody would be told.
ssh-keygen -Y verify -f "$signers" -I strongroom -n strongroom-release -s SHA256SUMS.sig < SHA256SUMS
gh release upload "$tag" SHA256SUMS.sig --repo "$repo"
echo "Signed. Try the files in $PWD, then publish the draft."

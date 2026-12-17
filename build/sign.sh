#!/usr/bin/env bash
# Signs the draft of a release, so that Strongroom offers it to its users:
#
#   build/sign.sh v2.1.0 ~/.ssh/strongroom-release
#
# The key never leaves your computer. Before it signs, this looks whether GitHub
# has built every file from the commit that you have tagged, and whether the list
# has these files and no others.
set -euo pipefail

tag=${1:?the tag of the release is missing} key=${2:?the file with your key is missing}
repo=IstvanCsVarga/strongroom
clone=$(cd "$(dirname "$0")/.." && pwd)
key=$(cd "$(dirname "$key")" && pwd)/$(basename "$key")
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "$tag is not a version such as v2.1.0" >&2; exit 1; }
# From your clone, because whoever takes over the repository can move its tags.
commit=$(git -C "$clone" rev-parse --verify "refs/tags/$tag^{commit}")

folder=$(mktemp -d)
git -C "$clone" show "$commit:internal/update/signers" > "$folder/signers"
mkdir "$folder/files"
cd "$folder/files"
echo "Downloading $tag to $PWD"
gh release download "$tag" --repo "$repo"

sums=
for file in *; do
  case $file in
    SHA256SUMS) continue ;;
    Strongroom-"${tag#v}"[.-]* | strongroom_"${tag#v}"_*) ;;
    *) echo "$file does not belong to $tag" >&2; exit 1 ;;
  esac
  gh attestation verify "$file" --repo "$repo" --source-ref "refs/tags/$tag" --source-digest "$commit" --signer-workflow "$repo/.github/workflows/release.yml" >/dev/null
  echo "$file: GitHub has built it from $tag, $commit"
  sums+=$(shasum -a 256 "$file")$'\n'
done
diff <(sort <<< "${sums%$'\n'}") <(sort SHA256SUMS) || { echo "SHA256SUMS is not the list of these files" >&2; exit 1; }

ssh-keygen -Y sign -f "$key" -n strongroom-release SHA256SUMS
# As the app will do it. If your key is not in the app, nobody would be told.
ssh-keygen -Y verify -f "$folder/signers" -I strongroom -n strongroom-release -s SHA256SUMS.sig < SHA256SUMS
gh release upload "$tag" SHA256SUMS.sig --repo "$repo"
echo "Signed. Try the files in $PWD, then publish the draft."

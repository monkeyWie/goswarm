#!/usr/bin/env bash
# Use an isolated context containing only verified Linux packages and public files.
set -euo pipefail
version=${1:?version required}
packages=${2:?archive directory required}
mode=${3:-test}
image=liwei2633/goswarm-server
platforms=(linux/amd64 linux/arm64 linux/386 linux/arm/v7)
context=$(mktemp -d)
trap 'rm -rf "$context"' EXIT
mkdir "$context/data"
cp LICENSE "$context/"
cp "${SSL_CERT_FILE:-/etc/ssl/certs/ca-certificates.crt}" "$context/ca-certificates.crt"
for platform in "${platforms[@]}"; do
  arch=${platform#linux/}
  name="goswarm-server-$version-linux-${arch%/v7}.tar.gz"
  (cd "$packages" && sha256sum --check --strict "$name.sha256")
  cp "$packages/$name" "$context/"
done
build=(docker buildx build --file deploy/service/Dockerfile.release --build-arg "VERSION=$version")
case "$mode" in
  test)
    for platform in "${platforms[@]}"; do
      arch=${platform#linux/}
      tag="goswarm-server:ci-${arch%/v7}"
      "${build[@]}" --load --platform "$platform" --tag "$tag" "$context"
      test "$(docker image inspect --format '{{.Os}}/{{.Architecture}} {{.Config.User}}' "$tag")" = "linux/${arch%/v7} 65532:65532"
      docker run --rm --platform "$platform" "$tag" --version | grep -Fx "goswarm-server $version"
    done
    ;;
  publish)
    if [[ "$GITHUB_REPOSITORY" != monkeyWie/goswarm || "$GITHUB_EVENT_NAME" != release || "$GITHUB_REF" != "refs/tags/v$version" ]] ||
       ! jq -e --arg tag "v$version" '.action == "published" and .release.tag_name == $tag and .release.draft == false' "$GITHUB_EVENT_PATH" >/dev/null; then
      echo "Docker Hub publication requires the matching upstream release publication." >&2
      exit 1
    fi
    # Read current asset digests from the release API, including on a job rerun.
    release=$(gh api "repos/$GITHUB_REPOSITORY/releases/tags/v$version")
    jq -e --slurpfile event "$GITHUB_EVENT_PATH" '.id == $event[0].release.id and .draft == false' <<< "$release" >/dev/null
    for arch in amd64 arm64; do
      name="goswarm-server-$version-linux-$arch.tar.gz"
      digest=$(jq -er --arg name "$name" '.assets[] | select(.name == $name and .state == "uploaded") | .digest' <<< "$release")
      [[ "$digest" == "sha256:$(sha256sum "$context/$name" | cut -d ' ' -f 1)" ]] || {
        echo "Docker archive differs from release asset $name" >&2
        exit 1
      }
    done
    tags=(--tag "$image:v$version")
    if [[ "$version" != *-* ]] && jq -e '.prerelease == false' <<< "$release" >/dev/null; then
      latest=$(gh api "repos/$GITHUB_REPOSITORY/releases/latest" --jq .tag_name)
      if [[ "$latest" == "v$version" ]]; then
        tags+=(--tag "$image:latest")
      fi
    fi
    list=$(IFS=,; echo "${platforms[*]}")
    "${build[@]}" --platform "$list" "${tags[@]}" --push "$context"
    docker buildx imagetools inspect "$image:v$version"
    ;;
  *) exit 2 ;;
esac

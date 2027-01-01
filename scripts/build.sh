#!/bin/sh
set -eu
# Only provider names enter the client. OAuth credentials belong to the service.
build_goswarm_client() {
  nsgo_social=
  if [ "${GOSWARM_GOOGLE_LOGIN:-}" = true ]; then
    nsgo_social=google
  fi
  if [ "${GOSWARM_GITHUB_LOGIN:-}" = true ]; then
    nsgo_social=${nsgo_social:+$nsgo_social,}github
  fi
  hubui=github.com/monkeyWie/goswarm/clients/nsgo/hubui
  flags="-X=$hubui.socialLoginProviders=$nsgo_social"
  if [ "${GOSWARM_UPDATE_PREVIEW:-}" = true ]; then
    flags="$flags -X=$hubui.updatePreviewBuild=true"
  fi
  if [ "${GOSWARM_SITE_CONSOLE:-}" = true ]; then
    flags="$flags -X=$hubui.siteConsole=true"
  fi
  # NSGo 0.8 leaves the Mac app unsigned by default. Preserve ad hoc signing
  # for our DMG without overriding an explicit identity or mobile profile.
  case "${exec_target:-macos}" in
    *macos*)
      ad_hoc=true
      for argument in "$@"; do
        case "$argument" in
          -sign|-sign=*|--sign|--sign=*|-profile|-profile=*|--profile|--profile=*) ad_hoc=false ;;
        esac
      done
      if [ "$ad_hoc" = true ]; then
        set -- "$@" -sign -
      fi
      ;;
  esac
  go tool nsgo build "$@" -ldflags "$flags"
}

goswarm_root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
nsgo_client_dir="$goswarm_root/clients/nsgo"
nsgo_invocation_dir=$PWD
cd "$nsgo_client_dir"
# Older NSGo builds left generated notices-*.go files under .nsgo/, which the
# license collector picks up as NOTICE documents on Windows builds.
rm -f .nsgo/notices-*.go
nsgo_python=python3
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*)
    # Native Windows go.exe cannot exec POSIX #!/bin/sh wrappers directly.
    nsgo_exec_dir=$(mktemp -d "${TMPDIR:-/tmp}/goswarm-nsgo-toolexec.XXXXXX")
    trap 'rm -rf "$nsgo_exec_dir"' EXIT HUP INT TERM
    nsgo_exec_wrapper="$nsgo_exec_dir/toolexec.exe"
    GOWORK=off go build -o "$nsgo_exec_wrapper" "$goswarm_root/scripts/go-toolexec.go"
    if command -v cygpath >/dev/null 2>&1; then
      nsgo_exec_wrapper=$(cygpath -m "$nsgo_exec_wrapper")
    fi
    if ! python3 --version >/dev/null 2>&1; then
      nsgo_python=python
    fi
    ;;
  *)
    # A temporary path avoids GOFLAGS quoting problems if the checkout has spaces.
    nsgo_exec_wrapper=$(mktemp /tmp/goswarm-nsgo-toolexec.XXXXXX)
    trap 'rm -f "$nsgo_exec_wrapper"' EXIT HUP INT TERM
    cp "$goswarm_root/scripts/go-toolexec.sh" "$nsgo_exec_wrapper"
    chmod +x "$nsgo_exec_wrapper"
    ;;
esac
export GOWORK=off
export GOFLAGS="${GOFLAGS:-} -toolexec=$nsgo_exec_wrapper"
if [ "$#" -gt 0 ]; then
  exec_target=$1
  shift
  # Preserve the regular NSGo release layout; Android then adds the host using
  # the framework's public embedding APIs and re-signs with the same key, and
  # Windows packages the bundle with Inno Setup 6 (LZMA2).
  nsgo_output="$goswarm_root/dist"
  nsgo_version=
  nsgo_build_number=
  nsgo_installers=true
  nsgo_prev=
  for nsgo_arg in "$@"; do
    case "$nsgo_prev" in
      -output) nsgo_output=$nsgo_arg ;;
      -version) nsgo_version=$nsgo_arg ;;
      -build-number) nsgo_build_number=$nsgo_arg ;;
      -installers) nsgo_installers=$nsgo_arg ;;
    esac
    case "$nsgo_arg" in
      -output=*) nsgo_output=${nsgo_arg#-output=} ;;
      -version=*) nsgo_version=${nsgo_arg#-version=} ;;
      -build-number=*) nsgo_build_number=${nsgo_arg#-build-number=} ;;
      -installers=*) nsgo_installers=${nsgo_arg#-installers=} ;;
    esac
    nsgo_prev=$nsgo_arg
  done
  # Interpret an explicit relative output from the caller's directory, before
  # entering the separate NSGo module. The default always belongs to the repo.
  case "$nsgo_output" in /*|[A-Za-z]:/*|[A-Za-z]:\\*) ;; *) nsgo_output="$nsgo_invocation_dir/$nsgo_output" ;; esac
  export GOSWARM_BUILD_VERSION="$nsgo_version" GOSWARM_BUILD_NUMBER="$nsgo_build_number"
  build_goswarm_client -target "$exec_target" "$@" -output "$nsgo_output"
  case "$exec_target" in *web*) node "$goswarm_root/scripts/platform/sqlite-worker.mjs" "$nsgo_output";; esac
  case "$exec_target" in *android*) "$nsgo_python" "$goswarm_root/scripts/build-android-host.py" --targets "$exec_target" --output "$nsgo_output";; esac
  if [ "$nsgo_installers" != false ]; then
    case "$exec_target" in *windows*) "$nsgo_python" "$goswarm_root/scripts/build-windows-installer.py" --targets "$exec_target" --output "$nsgo_output";; esac
  fi
else
  build_goswarm_client -output "$goswarm_root/dist"
  node "$goswarm_root/scripts/platform/sqlite-worker.mjs" "$goswarm_root/dist"
  "$nsgo_python" "$goswarm_root/scripts/build-android-host.py" --targets android_arm64 --output "$goswarm_root/dist"
  "$nsgo_python" "$goswarm_root/scripts/build-windows-installer.py" --targets windows_x64 --output "$goswarm_root/dist"
fi

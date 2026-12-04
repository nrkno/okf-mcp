#!/usr/bin/env bash
# Shared GitHub/GitLab entry point. Build the selected action revision, never
# the caller's Go module. The caller needs Bash, Linux, and the go.mod toolchain.
set -Eeuo pipefail

build_dir=''
child_pid=''
output_file=''
native_result=''

fail() {
  # Diagnostics are fixed strings: untrusted input cannot create CI commands.
  printf 'OKF validation setup: %s\n' "$1" >&2
  exit 2
}

within() {
  [[ "$1" == "$2" || "$1" == "${2%/}/"* ]]
}

stop_child_group() {
  [[ -n "$child_pid" ]] || return 0
  # setsid gives each build/validator its own group, including descendants.
  # The PID fallback covers interruption before setsid establishes the group.
  kill -TERM -- "-$child_pid" 2>/dev/null || kill -TERM "$child_pid" 2>/dev/null || true
  for _ in {1..20}; do
    kill -0 -- "-$child_pid" 2>/dev/null || break
    sleep 0.05
  done
  kill -KILL -- "-$child_pid" 2>/dev/null || true
  wait "$child_pid" 2>/dev/null || true
  child_pid=''
}

replay_diagnostics() {
  local line
  while IFS= read -r line || [[ -n "$line" ]]; do
    line=${line//$'\r'/\\r}
    line=${line//::/: :}
    line=${line//\#\#\[/# #[}
    printf 'OKF %s: %s\n' "$2" "$line" >&2 || return 1
  done < "$1"
}

finish() {
  # Until the validator returns, every failure is incomplete, including an
  # unexpected shell failure. Only a native validation finding can mean exit 1.
  local result=2
  case "$native_result" in
    0|1|2) result=$native_result ;;
  esac
  trap - EXIT HUP INT TERM
  stop_child_group
  if [[ -n "$build_dir" ]]; then
    rm -rf -- "$build_dir" || result=2
  fi
  if [[ -n "$output_file" ]]; then
    printf 'exit-code=%s\n' "$result" >> "$output_file" || result=2
  fi
  exit "$result"
}

trap finish EXIT
trap 'native_result=2; exit 2' HUP INT TERM

[[ "$(uname -s)" == Linux ]] || fail 'only Linux runners are supported'
command -v setsid >/dev/null || fail 'setsid from util-linux is required'
[[ -n "${OKF_SOURCE_DIR:-}" && -n "${OKF_WORKSPACE:-}" ]] || fail 'source and workspace directories are required'
source_dir=$(cd -- "$OKF_SOURCE_DIR" 2>/dev/null && pwd -P) || fail 'source directory is unavailable'
workspace=$(cd -- "$OKF_WORKSPACE" 2>/dev/null && pwd -P) || fail 'workspace directory is unavailable'

# The runner-provided output file is the only persistent write besides normal
# external Go caches. Reject symlinks and files in the caller workspace.
if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
  [[ -f "$GITHUB_OUTPUT" && ! -L "$GITHUB_OUTPUT" ]] || fail 'output destination must be an existing regular file'
  output_path=$(realpath -- "$GITHUB_OUTPUT" 2>/dev/null) || fail 'output destination is unavailable'
  if within "$output_path" "$workspace"; then
    fail 'output destination must be outside the caller workspace'
  fi
  output_file=$output_path
fi

case "${OKF_MODE-all}" in
  all) mode_flag=--validate ;;
  documents) mode_flag=--validate-docs ;;
  profile) mode_flag=--validate-profile ;;
  graph) mode_flag=--validate-graph ;;
  *) fail 'mode must be all, documents, profile, or graph' ;;
esac
case "${OKF_ENABLE_HIDDEN-false}" in
  true|false) ;;
  *) fail 'enable-hidden must be true or false' ;;
esac
case "${OKF_REQUIRE_PROFILE-true}" in
  true|false) ;;
  *) fail 'require-profile must be true or false' ;;
esac

exclude_dirs=()
if [[ -n "${OKF_EXCLUDE_DIRS:-}" ]]; then
  case "$OKF_EXCLUDE_DIRS" in
    *$'\r'*|*$'\n'*|,*|*,|*,,*) fail 'exclude-dirs must contain nonempty comma-separated names' ;;
  esac
  IFS=, read -r -a exclude_dirs <<< "$OKF_EXCLUDE_DIRS"
fi

working_dir=$(cd -- "$workspace" 2>/dev/null && cd -- "${OKF_WORKING_DIRECTORY-.}" 2>/dev/null && pwd -P) || fail 'working directory is unavailable'
within "$working_dir" "$workspace" || fail 'working directory must stay inside the caller workspace'
if [[ -n "${OKF_PROFILE:-}" ]]; then
  profile_path=$OKF_PROFILE
  [[ "$profile_path" == /* ]] || profile_path="$working_dir/$profile_path"
  profile_resolved=$(realpath -m -- "$profile_path" 2>/dev/null) || fail 'profile path cannot be resolved'
  within "$profile_resolved" "$workspace" || fail 'profile path must stay inside the caller workspace'
fi

[[ -f "$source_dir/go.mod" && -f "$source_dir/cmd/okf-mcp/main.go" ]] || fail 'source checkout is incomplete'
go_command=$(type -P go) || fail 'Go is unavailable'
go_command=$(realpath -- "$go_command" 2>/dev/null) || fail 'Go executable cannot be resolved'
if within "$go_command" "$workspace"; then
  fail 'Go executable must be provided by the runner, outside the caller workspace'
fi

# Caller go.work, GOFLAGS, persisted Go configuration and cross-compilation
# settings must not change what is built or execute caller-supplied build tools.
go_env=(env -u GOOS -u GOARCH -u GOROOT -u GOEXPERIMENT -u GOTMPDIR GOENV=off GO111MODULE=on GOFLAGS= GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=0)
for cache_name in GOCACHE GOMODCACHE; do
  cache_path=$("${go_env[@]}" "$go_command" env "$cache_name") || fail 'Go cache configuration is unavailable'
  [[ -n "$cache_path" && "$cache_path" != off ]] || fail 'Go caches must be enabled outside the caller workspace'
  cache_path=$(realpath -m -- "$cache_path" 2>/dev/null) || fail 'Go cache path cannot be resolved'
  if within "$cache_path" "$workspace"; then
    fail 'Go caches must stay outside the caller workspace'
  fi
done

temp_root=${RUNNER_TEMP:-${TMPDIR:-/tmp}}
temp_root=$(cd -- "$temp_root" 2>/dev/null && pwd -P) || fail 'temporary directory is unavailable'
if within "$temp_root" "$workspace"; then
  fail 'temporary directory must stay outside the caller workspace'
fi
umask 077
build_dir=$(mktemp -d "$temp_root/okf-validation.XXXXXXXX") || fail 'cannot create a private build directory'

(
  cd -- "$source_dir"
  exec setsid "${go_env[@]}" TMPDIR="$build_dir" "$go_command" build -mod=readonly -trimpath -buildvcs=false -o "$build_dir/okf-mcp" ./cmd/okf-mcp
) > "$build_dir/build.stderr" 2>&1 &
child_pid=$!
if wait "$child_pid"; then
  stop_child_group
  replay_diagnostics "$build_dir/build.stderr" build || fail 'cannot report build diagnostics'
else
  stop_child_group
  replay_diagnostics "$build_dir/build.stderr" build || true
  fail 'could not build the pinned validator source'
fi

args=("$mode_flag" --path "${OKF_PATH-.}" --format json --timeout "${OKF_TIMEOUT-30s}")
[[ -z "${OKF_PROFILE:-}" ]] || args+=(--profile "$OKF_PROFILE")
[[ "${OKF_REQUIRE_PROFILE-true}" != true ]] || args+=(--require-profile)
[[ "${OKF_ENABLE_HIDDEN-false}" != true ]] || args+=(--enable-hidden)
for name in "${exclude_dirs[@]}"; do
  args+=(--exclude-dir "$name")
done

cd -- "$working_dir" 2>/dev/null || fail 'working directory became unavailable before validation'
setsid "$build_dir/okf-mcp" "${args[@]}" > "$build_dir/report.json" 2> "$build_dir/validator.stderr" &
child_pid=$!
result=0
wait "$child_pid" || result=$?
stop_child_group
replay_diagnostics "$build_dir/validator.stderr" validator || fail 'cannot report validator diagnostics'
# GitHub recognizes legacy ##[commands] even inside JSON strings. JSON Unicode
# escapes keep every decoded report value unchanged while disabling that syntax
# and modern ::commands::. These sequences cannot occur outside JSON strings.
sed -e 's/#/\\u0023/g' -e 's/::/\\u003a\\u003a/g' "$build_dir/report.json" || fail 'cannot emit the validation report'
native_result=$result
exit "$native_result"

#!/usr/bin/env bash
# Real PostgreSQL, Samba and instrumented administrative API.
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.."
ROOT=$PWD
evidence="$ROOT/build/release-evidence/backup-integration"
mkdir -p "$evidence"
rm -f "$evidence/server-coverage.out" "$evidence/server-coverage.out.provenance"
printf 'RUNNING\n' > "$evidence/result.txt"
stage=
stack_started=0
cleanup() {
  result=$?
  trap - EXIT
  set +e
  if (( stack_started )); then
    "${compose[@]}" logs --no-color > "$evidence/containers.log" 2>&1 || true
    "${compose[@]}" down -v --remove-orphans || true
    docker compose --env-file "$compose_env" -p docflow-backup-test -f testing/compose/backup-test.yaml down -v --remove-orphans || true
  fi
  if (( result == 0 )); then
    if ! go tool covdata textfmt -i "$stage/coverage" -o "$stage/server-coverage.out" ||
       [[ ! -s "$stage/server-coverage.out" ]] ||
       [[ "$(DOCFLOW_LOCAL_BUILD=1 go run ./tools/buildmeta identity)" != "$DOCFLOW_SMOKE_BUILD_IDENTITY" ]]; then
      echo 'Cannot publish coverage for this source snapshot' >&2
      result=1
    elif ! python3 tools/merge-go-coverage.py stamp "$run_id" "$DOCFLOW_SMOKE_BUILD_IDENTITY" "$stage/server-coverage.out" ||
         ! mv "$stage/server-coverage.out" "$stage/server-coverage.out.provenance" "$evidence/"; then
      result=1
    fi
  fi
  if [[ -n "$stage" ]]; then rm -rf -- "$stage"; fi
  if (( result == 0 )); then
    printf 'PASS: backup, replacement, reset recovery v4, restored deadline controls.\n' | tee "$evidence/result.txt" || result=1
  fi
  if (( result != 0 )); then
    rm -f "$evidence/server-coverage.out" "$evidence/server-coverage.out.provenance"
    printf 'FAIL: backup integration exited with status %s.\n' "$result" | tee "$evidence/result.txt" >&2
  fi
  exit "$result"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
export GOCACHE=${GOCACHE:-/tmp/go-build-cache}

# Preserve the root development environment after moving Compose files.
compose_env=/dev/null
if [[ -f "$ROOT/.env" ]]; then compose_env="$ROOT/.env"; fi
# Keep backup integration ports separate from ordinary integration tests.
export DOCFLOW_TEST_POSTGRES_PORT=${DOCFLOW_TEST_POSTGRES_PORT:-55433}
export DOCFLOW_TEST_SERVER_PORT=${DOCFLOW_TEST_SERVER_PORT:-58480}
# The host tests and the instrumented server must use the same coverage instrumentation.
DOCFLOW_SMOKE_GO_TOOLCHAIN=$(go env GOVERSION)
export DOCFLOW_SMOKE_GO_TOOLCHAIN
# Embed the same local source identity as development desktop builds.
export DOCFLOW_SMOKE_VERSION
DOCFLOW_SMOKE_VERSION=$(GOCACHE="${GOCACHE:-/tmp/go-build-cache}" go run ./cmd/docflow-server version)
export DOCFLOW_SMOKE_BUILD_IDENTITY
DOCFLOW_SMOKE_BUILD_IDENTITY=$(DOCFLOW_LOCAL_BUILD=1 GOCACHE="${GOCACHE:-/tmp/go-build-cache}" go run ./tools/buildmeta identity)

compose=(docker compose --env-file "$compose_env" -p docflow-backup-integration -f testing/compose/integration.yaml -f testing/compose/backup-integration.yaml --profile smoke)
stage=$(mktemp -d /tmp/docflow-backup-integration.XXXXXXXX)
export DOCFLOW_SMOKE_CONTROL_STATE="$stage/control-state.json"
run_id=${DOCFLOW_INTEGRATION_RUN_ID:-${stage##*/}}
mkdir -p "$stage/remote" "$stage/coverage"
chmod 755 "$stage/remote"
chmod 777 "$stage/coverage"
export DOCFLOW_SMOKE_KEY_FILE="$stage/settings-key" DOCFLOW_SMOKE_ARCHIVE_DIR="$stage/remote"
export DOCFLOW_INTEGRATION_COVERAGE_DIR="$stage/coverage"
python3 -c 'import base64; print(base64.b64encode(bytes(range(32))).decode())' > "$DOCFLOW_SMOKE_KEY_FILE"
chmod 644 "$DOCFLOW_SMOKE_KEY_FILE"
stack_started=1
docker compose --env-file "$compose_env" -p docflow-backup-test -f testing/compose/backup-test.yaml up -d --build
export DOCFLOW_INTEGRATION_DSN="postgres://docflow_integration:docflow_integration@127.0.0.1:$DOCFLOW_TEST_POSTGRES_PORT/docflow_test_outbox?sslmode=disable"
export DOCFLOW_INTEGRATION_SERVER_URL=http://127.0.0.1:$DOCFLOW_TEST_SERVER_PORT
"${compose[@]}" up -d --build --wait
DOCFLOW_INTEGRATION_SMB_HOST=127.0.0.1 DOCFLOW_INTEGRATION_SMB_PORT=5445 DOCFLOW_INTEGRATION_SMB_SHARE=backups DOCFLOW_INTEGRATION_SMB_USER=docflow DOCFLOW_INTEGRATION_SMB_PASSWORD=integration-password go test ./internal/server/backup/smb -run Integration -count=1 -v | tee "$evidence/smb-lock.log"
# Fresh server has applied the ordinary embedded migrations.
go test ./internal/server -run '^TestBuiltServerControlsIntegration$' -count=1 -v | tee "$evidence/api-seed.log"
go test ./internal/server -run '^TestBuiltServerBackupIntegration$' -count=1 -v | tee "$evidence/server-backup.log"
go test ./internal/server -run '^TestBuiltAdminRestoreIntegration$' -count=1 -v | tee "$evidence/admin-replacement.log"
DOCFLOW_SMOKE_VERIFY=1 go test ./internal/server -run '^TestBuiltServerControlsIntegration$' -count=1 -v | tee "$evidence/admin-restored-api.log"
"${compose[@]}" down -v --remove-orphans
"${compose[@]}" up -d --no-build --wait
DOCFLOW_SMOKE_RESET=1 go test ./internal/server -run '^TestBuiltAdminRestoreIntegration$' -count=1 -v | tee "$evidence/admin-reset-v4.log"
DOCFLOW_SMOKE_VERIFY=1 go test ./internal/server -run '^TestBuiltServerControlsIntegration$' -count=1 -v | tee "$evidence/admin-reset-v4-api.log"

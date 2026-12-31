#!/usr/bin/env bash
# Run after generating frontend bindings and installing frontend dependencies.
set -euo pipefail
cd "$(dirname "$0")/.."
count=${FLUIDUI_REPEAT:-3}
[[ "$count" =~ ^[1-9][0-9]*$ ]] || { echo 'FLUIDUI_REPEAT must be a positive integer' >&2; exit 2; }
flags=(-mod=readonly -modfile=fluidui.mod)
tags=fluidui
if [[ "$(go env GOOS)" == darwin ]]; then tags=fluidui,fluidpreview; fi
if [[ "$(go env GOOS)" == linux ]]; then tags=fluidui,gtk3; fi
test_tags="$tags"
if [[ "$(go env GOOS)" == darwin ]]; then test_tags="$tags,fluiduitest"; fi
if [[ "$(go env GOOS)" == windows ]]; then test_tags="$tags,fluidpreview"; fi
if [[ ! -f frontend/bindings/github.com/ys-ll/uniterm/app.js ]]; then
  echo 'Generate the Vue bindings first (see docs/dev/fluidui-testing.md)' >&2
  exit 2
fi
(
  cd frontend
  npm test -- src/components/ConnectionContextMenu.batch.test.ts src/stores/panelStore.test.ts src/utils/fileTransferUtils.test.ts
  npm run build
)
mkdir -p bin
go run "${flags[@]}" ./scripts/fluidgo test -tags "$test_tags" -race -count="$count" -run '^TestFluidUI' . ./nativeui/...
go test "${flags[@]}" -tags "$tags" -run '^$' -bench '^BenchmarkFluidUIReplay$' -benchmem ./nativeui/components/terminal
go run "${flags[@]}" ./scripts/fluidgo build -tags "production,$tags" -o "bin/uniterm-fluidui$(go env GOEXE)" .

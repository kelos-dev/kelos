#!/usr/bin/env bash

# Verify that generated files and formatting are up to date without relying
# on git status.  The script snapshots every file that the generators touch
# into a temporary directory, runs the generators in-place, diffs the result
# against the snapshot, and then restores the original files so the working
# tree is left untouched.

set -euo pipefail

CONTROLLER_GEN="${1:?Usage: verify.sh <controller-gen-binary> <yamlfmt-binary> <shfmt-binary>}"
YAMLFMT="${2:?Usage: verify.sh <controller-gen-binary> <yamlfmt-binary> <shfmt-binary>}"
SHFMT="${3:?Usage: verify.sh <controller-gen-binary> <yamlfmt-binary> <shfmt-binary>}"
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${REPO_ROOT}"

# Files explicitly written by the update / verify pipeline.
GENERATED_FILES=(
  internal/manifests/install-crd.yaml
  internal/manifests/minimal/install-crd-minimal.yaml
  internal/manifests/charts/kelos/charts/kelos-crds/templates/agentconfig-crd.yaml
  internal/manifests/charts/kelos/charts/kelos-crds/templates/session-crd.yaml
  internal/manifests/charts/kelos/charts/kelos-crds/templates/sessionspawner-crd.yaml
  internal/manifests/charts/kelos/charts/kelos-crds/templates/taskbudget-crd.yaml
  internal/manifests/charts/kelos/charts/kelos-crds/templates/task-crd.yaml
  internal/manifests/charts/kelos/charts/kelos-crds/templates/taskrecord-crd.yaml
  internal/manifests/charts/kelos/charts/kelos-crds/templates/taskspawner-crd.yaml
  internal/manifests/charts/kelos/charts/kelos-crds/templates/workerpool-crd.yaml
  internal/manifests/charts/kelos/charts/kelos-crds/templates/workspace-crd.yaml
  internal/manifests/charts/kelos/templates/rbac.yaml
  internal/manifests/charts/kelos/templates/validating-webhook.yaml
  api/v1alpha2/zz_generated.deepcopy.go
  internal/consoleserver/web/app.js
  internal/consoleserver/web/login.js
  internal/consoleserver/web/terminal.js
  internal/consoleserver/web/xterm.js
  internal/consoleserver/web/xterm.css
  internal/consoleserver/web/xterm-LICENSE.txt
  internal/consoleserver/web/xterm-addon-fit.js
  internal/consoleserver/web/xterm-addon-fit-LICENSE.txt
  internal/consoleserver/web/dagre.min.js
  internal/consoleserver/web/dagre.min.js.LEGAL.txt
  internal/consoleserver/web/mermaid.min.js
  internal/consoleserver/web/mermaid-LICENSE.txt
)

TMPDIR="$(mktemp -d)"
trap 'rm -rf "${TMPDIR}"' EXIT

# ---------------------------------------------------------------------------
# 1. Snapshot files that will be regenerated.
# ---------------------------------------------------------------------------
for f in "${GENERATED_FILES[@]}"; do
  if [[ -f "${f}" ]]; then
    mkdir -p "${TMPDIR}/$(dirname "${f}")"
    cp "${f}" "${TMPDIR}/${f}"
  fi
done

# Snapshot the generated client directory.
if [[ -d "pkg/generated" ]]; then
  cp -a pkg/generated "${TMPDIR}/pkg_generated"
fi

# ---------------------------------------------------------------------------
# 2. Run the generators (same commands as `make update`).
# ---------------------------------------------------------------------------
${CONTROLLER_GEN} object:headerFile="hack/boilerplate.go.txt" paths="./..."
hack/update-install-manifest.sh "${CONTROLLER_GEN}"
hack/update-codegen.sh
npm --prefix internal/consoleserver/frontend ci --ignore-scripts
npm --prefix internal/consoleserver/frontend run build

# ---------------------------------------------------------------------------
# 3. Compare generated files and restore originals.
# ---------------------------------------------------------------------------
ret=0
for f in "${GENERATED_FILES[@]}"; do
  if [[ -f "${TMPDIR}/${f}" ]]; then
    if ! diff -q "${TMPDIR}/${f}" "${f}" >/dev/null 2>&1; then
      echo "ERROR: ${f} is out of date"
      diff -u "${TMPDIR}/${f}" "${f}" || true
      ret=1
    fi
    # Restore the original so we don't modify the working tree.
    cp "${TMPDIR}/${f}" "${f}"
  elif [[ -f "${f}" ]]; then
    echo "ERROR: ${f} needs to be generated (file did not exist before)"
    # Remove the newly created file to leave the working tree untouched.
    rm "${f}"
    ret=1
  fi
done

# ---------------------------------------------------------------------------
# 3b. Compare generated client code and restore originals.
# ---------------------------------------------------------------------------
if [[ -d "${TMPDIR}/pkg_generated" ]]; then
  if ! diff -rq "${TMPDIR}/pkg_generated" pkg/generated >/dev/null 2>&1; then
    echo "ERROR: pkg/generated is out of date"
    diff -r "${TMPDIR}/pkg_generated" pkg/generated || true
    ret=1
  fi
  rm -rf pkg/generated
  cp -a "${TMPDIR}/pkg_generated" pkg/generated
elif [[ -d "pkg/generated" ]]; then
  echo "ERROR: pkg/generated needs to be generated (directory did not exist before)"
  rm -rf pkg/generated
  ret=1
fi

# ---------------------------------------------------------------------------
# 4. Verify go fmt (use gofmt -l to list, without modifying files).
# ---------------------------------------------------------------------------
bad_fmt=$(gofmt -l . 2>&1 | grep -v '^vendor/' || true)
if [[ -n "${bad_fmt}" ]]; then
  echo "ERROR: The following files are not properly formatted:"
  echo "${bad_fmt}"
  ret=1
fi

# ---------------------------------------------------------------------------
# 5. Verify go mod tidy (the -diff flag exits non-zero if changes are needed
#    without modifying go.mod / go.sum).
# ---------------------------------------------------------------------------
if ! go mod tidy -diff >/dev/null 2>&1; then
  echo "ERROR: go.mod/go.sum are out of date. Run 'go mod tidy'"
  go mod tidy -diff 2>&1 || true
  ret=1
fi

# ---------------------------------------------------------------------------
# 6. Verify yaml formatting (yamlfmt -lint exits non-zero if changes are
#    needed without modifying files).
# ---------------------------------------------------------------------------
if ! "${YAMLFMT}" -lint . >/dev/null 2>&1; then
  echo "ERROR: YAML files are not properly formatted:"
  "${YAMLFMT}" -lint . 2>&1 || true
  ret=1
fi

# ---------------------------------------------------------------------------
# 7. Verify shell script formatting (shfmt -d exits non-zero if changes are
#    needed without modifying files).
# ---------------------------------------------------------------------------
if ! find . -name '*.sh' -not -path './bin/*' -not -path '*/node_modules/*' -exec "${SHFMT}" -d -i 2 -ci {} + >/dev/null 2>&1; then
  echo "ERROR: Shell scripts are not properly formatted:"
  find . -name '*.sh' -not -path './bin/*' -not -path '*/node_modules/*' -exec "${SHFMT}" -d -i 2 -ci {} + 2>&1 || true
  ret=1
fi

if [[ ${ret} -ne 0 ]]; then
  echo ""
  echo "Generated files are out of date. Run 'make update' and commit the changes."
  exit 1
fi

echo "Verification passed"

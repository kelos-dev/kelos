#!/usr/bin/env bash

set -euo pipefail

CONTROLLER_GEN="${1:?Usage: update-install-manifest.sh <controller-gen-binary>}"
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${REPO_ROOT}"

START_MARKER="# BEGIN GENERATED: controller-rbac"
END_MARKER="# END GENERATED: controller-rbac"

CHART_RBAC="internal/manifests/charts/kelos/templates/rbac.yaml"
CHART_CRD_DIR="internal/manifests/charts/kelos/charts/kelos-crds/templates"
CHART_VALIDATING_WEBHOOK="internal/manifests/charts/kelos/templates/validating-webhook.yaml"

has_resource() {
  local file="$1"
  local kind="$2"
  local name="$3"

  awk -v want_kind="${kind}" -v want_name="${name}" '
function reset_doc() {
  doc_kind = ""
  meta_name = ""
  in_metadata = 0
}
BEGIN {
  reset_doc()
  found = 0
}
$0 == "---" {
  if (doc_kind == want_kind && meta_name == want_name) {
    found = 1
    exit
  }
  reset_doc()
  next
}
$0 ~ /^kind:[[:space:]]+/ {
  doc_kind = $2
  next
}
$0 ~ /^metadata:[[:space:]]*$/ {
  in_metadata = 1
  next
}
in_metadata {
  if ($0 ~ /^[^[:space:]]/) {
    in_metadata = 0
    next
  }
  if ($0 ~ /^[[:space:]]+name:[[:space:]]+/) {
    meta_name = $2
    gsub(/"/, "", meta_name)
    in_metadata = 0
  }
}
END {
  if (doc_kind == want_kind && meta_name == want_name) {
    found = 1
  }
  exit(found ? 0 : 1)
}
' "${file}"
}

validate_chart_resources() {
  local dir="$1"
  local -a required=(
    "Namespace kelos-system"
    "ServiceAccount kelos-controller"
    "Role kelos-leader-election-role"
    "RoleBinding kelos-leader-election-rolebinding"
    "Deployment kelos-controller-manager"
    "ValidatingWebhookConfiguration kelos-validating-webhook-configuration"
  )

  local entry
  for entry in "${required[@]}"; do
    local kind="${entry%% *}"
    local name="${entry#* }"
    local found=0
    for f in "${dir}"/templates/*.yaml; do
      if has_resource "${f}" "${kind}" "${name}"; then
        found=1
        break
      fi
    done
    if [[ "${found}" -eq 0 ]]; then
      echo "ERROR: chart templates missing required resource ${kind}/${name}"
      exit 1
    fi
  done
}

extract_resource_doc() {
  local file="$1"
  local kind="$2"
  local name="$3"

  awk -v want_kind="${kind}" -v want_name="${name}" '
function reset_doc() {
  doc = ""
  doc_kind = ""
  meta_name = ""
  in_metadata = 0
}
function emit_if_match() {
  if (found || doc_kind != want_kind || meta_name != want_name) {
    return 0
  }
  printf "%s", doc
  found = 1
  return 1
}
BEGIN {
  reset_doc()
  found = 0
}
$0 == "---" {
  if (emit_if_match()) {
    exit
  }
  reset_doc()
  next
}
{
  doc = doc $0 ORS
}
$0 ~ /^kind:[[:space:]]+/ {
  doc_kind = $2
  next
}
$0 ~ /^metadata:[[:space:]]*$/ {
  in_metadata = 1
  next
}
in_metadata {
  if ($0 ~ /^[^[:space:]]/) {
    in_metadata = 0
    next
  }
  if ($0 ~ /^[[:space:]]+name:[[:space:]]+/) {
    meta_name = $2
    gsub(/"/, "", meta_name)
    in_metadata = 0
  }
}
END {
  if (!found) {
    emit_if_match()
  }
  exit(found ? 0 : 1)
}
' "${file}"
}

escape_helm_template_placeholders() {
  local file="$1"

  sed -E 's/\{\{(\.[A-Za-z]+)\}\}/{{ "{{\1}}" }}/g' "${file}"
}

inject_chart_crd_keep_annotation() {
  local file="$1"

  awk '
BEGIN {
  inserted = 0
  in_annotations = 0
}
/^  annotations:[[:space:]]*$/ {
  print
  in_annotations = 1
  next
}
in_annotations && /controller-gen\.kubebuilder\.io\/version:/ {
  print
  print "    {{- if .Values.keep }}"
  print "    \"helm.sh/resource-policy\": keep"
  print "    {{- end }}"
  inserted = 1
  in_annotations = 0
  next
}
{
  print
}
END {
  exit(inserted ? 0 : 1)
}
' "${file}"
}

# template_release_namespace points webhook Service and cert-manager CA
# references at the Helm release namespace. Its inputs name kelos-system because
# controller-gen markers and install-crd.yaml, which `kelos install` applies
# as-is, cannot hold Helm expressions.
template_release_namespace() {
  local file="$1"

  sed -E \
    -e 's|^( +cert-manager\.io/inject-ca-from: )kelos-system/|\1{{ .Release.Namespace }}/|' \
    -e 's|^( +namespace: )kelos-system$|\1{{ .Release.Namespace }}|' \
    "${file}"
}

write_chart_crd_template() {
  local source="$1"
  local kind="$2"
  local name="$3"
  local dest="$4"
  local extracted="${TMPDIR}/$(basename "${dest}").extracted"
  local content="${TMPDIR}/$(basename "${dest}").content"
  local templated="${TMPDIR}/$(basename "${dest}").templated"

  extract_resource_doc "${source}" "${kind}" "${name}" >"${extracted}"
  escape_helm_template_placeholders "${extracted}" >"${content}"
  template_release_namespace "${content}" >"${templated}"

  inject_chart_crd_keep_annotation "${templated}" >"${dest}"
}

# inject_kelos_conversion adds the conversion webhook config and the
# cert-manager CA-injection annotation to kelos.dev CRDs that serve multiple
# versions. Single-version CRDs are left as-is. controller-gen does not emit
# spec.conversion, so it is injected here before the chart templates are
# derived from this file.
inject_kelos_conversion() {
  local file="$1"
  local tmp="${file}.conv.tmp"

  awk '
function flush(  i, isKelos, versionCount) {
  isKelos = 0
  versionCount = 0
  for (i = 1; i <= n; i++) {
    if (buf[i] ~ /^  name: [a-z]+\.kelos\.dev[[:space:]]*$/) { isKelos = 1 }
    if (buf[i] ~ /^  (  |- )name: v[[:alnum:]]+[[:space:]]*$/) { versionCount++ }
  }
  for (i = 1; i <= n; i++) {
    print buf[i]
    if (isKelos && versionCount > 1 && buf[i] ~ /^  annotations:[[:space:]]*$/) {
      print "    cert-manager.io/inject-ca-from: kelos-system/kelos-serving-cert"
    }
    if (isKelos && versionCount > 1 && buf[i] ~ /^  scope: /) {
      print "  conversion:"
      print "    strategy: Webhook"
      print "    webhook:"
      print "      clientConfig:"
      print "        service:"
      print "          name: kelos-webhook"
      print "          namespace: kelos-system"
      print "          path: /convert"
      print "          port: 443"
      print "      conversionReviewVersions:"
      print "        - v1"
    }
  }
  n = 0
}
/^---$/ { flush(); print; next }
{ buf[++n] = $0 }
END { flush() }
' "${file}" >"${tmp}"
  mv "${tmp}" "${file}"
}

# verify_kelos_conversion fails fast if inject_kelos_conversion did not wire
# every multi-version Kelos CRD. The CA annotation is injected into an existing
# annotations block, so this guard catches incompatible controller-gen output.
verify_kelos_conversion() {
  local file="$1"
  local multi_version anno conv
  multi_version="$(awk '
    /^  name: [a-z]+\.kelos\.dev/ { v=0 }
    /^  (  |- )name: v[[:alnum:]]+[[:space:]]*$/ { v++ }
    /^---/ { if (v > 1) count++; v=0 }
    END { if (v > 1) count++; print count+0 }
  ' "${file}")"
  anno="$(grep -cF 'cert-manager.io/inject-ca-from: kelos-system/kelos-serving-cert' "${file}" || true)"
  conv="$(grep -cE '^    strategy: Webhook[[:space:]]*$' "${file}" || true)"
  if [[ "${anno}" -ne "${multi_version}" || "${conv}" -ne "${multi_version}" ]]; then
    echo "ERROR: kelos CRD conversion wiring incomplete in ${file}: multi_version=${multi_version} ca-annotations=${anno} conversion-blocks=${conv}" >&2
    exit 1
  fi
}

# Preserve names and status subresources without publishing schema or column
# changes to clusters where CRDs are installed once by an administrator.
generate_minimal_crds() {
  awk '
  /^  conversion:/ { print "Minimal CRDs require a single version" > "/dev/stderr"; exit 1 }
  /^  annotations:/ { skip = 1; next }
  /^  name: / { skip = 0 }
  /^  - additionalPrinterColumns:/ { skip = 1; next }
  /^    name: v/ { skip = 0; sub(/^    name:/, "  - name:") }
  /^    schema:/ {
    print "    schema:"
    print "      openAPIV3Schema:"
    print "        type: object"
    print "        x-kubernetes-preserve-unknown-fields: true"
    skip = 1
    next
  }
  /^    served:/ { skip = 0 }
  !skip { print }
  ' "$1"
}

generate_chart_crd_templates() {
  local source="$1"

  mkdir -p "${CHART_CRD_DIR}"

  write_chart_crd_template "${source}" "CustomResourceDefinition" "agentconfigs.kelos.dev" "${CHART_CRD_DIR}/agentconfig-crd.yaml"
  write_chart_crd_template "${source}" "CustomResourceDefinition" "sessions.kelos.dev" "${CHART_CRD_DIR}/session-crd.yaml"
  write_chart_crd_template "${source}" "CustomResourceDefinition" "sessionspawners.kelos.dev" "${CHART_CRD_DIR}/sessionspawner-crd.yaml"
  write_chart_crd_template "${source}" "CustomResourceDefinition" "taskbudgets.kelos.dev" "${CHART_CRD_DIR}/taskbudget-crd.yaml"
  write_chart_crd_template "${source}" "CustomResourceDefinition" "taskpipelines.kelos.dev" "${CHART_CRD_DIR}/taskpipeline-crd.yaml"
  write_chart_crd_template "${source}" "CustomResourceDefinition" "taskrecords.kelos.dev" "${CHART_CRD_DIR}/taskrecord-crd.yaml"
  write_chart_crd_template "${source}" "CustomResourceDefinition" "tasks.kelos.dev" "${CHART_CRD_DIR}/task-crd.yaml"
  write_chart_crd_template "${source}" "CustomResourceDefinition" "taskspawners.kelos.dev" "${CHART_CRD_DIR}/taskspawner-crd.yaml"
  write_chart_crd_template "${source}" "CustomResourceDefinition" "workerpools.kelos.dev" "${CHART_CRD_DIR}/workerpool-crd.yaml"
  write_chart_crd_template "${source}" "CustomResourceDefinition" "workspaces.kelos.dev" "${CHART_CRD_DIR}/workspace-crd.yaml"
  write_chart_crd_template "${source}" "CustomResourceDefinition" "webhookgateways.kelos.dev" "${CHART_CRD_DIR}/webhookgateway-crd.yaml"
}

template_validating_webhook() {
  local source="$1"

  awk '
BEGIN {
  in_metadata = 0
  inserted = 0
}
/^metadata:[[:space:]]*$/ {
  print
  print "  annotations:"
  print "    cert-manager.io/inject-ca-from: {{ .Release.Namespace }}/kelos-serving-cert"
  in_metadata = 1
  inserted = 1
  next
}
in_metadata && /^  name:/ {
  print $0 " {{- if .Values.watchNamespaces }}.{{ .Release.Namespace }}{{ end }}"
  in_metadata = 0
  next
}
/^  rules:/ {
  print "  {{- with .Values.watchNamespaces }}"
  print "  namespaceSelector:"
  print "    matchExpressions:"
  print "    - key: kubernetes.io/metadata.name"
  print "      operator: In"
  print "      values: {{ . | toJson }}"
  print "  {{- end }}"
}
{
  print
}
END {
  exit(inserted ? 0 : 1)
}
' "${source}"
}

if [[ "$(grep -Fxc "${START_MARKER}" "${CHART_RBAC}")" -ne 1 ]]; then
  echo "ERROR: ${CHART_RBAC} must contain exactly one '${START_MARKER}' marker"
  exit 1
fi

if [[ "$(grep -Fxc "${END_MARKER}" "${CHART_RBAC}")" -ne 1 ]]; then
  echo "ERROR: ${CHART_RBAC} must contain exactly one '${END_MARKER}' marker"
  exit 1
fi

TMPDIR="$(mktemp -d)"
trap 'rm -rf "${TMPDIR}"' EXIT

# Regenerate CRDs before syncing manifests.
"${CONTROLLER_GEN}" crd paths="./..." output:crd:stdout >internal/manifests/install-crd.yaml
inject_kelos_conversion internal/manifests/install-crd.yaml
verify_kelos_conversion internal/manifests/install-crd.yaml
mkdir -p internal/manifests/minimal
generate_minimal_crds internal/manifests/install-crd.yaml >internal/manifests/minimal/install-crd-minimal.yaml
generate_chart_crd_templates "internal/manifests/install-crd.yaml"

RBAC_FILE="${TMPDIR}/rbac.yaml"
GOCACHE="${TMPDIR}/go-build-cache" "${CONTROLLER_GEN}" \
  rbac:roleName=kelos-controller-role \
  paths="./..." \
  output:rbac:stdout >"${RBAC_FILE}"

WEBHOOK_FILE="${TMPDIR}/validating-webhook.yaml"
GOCACHE="${TMPDIR}/go-build-cache" "${CONTROLLER_GEN}" \
  webhook \
  paths="./..." \
  output:webhook:stdout >"${WEBHOOK_FILE}"
template_release_namespace "${WEBHOOK_FILE}" >"${TMPDIR}/validating-webhook.templated.yaml"
{
  echo '{{- if .Values.admissionWebhooks.enabled }}'
  template_validating_webhook "${TMPDIR}/validating-webhook.templated.yaml"
  echo '{{- end }}'
} >"${CHART_VALIDATING_WEBHOOK}"

# Splice generated RBAC into the chart's rbac.yaml template.
awk -v start="${START_MARKER}" -v end="${END_MARKER}" -v rbac="${RBAC_FILE}" '
$0 == start {
  print
  while ((getline line < rbac) > 0) {
    if (line == "rules:") rules = 1
    if (rules) print line
  }
  if (!rules) exit 1
  close(rbac)
  in_generated_block = 1
  next
}
$0 == end {
  in_generated_block = 0
  print
  next
}
!in_generated_block {
  print
}
' "${CHART_RBAC}" >"${TMPDIR}/rbac.yaml.new"

mv "${TMPDIR}/rbac.yaml.new" "${CHART_RBAC}"

validate_chart_resources "internal/manifests/charts/kelos"

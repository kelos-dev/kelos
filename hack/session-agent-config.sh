#!/bin/bash

# Provider homes persist across Pods. Track only files and skill directories
# installed by the entrypoint so setup can leave other provider state intact.
prepare_session_agent_config() {
  local home="$1" instructions="$2" marker
  kelos_managed="$home/.kelos-agent-config"
  mkdir -p "$kelos_managed/skills" "$kelos_managed/agents" || return 1

  for marker in "$kelos_managed"/skills/*:*; do
    [ -f "$marker" ] || continue
    rm -rf -- "$home/skills/${marker##*/}" || return 1
    rm -- "$marker" || return 1
  done
  for marker in "$kelos_managed"/agents/*.md; do
    [ -f "$marker" ] || continue
    rm -f -- "$home/agents/${marker##*/}" "$marker" || return 1
  done
  if [ -n "${KELOS_AGENTS_MD:-}" ]; then
    touch "$kelos_managed/$instructions" || return 1
  elif [ -f "$kelos_managed/$instructions" ]; then
    rm -f -- "$home/$instructions" "$kelos_managed/$instructions" || return 1
  fi
}

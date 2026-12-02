#!/bin/sh
# Bridges a GitHub Projects (v2) board to Kelos using issue labels. Kelos has no Projects source, so this job:
#   1. labels issues whose board Status is Ready (or In progress/In review once AI-DLC started: label `aidlc:started`) with `ready`
#      and the single `aidlc:profile-<p>` label from the Size field (stale profile labels are removed), and removes `ready` for every
#      other status, so the TaskSpawners only see board-approved work;
#   2. moves the board Status from AI-DLC progress: escalated or complete -> In review, started -> In progress, issue closed -> Done;
#   3. releases an escalation: when an issue has `aidlc:escalated` and a collaborator replied after the latest escalation comment,
#      removes the label so the author spawner continues with that reply as the decision.
# The agents themselves set aidlc:started / needs-review / escalated / complete; this job never approves anything.
# Env: GH_TOKEN (needs repo + project scopes), PROJECT_OWNER, PROJECT_NUMBER, TARGET_REPO (owner/repo), DRY_RUN=1 to only log.
set -eu

: "${GH_TOKEN:?GH_TOKEN is required}"
: "${PROJECT_OWNER:?PROJECT_OWNER is required}"
: "${PROJECT_NUMBER:?PROJECT_NUMBER is required}"
: "${TARGET_REPO:?TARGET_REPO is required}"
DRY_RUN="${DRY_RUN:-0}"
ESC_MARKER='<!-- aidlc:escalation -->'
AGENT_PREFIX='<!-- aidlc:'
STATUS_MARKER='kelos.dev/github-status-comment'

log() { echo "$(date -u +%FT%TZ) $*"; }
act() { # run a mutating command unless DRY_RUN
  if [ "$DRY_RUN" = "1" ]; then log "DRY_RUN would: $*"; else "$@"; fi
}

while IFS='|' read -r name color desc; do
  act gh label create "$name" --repo "$TARGET_REPO" --color "$color" --description "$desc" --force >/dev/null
done <<'LABELS'
ready|0e8a16|Approved on the board; Kelos may pick it up
aidlc:started|c5def5|AI-DLC workflow started on this issue
aidlc:needs-review|fbca04|AI-DLC reviewer agent turn
aidlc:escalated|d93f0b|AI-DLC needs a human decision
aidlc:complete|0e8a16|AI-DLC workflow complete; PR awaits merge
aidlc:profile-bugfix|c5def5|AI-DLC route for board size XS
aidlc:profile-express|c5def5|AI-DLC route for board size S
aidlc:profile-classic|c5def5|AI-DLC route for board size M, L, XL
LABELS

QUERY='query($login:String!,$n:Int!){user(login:$login){projectV2(number:$n){
  id
  statusField:field(name:"Status"){... on ProjectV2SingleSelectField{id options{id name}}}
  items(first:100){nodes{id
    status:fieldValueByName(name:"Status"){... on ProjectV2ItemFieldSingleSelectValue{name}}
    size:fieldValueByName(name:"Size"){... on ProjectV2ItemFieldSingleSelectValue{name}}
    content{... on Issue{number state repository{nameWithOwner} labels(first:50){nodes{name}}}}}}}}}'
DATA="$(gh api graphql -f query="$QUERY" -f login="$PROJECT_OWNER" -F n="$PROJECT_NUMBER")" ||
  {
    log "ERROR cannot read project $PROJECT_OWNER/$PROJECT_NUMBER: the token needs the project scope"
    exit 1
  }
[ "$(echo "$DATA" | jq -r '.data.user.projectV2 // empty')" != "" ] ||
  {
    log "ERROR project $PROJECT_OWNER/$PROJECT_NUMBER not found or not visible to this token"
    exit 1
  }

PROJECT_ID="$(echo "$DATA" | jq -r '.data.user.projectV2.id')"
STATUS_FIELD_ID="$(echo "$DATA" | jq -r '.data.user.projectV2.statusField.id')"

set_status() { # item-id, status name
  opt="$(echo "$DATA" | jq -r --arg s "$2" '.data.user.projectV2.statusField.options[]|select(.name==$s)|.id')"
  [ -n "$opt" ] || {
    log "ERROR no Status option named $2"
    return 1
  }
  act gh api graphql -f query='mutation($p:ID!,$i:ID!,$f:ID!,$o:String!){updateProjectV2ItemFieldValue(input:{projectId:$p,itemId:$i,fieldId:$f,value:{singleSelectOptionId:$o}}){projectV2Item{id}}}' \
    -f p="$PROJECT_ID" -f i="$1" -f f="$STATUS_FIELD_ID" -f o="$opt" >/dev/null
}

echo "$DATA" | jq -c --arg repo "$TARGET_REPO" '.data.user.projectV2.items.nodes[]
  | select(.content.number != null and .content.repository.nameWithOwner == $repo)
  | {item:.id, n:.content.number, state:.content.state, status:(.status.name // "None"), size:(.size.name // ""),
     labels:[.content.labels.nodes[].name]}' | while read -r row; do
  item="$(echo "$row" | jq -r .item)"
  n="$(echo "$row" | jq -r .n)"
  state="$(echo "$row" | jq -r .state)"
  status="$(echo "$row" | jq -r .status)"
  size="$(echo "$row" | jq -r .size)"
  has() { echo "$row" | jq -e --arg l "$1" '.labels|index($l)' >/dev/null; }

  case "$size" in XS) profile=bugfix ;; S) profile=express ;; *) profile=classic ;; esac

  # 1. eligibility label: Ready, or In progress / In review only when AI-DLC itself started the work (label aidlc:started),
  #    so issues worked by other agents are never picked up by the AI-DLC spawners
  started=0
  has aidlc:started && started=1
  if [ "$state" = "OPEN" ] && { [ "$status" = "Ready" ] || { [ "$started" = "1" ] && { [ "$status" = "In progress" ] || [ "$status" = "In review" ]; }; }; }; then
    has ready || {
      log "#$n add ready ($status)"
      act gh issue edit "$n" --repo "$TARGET_REPO" --add-label ready
    }
    has "aidlc:profile-$profile" || {
      log "#$n add aidlc:profile-$profile (size '${size:-unset}')"
      act gh issue edit "$n" --repo "$TARGET_REPO" --add-label "aidlc:profile-$profile"
    }
    for other in bugfix express classic; do
      [ "$other" = "$profile" ] || ! has "aidlc:profile-$other" || {
        log "#$n remove stale aidlc:profile-$other"
        act gh issue edit "$n" --repo "$TARGET_REPO" --remove-label "aidlc:profile-$other"
      }
    done
  else
    ! has ready || {
      log "#$n remove ready ($status/$state)"
      act gh issue edit "$n" --repo "$TARGET_REPO" --remove-label ready
    }
  fi

  # 2. status from AI-DLC progress
  if [ "$state" = "CLOSED" ]; then
    [ "$status" = "Done" ] || {
      log "#$n -> Done (closed)"
      set_status "$item" "Done"
    }
  elif has aidlc:escalated || has aidlc:complete; then
    [ "$status" = "In review" ] || {
      log "#$n -> In review"
      set_status "$item" "In review"
    }
  elif [ "$status" = "Ready" ] && [ "$started" = "1" ]; then
    log "#$n -> In progress (AI-DLC started)"
    set_status "$item" "In progress"
  elif [ "$status" = "In review" ] && [ "$started" = "1" ] && ! has aidlc:escalated && ! has aidlc:complete; then
    log "#$n -> In progress (escalation resolved)"
    set_status "$item" "In progress"
  fi

  # 3. release an escalation when a collaborator replied after the latest escalation comment
  if [ "$state" = "OPEN" ] && has aidlc:escalated; then
    comments="$(gh api "repos/$TARGET_REPO/issues/$n/comments" --paginate | jq -s 'add // []')"
    esc_at="$(echo "$comments" | jq -r --arg m "$ESC_MARKER" '[.[]|select(.body|contains($m))|.created_at]|max // empty')"
    [ -n "$esc_at" ] || {
      log "#$n WARN escalated but no escalation comment found"
      continue
    }
    echo "$comments" | jq -r --arg p "$AGENT_PREFIX" --arg s "$STATUS_MARKER" --arg g "$esc_at" \
      '.[]|select(.created_at > $g and (.body|startswith($p)|not) and (.body|contains($s)|not))|.user.login' | sort -u | while read -r who; do
      perm="$(gh api "repos/$TARGET_REPO/collaborators/$who/permission" --jq .permission 2>/dev/null || echo none)"
      case "$perm" in admin | maintain | write) echo "$who" ;; esac
    done | head -1 >/tmp/replier.$n
    if [ -s /tmp/replier.$n ]; then
      log "#$n escalation answered by $(cat /tmp/replier.$n)"
      act gh issue edit "$n" --repo "$TARGET_REPO" --remove-label aidlc:escalated
    fi
    rm -f /tmp/replier.$n
  fi
done
log "Board sync finished"

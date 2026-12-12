#!/usr/bin/env bash
set -uo pipefail

DIR=$(cd "$(dirname "$0")" && pwd)
source "$DIR/lib.sh"
set +e

AUTO=""
ONLY=()
while (($#)); do
  case "$1" in
    --auto) AUTO=${2:?--auto needs seconds}; shift 2 ;;
    -h|--help)
      cat <<'EOF'
Plays the Pumba scenarios as a recorded demo: title card, what to show in the browser, a live feed of
the network's reactions, the scenario's checks, then recovery before the next act.

  demo.sh                 every act, waiting for Enter between steps (for a live talk)
  demo.sh --auto 8        hands-free: 8-second pauses instead of Enter (for a screen recording)
  demo.sh 1 3             only acts 1 and 3

Uses the same settings as chaos.sh (chaos.env). Consoles are built from DEMO_URL (default
https://node-<h>.<relay ip with dashes>.sslip.io) and local doors from DEMO_DOOR (http://<relay ip>:300N).
EOF
      exit 0 ;;
    *) ONLY+=("$1"); shift ;;
  esac
done

export CHAOS_TARGET CHAOS_HOSPITALS CHAOS_HOST CHAOS_RELAY_IP
W=74
B=$'\033[1m' D=$'\033[2m' C=$'\033[36m' G=$'\033[32m' R=$'\033[31m' Y=$'\033[33m' M=$'\033[35m' Z=$'\033[0m'
RELAY=${CHAOS_RELAY_IP:-$CHAOS_HOST}
DOMAIN="${RELAY//./-}.sslip.io"
hname() { case "$1" in a) echo Alger ;; b) echo Oran ;; c) echo Constantine ;; d) echo Tlemcen ;; *) echo "node-$1" ;; esac; }
console() { [[ "$CHAOS_TARGET" == incus ]] && echo "https://node-$1.$DOMAIN" || echo "http://localhost:300$(index_of "$1")"; }
door() { echo "http://$RELAY:300$(index_of "$1")"; }

rule() { printf "${D}%s${Z}\n" "$(printf '─%.0s' $(seq $W))"; }
card() {
  local n=$1 title=$2
  shift 2
  echo
  printf "${M}╭%s╮${Z}\n" "$(printf '─%.0s' $(seq $((W - 2))))"
  printf "${M}│${Z} ${B}%-*s${Z}${M}│${Z}\n" $((W - 3)) "ACT $n · $title"
  printf "${M}├%s┤${Z}\n" "$(printf '─%.0s' $(seq $((W - 2))))"
  local line
  for line in "$@"; do printf "${M}│${Z} %-*s${M}│${Z}\n" $((W - 3)) "$line"; done
  printf "${M}╰%s╯${Z}\n" "$(printf '─%.0s' $(seq $((W - 2))))"
}
browser() {
  echo
  printf "  ${C}${B}▶ in the browser${Z}\n"
  local line
  for line in "$@"; do printf "    ${C}%s${Z}\n" "$line"; done
}
pause() {
  local why=$1
  if [[ -n "$AUTO" ]]; then
    printf "  ${D}%s in %ss${Z}" "$why" "$AUTO"
    local i
    for ((i = AUTO; i > 0; i--)); do printf "${D}.${Z}"; sleep 1; done
    echo
  else
    printf "  ${D}[Enter] %s${Z} " "$why"
    read -r _ </dev/tty
  fi
}

WATCH_PID=""
overview() { python3 "$DIR/watch.py" --table "$1"; }

watch_start() { python3 "$DIR/watch.py" & WATCH_PID=$!; }
watch_stop() { [[ -n "$WATCH_PID" ]] && kill "$WATCH_PID" 2>/dev/null; wait "$WATCH_PID" 2>/dev/null; WATCH_PID=""; }
trap 'watch_stop; exit 130' INT TERM

recover() {
  printf "\n  ${D}waiting for the whole network to be healthy again…${Z}\n"
  if wait_until "network healthy" 240 all_healthy && wait_until "PD settled" 60 pds_settled; then
    printf "  ${G}✔ every hospital healthy, every link up, PD leader: %s${Z}\n" "$(hname "$(leader)")"
  else
    printf "  ${R}✖ the network did not fully recover within 5 minutes${Z}\n"
  fi
}

RESULTS=()
act() {
  local n=$1 title=$2 script=$3
  shift 3
  local args=() desc=() look=() mode=desc joining=""
  while (($#)); do
    case "$1" in
      --args) mode=args ;;
      --look) mode=look ;;
      --joining) joining=$2; shift ;;
      *) case $mode in desc) desc+=("$1") ;; args) args+=("$1") ;; look) look+=("$1") ;; esac ;;
    esac
    shift
  done
  if ((${#ONLY[@]})) && [[ " ${ONLY[*]} " != *" $n "* ]]; then return; fi
  card "$n" "$title" "${desc[@]}"
  ((${#look[@]})) && browser "${look[@]}"
  overview "network before act $n"
  pause "start act $n"
  rule
  local base=$CHAOS_HOSPITALS
  [[ -n "$joining" ]] && export CHAOS_HOSPITALS="$CHAOS_HOSPITALS $joining"
  watch_start
  bash "$DIR/scenarios/$script.sh" ${args[@]+"${args[@]}"} &
  local spid=$!
  ( sleep "${OVERVIEW_AFTER:-20}"; kill -0 "$spid" 2>/dev/null && overview "network during act $n (fault active)" ) &
  local opid=$!
  wait "$spid"
  local rc=$?
  kill "$opid" 2>/dev/null; wait "$opid" 2>/dev/null
  watch_stop
  rule
  if ((rc == 0)); then RESULTS+=("${G}✔${Z} act $n  $title"); else RESULTS+=("${R}✖${Z} act $n  $title"); fi
  ((rc == 0)) || export CHAOS_HOSPITALS="$base"
  recover
  overview "network after act $n"
  pause "next act"
}

clear 2>/dev/null
printf "${B}saga · chaos demo${Z}  ${D}%s · hospitals: %s · faults injected with Pumba${Z}\n" "$CHAOS_TARGET" "$(for h in $CHAOS_HOSPITALS; do printf '%s ' "$(hname "$h")"; done)"
rule
say "checking the network before we break it"
preflight
printf "  ${G}✔ every hospital healthy, every link up, PD leader: %s${Z}\n" "$(hname "$(leader)")"
browser "open three tabs: $(console a)" "                     $(console b)" "                     $(console c)" "Network page on each: every hospital green"
pause "begin"

act 1 "A hospital loses its internet" uplink-cut \
  "Oran's uplink is cut for 60 seconds (Pumba netem: 100% packet loss)." \
  "Oran keeps working inside the hospital; Alger and Constantine see it" \
  "go offline; a message sent to Oran waits and arrives exactly once." \
  --args b 60s \
  --look "Alger's Network page: Oran turns offline" \
         "$(door b) (Oran's local door): still works for its staff" \
         "after the cut: Oran back online, nothing lost"

act 2 "The PD leader crashes" pd-leader-kill \
  "The hospital running the PD leader loses its PD process (Pumba stop)." \
  "The two others elect a new leader within seconds; the crashed PD" \
  "comes back as a follower and catches up. Consoles are not affected." \
  --args 20s \
  --look "any console: keeps working the whole time" \
         "watch the feed: 'PD leader: X → Y'"

act 3 "PD loses its majority" pd-quorum-loss \
  "Two of the three PD voters stop. PD cannot decide anything any more," \
  "but hospitals never block on it: they keep exchanging messages from" \
  "their cached member list, and PD heals when the voters return." \
  --args 60s \
  --look "consoles: patients, records and requests still work" \
         "feed: 'keeps running on its cached member list'"

act 4 "A slow, unreliable network" bad-network \
  "Alger's and Oran's links get 800 ms of delay, 300 ms jitter (Pumba netem)." \
  "Everything gets slower, nothing breaks, and PD keeps its leader." \
  --args delay 60s \
  --look "consoles: slower but working"

act 5 "A database freezes" db-pause \
  "Constantine's PostgreSQL is frozen for 45 seconds (Pumba pause)." \
  "Its console errors while frozen; the other hospitals are unaffected;" \
  "its outbox drains and WAL archiving resumes when it thaws." \
  --args c 45s \
  --look "$(console c): errors during the freeze, then recovers" \
         "Alger and Oran: unaffected"

act 6 "A backup replica goes away" backup-agent-down \
  "One of Alger's backup replicas is stopped. Alger keeps archiving and" \
  "queues for the missing replica, which catches up in order on return." \
  "Files on the replica are encrypted: it cannot read Alger's data." \
  --args a 45s

NEW=${DEMO_NEW_HOSPITAL:-d}
act 7 "A new hospital joins the network" add-node \
  "Tlemcen (node-$NEW) is created on the VPS, signed on the admin's laptop" \
  "(the root key never leaves it), then started. PD admits it as a learner," \
  "every hospital links to it and its backups are placed on two peers." \
  --joining "$NEW" \
  --args "$NEW" \
  --look "Network page: Tlemcen appears and links to every hospital" \
         "Backups panel: Tlemcen's copies appear on two peers" \
         "$(console "$NEW") once it is up"

echo
printf "${B}scorecard${Z}\n"
rule
for r in ${RESULTS[@]+"${RESULTS[@]}"}; do printf "  %b\n" "$r"; done
rule

#!/bin/sh
# Linux, read-only. Report totals only. Never read the agent environment or logs.
set -eu
export LC_ALL=C

case $# in
  0)
    main_pid=$(systemctl show -p MainPID --value nre-agent.service 2>/dev/null || true)
    service=1 ;;
  1) main_pid=$1; service=0 ;;
  *) echo 'Usage: sh scripts/diagnose-agent.sh [PID]' >&2; exit 2 ;;
esac
case $main_pid in
  0|''|*[!0-9]*) echo 'No running nre-agent.service found. Supply its numeric PID.' >&2; exit 1 ;;
esac
if [ ! -r "/proc/$main_pid/status" ]; then
  echo 'Process unavailable or access denied.' >&2
  exit 1
fi

printf 'sample_utc=%s main_pid=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$main_pid"
group=$(awk -F: '$1 == "0" {print $3}' "/proc/$main_pid/cgroup" 2>/dev/null || true)
cg=/sys/fs/cgroup$group
pids=$main_pid
case $group in
  ''|*/../*|*/..) cg= ;;
esac
if [ -n "$cg" ] && [ -r "$cg/memory.stat" ]; then
  printf 'cgroup_v2 current_bytes=%s peak_bytes=%s ' \
    "$(cat "$cg/memory.current" 2>/dev/null || echo n/a)" \
    "$(cat "$cg/memory.peak" 2>/dev/null || echo n/a)"
  awk '$1 ~ /^(anon|file|sock|kernel)$/ {v[$1]=$2}
    END {split("anon file sock kernel", fields)
      for (i=1;i<=4;i++) {k=fields[i]; printf "%s_bytes=%s ", k, (k in v ? v[k] : "n/a")}
      print ""}' "$cg/memory.stat"
  if [ -r "$cg/memory.events" ]; then
    awk '/^oom(_kill)? / {print "cgroup_" $1 "=" $2}' "$cg/memory.events"
  fi
  if [ "$service" = 1 ] && [ "$group" != / ] && [ -r "$cg/cgroup.procs" ]; then
    pids=$(cat "$cg/cgroup.procs")
  fi
else
  echo 'cgroup_v2=n/a'
fi

for pid in $pids; do
  proc=/proc/$pid
  printf 'pid=%s ' "$pid"
  awk '/^VmRSS:/ {rss=$2} END {printf "rss_kib=%s ",rss==""?"n/a":rss}' "$proc/status" 2>/dev/null ||
    { echo 'process=n/a'; continue; }
  # Match this process's socket inodes within its network namespace. Neither
  # endpoints nor non-socket file names are included in the report.
  if ! fds=$(ls -l "$proc/fd" 2>/dev/null); then
    echo 'sockets=n/a'
    continue
  fi
  inodes=$(printf '%s\n' "$fds" | sed -n 's/.* -> socket:\[\([0-9]*\)\]$/\1/p')
  for proto in tcp udp; do
    set --
    for table in "$proc/net/$proto" "$proc/net/${proto}6"; do
      if [ -r "$table" ]; then set -- "$@" "$table"; fi
    done
    if [ "$#" = 0 ]; then
      printf '%s=n/a ' "$proto"
      continue
    fi
    printf '%s\n' "$inodes" | awk -v proto="$proto" '
      function hex(s, n,i) {
        n=0
        for (i=1; i<=length(s); i++) n=n*16+index("0123456789ABCDEF",toupper(substr(s,i,1)))-1
        return n
      }
      FILENAME=="-" {if ($1!="") fd[$1]=1; next}
      $10 in fd {
        if (proto=="tcp" && $4=="0A") {listeners++; next}
        if (proto=="tcp" && $4=="01") established++
        count++
        split($5,q,":"); tx+=hex(q[1]); rx+=hex(q[2])
      }
      END {
        if (proto=="tcp") printf "tcp_listen=%d tcp_established=%d ", listeners,established
        else printf "udp_sockets=%d ",count
        printf "%s_tx_queue_bytes=%.0f %s_rx_queue_bytes=%.0f ", proto,tx,proto,rx
      }' - "$@" 2>/dev/null || printf '%s=n/a ' "$proto"
  done
  echo
done

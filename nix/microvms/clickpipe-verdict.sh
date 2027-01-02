#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 3 ] && ! { [ "$#" -eq 4 ] && [ "$4" = --wait-for-sample ]; }; then
  echo "usage: $0 LOG DURATION_SEC BROKER [--wait-for-sample]" >&2
  exit 2
fi
log=$1
duration=$2
broker=$3
case "$broker" in
  nats|redpanda) ;;
  *) echo "unknown broker: $broker" >&2; exit 2 ;;
esac

# The monitor sleeps 30s *after* its queries. Under load a healthy sample
# can take longer than 45s. A live runner can wait for the next one until
# the 90s gap limit. Offline replay always evaluates the transcript as-is.
latest_rows() {
  tac "$log" | grep -am1 'XTCP2_CLICKPIPE_ROWS ' || true
}
if [ "$#" -eq 4 ]; then
  last=$(latest_rows)
  stamp=${last#*XTCP2_CLICKPIPE_ROWS }
  if [ -n "$stamp" ] && epoch=$(date -u -d "${stamp%% *}" +%s 2>/dev/null); then
    age=$(( $(date +%s) - epoch ))
    if (( age > 45 && age < 90 )); then
      echo "Waiting up to $((90 - age))s for a fresh ClickHouse sample"
      for ((i = age; i < 90; i++)); do
        sleep 1
        if [ "$(latest_rows)" != "$last" ]; then break; fi
      done
    fi
  fi
fi
exec gawk -v broker="$broker" -v duration="$duration" -f "${verdict:-$(dirname "$0")/clickpipe-verdict.awk}" < "$log"

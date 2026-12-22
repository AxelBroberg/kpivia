#!/usr/bin/env bash
# Turns the nightly reset of the demo on or off. Run as root on the demo server.
#
#   bin/reset-timer.sh off      # keep everything visitors and the owner create
#   bin/reset-timer.sh on       # the next 03:30 UTC run restores the last snapshot
#   bin/reset-timer.sh status
#
# "off" also leaves a marker file so that re-running bootstrap.sh does not switch the
# timer back on. Turning it on does not reset anything by itself.
set -euo pipefail
cd "$(dirname "$0")/.."
marker=.reset-disabled
case "${1:-status}" in
  off)
    touch "$marker"
    systemctl disable --now kpivia-demo-reset.timer
    echo "Nightly reset is OFF. Nothing is restored or deleted until you turn it on."
    ;;
  on)
    rm -f "$marker"
    systemctl enable --now kpivia-demo-reset.timer
    echo "Nightly reset is ON. At the next 03:30 UTC the databases return to the last snapshot"
    echo "and uploaded files are deleted. Run bin/snapshot.sh first to keep the current databases."
    systemctl list-timers kpivia-demo-reset.timer --no-pager | head -3
    ;;
  status)
    if [ -f "$marker" ]; then echo "marker: reset disabled on purpose"; fi
    echo "timer: $(systemctl is-enabled kpivia-demo-reset.timer 2>&1 || true)"
    systemctl list-timers kpivia-demo-reset.timer --no-pager | head -3
    ;;
  *) echo "usage: $0 on|off|status" >&2; exit 2 ;;
esac

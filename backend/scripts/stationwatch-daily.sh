#!/bin/sh
set -u

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
backend_dir=$(CDPATH= cd -- "$script_dir/.." && pwd)

while true; do
	now=$(TZ=Europe/Moscow date +%s)
	next=$(TZ=Europe/Moscow date -d "today 03:00" +%s)
	if [ "$next" -le "$now" ]; then
		next=$(TZ=Europe/Moscow date -d "tomorrow 03:00" +%s)
	fi

	sleep "$((next - now))"
	if ! (cd "$backend_dir" && go run ./cmd/stationwatch "$@"); then
		echo "Station check failed; it will retry at the next scheduled time." >&2
	fi
done

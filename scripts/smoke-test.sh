#!/usr/bin/env bash
set -euo pipefail

gateway="http://127.0.0.1:${WEB_PORT:-8082}"

# A read-only lookup returns 404 once tracking and shipments can handle requests.
ready=false
for attempt in {1..30}; do
  if code=$(curl -s --max-time 2 -o /dev/null -w '%{http_code}' "$gateway/api/tracking/CI-READINESS") &&
     [[ "$code" == 404 ]]; then
    ready=true
    break
  fi
  sleep 1
done
if [[ "$ready" != true ]]; then
  echo 'Gateway or API services did not become ready' >&2
  exit 1
fi

shipment=$(curl --fail-with-body --silent --show-error --max-time 10 "$gateway/api/shipments" \
  -H 'Content-Type: application/json' \
  -d '{"origin":"Москва, Россия","destination":"Стамбул, Турция"}')
number=$(jq -er '.tracking_number | select(type == "string" and length > 0)' <<< "$shipment")
echo "Created shipment $number"

curl --fail-with-body --silent --show-error --max-time 10 "$gateway/api/tracking/$number/events" \
  -H 'Content-Type: application/json' -d '{"status":"В пути"}' |
  jq -e '.status == "В пути"' > /dev/null
echo 'Changed status to В пути'

history=$(curl --fail-with-body --silent --show-error --max-time 10 "$gateway/api/tracking/$number")
jq . <<< "$history"
jq -e --arg number "$number" '
  .tracking_number == $number and .current_status == "В пути"
  and [.history[].status] == ["Принято", "В пути"]
' <<< "$history" > /dev/null
echo 'Verified tracking history through gateway'

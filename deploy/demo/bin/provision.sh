#!/usr/bin/env bash
# Creates everything inside a freshly migrated Kpivia: administrator, the
# Meridian Tech data source, semantic models, dashboards, and the two public
# demo accounts. Called by bootstrap.sh once; the result is snapshotted and the
# nightly reset restores that snapshot. Needs: curl, jq, docker compose.
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; . ./.env; set +a

API="http://172.29.10.10:8080"          # kpivia's fixed address on the frontend network
ORIGIN="https://demo.kpivia.com"
ADMIN_EMAIL="admin@kpivia.com"
VIEWER_EMAIL="viewer@demo.kpivia.com"
ANALYST_EMAIL="analyst@demo.kpivia.com"
DEMO_PASSWORD="${DEMO_PASSWORD:-meridian-demo-2026}"   # public on the login page
CSRF=""

# The session cookie is Secure and we speak plain http to the container, so
# hand it over explicitly instead of through the cookie jar.
login_cookie=""
api_c() {
  local method=$1 path=$2 body=${3:-}
  local args=(-sS --fail-with-body -X "$method" "$API$path" -H "Origin: $ORIGIN" -H "Host: ${ORIGIN#https://}" -H "Content-Type: application/json" -H "Cookie: $login_cookie" -H "X-CSRF-Token: $CSRF")
  [ -n "$body" ] && args+=(--data "$body")
  curl "${args[@]}"
}

echo "Waiting for Kpivia..."
for _ in $(seq 1 60); do curl -fsS "$API/readyz" >/dev/null 2>&1 && break; sleep 2; done
curl -fsS "$API/readyz" >/dev/null

echo "Creating the administrator..."
hdr=$(mktemp)
resp=$(curl -sS --fail-with-body -D "$hdr" -X POST "$API/api/v1/auth/setup" -H "Origin: $ORIGIN" -H "Host: ${ORIGIN#https://}" -H "Content-Type: application/json" \
  --data "$(jq -n --arg e "$ADMIN_EMAIL" --arg p "$DEMO_ADMIN_PASSWORD" '{email:$e,displayName:"Demo administrator",password:$p}')")
login_cookie=$(grep -i '^set-cookie:' "$hdr" | head -1 | sed -E 's/^[^:]+: *([^;]+).*/\1/' | tr -d '\r')
CSRF=$(jq -r '.csrfToken' <<<"$resp"); rm -f "$hdr"
[ -n "$login_cookie" ] && [ "$CSRF" != null ] || { echo "setup failed: $resp" >&2; exit 1; }
api() { api_c "$@"; }

echo "Connecting the Meridian Tech data source..."
ds=$(api POST /api/v1/datasources "$(jq -n --arg pw "$DEMO_RO_PASSWORD" '{name:"Meridian Tech",description:"Fictional demo company. Read-only.",kind:"postgres",host:"postgres",port:5432,database:"meridian",username:"meridian_ro",password:$pw,tlsMode:"disable"}')")
ds_id=$(jq -r '.id' <<<"$ds")
api POST "/api/v1/datasources/$ds_id/sync" >/dev/null

echo "Pushing models and dashboards..."
push() {
  docker compose run --rm --no-deps -T -v "$PWD/analytics:/analytics:ro" migrate "$@" /analytics
}
for i in $(seq 1 30); do
  if push models push 2>/dev/null; then break; fi
  [ "$i" = 30 ] && { push models push; exit 1; }
  sleep 3   # the schema sync is a background job
done
push content push

echo "Creating the Q4 sales review document..."
# Documents are not part of the git-synced content kinds yet, so the example goes in through the API.
sales_id=$(api GET /api/v1/collections | jq -r '[(.items // .collections // .)[] | select(.parentId == null)][0].id')
api POST /api/v1/documents "$(jq --arg c "$sales_id" '. + {collectionId: $c}' analytics/documents/q4-sales-review.json)" >/dev/null

echo "Creating the demo accounts..."
group=$(api POST /api/v1/groups '{"name":"Demo visitors","description":"Public demo accounts"}')
group_id=$(jq -r '.id' <<<"$group")
create_user() { # email name role
  local inv token uid
  inv=$(api POST /api/v1/users "$(jq -n --arg e "$1" --arg n "$2" '{email:$e,displayName:$n}')")
  uid=$(jq -r '.user.id' <<<"$inv")
  token=$(jq -r '.url' <<<"$inv" | sed 's/.*token=//')
  curl -sS --fail-with-body -X POST "$API/api/v1/auth/invite/accept" -H "Origin: $ORIGIN" -H "Host: ${ORIGIN#https://}" -H "Content-Type: application/json" \
    --data "$(jq -n --arg t "$token" --arg n "$2" --arg p "$DEMO_PASSWORD" '{token:$t,displayName:$n,password:$p}')" >/dev/null
  api POST "/api/v1/roles/$3/assignments" "$(jq -n --arg id "$uid" '{type:"user",id:$id}')" >/dev/null
  api PUT "/api/v1/groups/$group_id/members/$uid" >/dev/null
}
create_user "$VIEWER_EMAIL" "Demo viewer" viewer
create_user "$ANALYST_EMAIL" "Demo analyst" analyst

echo "Sharing the data source and the Sales collection with the demo group..."
grant=$(jq -n --arg id "$group_id" '{principal:{type:"group",id:$id},level:"view"}')
api PUT "/api/v1/datasources/$ds_id/access" "$grant" >/dev/null
for c in $(api GET /api/v1/collections | jq -r '(.items // .collections // .)[] | select(.parentId == null) | .id'); do
  api PUT "/api/v1/collections/$c/access" "$grant" >/dev/null
done
echo "Provisioned."

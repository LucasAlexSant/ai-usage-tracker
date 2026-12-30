#!/usr/bin/env bash
# Popula a API com dados de demonstração e mostra a rejeição de eventos inválidos.
# Pode ser executado de novo: os event_id são fixos, então a API responde 409 e
# nada é contado duas vezes.
set -euo pipefail

API_URL="${API_URL:-http://localhost:8080}"
API_URL="${API_URL%/}"
created=0
duplicates=0
invalid=0
failures=0

# post <descrição> <status aceitos> <json>
post() {
  local description="$1" expected="$2" body="$3" response status
  response=$(curl -sS --max-time 15 -w '\n%{http_code}' "$API_URL/events" \
    -H 'Content-Type: application/json' -d "$body") || {
    echo "Falha de comunicação ao enviar $description" >&2
    exit 1
  }
  status="${response##*$'\n'}"
  if [[ " $expected " == *" $status "* ]]; then
    case "$status" in
      201) ((++created)) ;;
      409) ((++duplicates)) ;;
      400) ((++invalid)) ;;
    esac
    if [[ "$status" == 400 || "${VERBOSE:-0}" == 1 ]]; then
      echo "[$status] $description"
    fi
  else
    echo "[$status] $description: esperado $expected"
    failures=$((failures + 1))
  fi
  if [[ "$status" == 400 ]]; then
    echo "      ${response%%$'\n'*}"
  fi
}

# event <número> <pessoa> <ferramenta> <quantidade> <custo> <data>
event() {
  local id
  id=$(printf '00000000-0000-4000-8000-%012d' "$1")
  post "$2 $3 $6" "201 409" \
    "{\"event_id\":\"$id\",\"developer_id\":\"$2\",\"tool\":\"$3\",\"quantity\":$4,\"cost_usd\":$5,\"timestamp\":\"$6\"}"
}

curl -sf --max-time 5 "$API_URL/health" >/dev/null || {
  echo "A API não respondeu em $API_URL. Rode 'docker compose up' antes." >&2
  exit 1
}

event  1 dev-123 devin   8.5    19.13  2026-10-14T13:20:00Z
event  2 dev-123 copilot 120    4.80   2026-11-05T09:15:00Z
event  3 dev-123 bedrock 48000  18.34  2026-11-18T17:40:00Z
event  4 dev-123 devin   12.5   28.13  2026-12-02T10:30:00Z
event  5 dev-123 copilot 85     3.40   2026-12-09T14:05:00Z
event  6 dev-123 bedrock 32000  12.23  2026-12-15T10:30:00Z
event  7 dev-123 devin   4      9.00   2026-12-18T16:45:00Z
event  8 dev-456 copilot 210    8.40   2026-11-11T11:00:00Z
event  9 dev-456 copilot 95     3.80   2026-11-27T15:30:00Z
event 10 dev-456 devin   6.25   14.06  2026-12-03T08:50:00Z
event 11 dev-456 bedrock 75000  28.66  2026-12-10T19:10:00Z
event 12 dev-456 copilot 140    5.60   2026-12-17T12:25:00Z
event 13 dev-789 bedrock 150000 57.31  2026-10-29T18:00:00Z
event 14 dev-789 devin   20     45.00  2026-11-03T09:00:00Z
event 15 dev-789 bedrock 98000  37.44  2026-11-24T20:35:00Z
event 16 dev-789 bedrock 64000  24.45  2026-12-08T13:55:00Z
event 17 dev-789 devin   10.75  24.19  2026-12-16T10:10:00Z
event 18 dev-789 copilot 60     2.40   2026-12-19T17:20:00Z

echo "== Validações esperadas"
post "ferramenta e quantidade inválidas" 400 \
  '{"event_id":"00000000-0000-4000-8000-000000000101","developer_id":"dev-123","tool":"chatgpt","quantity":0,"cost_usd":1.5,"timestamp":"2026-12-15T10:30:00Z"}'
post "custo negativo e data no futuro" 400 \
  '{"event_id":"00000000-0000-4000-8000-000000000102","developer_id":"dev-123","tool":"devin","quantity":1,"cost_usd":-3,"timestamp":"2999-01-01T00:00:00Z"}'
post "todos os campos com problema" 400 \
  '{"event_id":"abc","developer_id":"","tool":null,"quantity":"dez","timestamp":"ontem"}'

echo
echo "$created criados (201) · $duplicates repetidos (409) · $invalid inválidos (400)"
if ((failures > 0)); then
  echo "$failures envio(s) com resposta inesperada." >&2
  exit 1
fi
echo "Pronto. Consulte dev-123, dev-456 ou dev-789 em 2026-12 na tela: http://localhost:4200"

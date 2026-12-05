#!/usr/bin/env bash
# Проверка HTTP API через curl.
# Требует запущенный сервер: go run .
# Запуск: ./scripts/test_api.sh [базовый URL]

set -u

BASE="${1:-http://localhost:8080}"
WALLET="550e8400-e29b-41d4-a716-446655440001"
PASSED=0
FAILED=0

# check <описание> <ожидаемый код> <фактический код> [тело]
check() {
  local desc="$1" want="$2" got="$3" body="${4:-}"
  if [ "$got" = "$want" ]; then
    echo "OK   [$got] $desc"
    PASSED=$((PASSED + 1))
  else
    echo "FAIL [$got, ожидался $want] $desc"
    [ -n "$body" ] && echo "     ответ: $body"
    FAILED=$((FAILED + 1))
  fi
}

# post <json> -> печатает "код тело"
post() {
  curl -s -o /tmp/api_body -w "%{http_code}" \
    -X POST "$BASE/wallets/change" \
    -H "Content-Type: application/json" \
    -d "$1"
  echo " $(cat /tmp/api_body)"
}

echo "Проверка API: $BASE"
echo

# GET /wallets
code=$(curl -s -o /tmp/api_body -w "%{http_code}" "$BASE/wallets")
check "GET /wallets возвращает список" 200 "$code" "$(cat /tmp/api_body)"

# GET /
code=$(curl -s -o /dev/null -w "%{http_code}" "$BASE/")
check "GET / отдаёт страницу" 200 "$code"

# Успешное пополнение
read -r code body <<<"$(post "{\"wallet_id\":\"$WALLET\",\"operation_type\":\"DEPOSIT\",\"amount\":100}")"
check "DEPOSIT 100" 200 "$code" "$body"

# Успешное списание
read -r code body <<<"$(post "{\"wallet_id\":\"$WALLET\",\"operation_type\":\"WITHDRAW\",\"amount\":100}")"
check "WITHDRAW 100" 200 "$code" "$body"

# Недостаточно средств
read -r code body <<<"$(post "{\"wallet_id\":\"$WALLET\",\"operation_type\":\"WITHDRAW\",\"amount\":999999999}")"
check "WITHDRAW больше баланса" 422 "$code" "$body"

# Неизвестный кошелёк
read -r code body <<<"$(post '{"wallet_id":"550e8400-e29b-41d4-a716-446655440999","operation_type":"DEPOSIT","amount":10}')"
check "неизвестный кошелёк" 404 "$code" "$body"

# Неверный тип операции
read -r code body <<<"$(post "{\"wallet_id\":\"$WALLET\",\"operation_type\":\"TRANSFER\",\"amount\":10}")"
check "неверный тип операции" 400 "$code" "$body"

# Неверный UUID
read -r code body <<<"$(post '{"wallet_id":"not-a-uuid","operation_type":"DEPOSIT","amount":10}')"
check "неверный UUID" 400 "$code" "$body"

# Отрицательная сумма
read -r code body <<<"$(post "{\"wallet_id\":\"$WALLET\",\"operation_type\":\"DEPOSIT\",\"amount\":-5}")"
check "отрицательная сумма" 400 "$code" "$body"

echo
echo "Итого: пройдено $PASSED, провалено $FAILED"
[ "$FAILED" -eq 0 ]

# Контрольная работа № 1. Сервис заказов

Решение [задания go-orders](https://github.com/intamyuto/go-orders).
Сервис принимает заказы, считает стоимость и хранит историю статусов в памяти.
При остановке процесса заказы теряются.

## Запуск

Из каталога `go-kr` с Go 1.22 или новее выполните

```sh
go run ./cmd/api
```

Откройте [Swagger UI](http://localhost:8080/swagger/index.html).
Если порт 8080 занят итоговым проектом, запустите
`HTTP_ADDR=:8081 go run ./cmd/api` и используйте порт 8081 в запросах.

## Пример работы

Во втором терминале выполните запросы к свежему серверу. Если заказы уже есть,
подставьте в `ID` номер из ответа на POST.

```sh
BASE=http://localhost:8080
ORDERS="$BASE/api/v1/orders"
curl -i "$BASE/health"
curl -i "$ORDERS" -H 'Content-Type: application/json' \
  -d '{"items":[{"name":"Keyboard","quantity":2,"price":150000}]}'
ID=1
curl -i "$ORDERS"
curl -i "$ORDERS/$ID"
curl -i -X PATCH "$ORDERS/$ID/status" -H 'Content-Type: application/json' \
  -d '{"status":"processing"}'
curl -i "$ORDERS/$ID/history"
```

POST возвращает 201, статус `new` и `total_price` 300000. Остальные запросы
возвращают 200. В истории будут две записи в порядке `new`, `processing`.

У заказа должна быть хотя бы одна позиция с непустым названием. Цена в копейках
и количество — положительные целые числа. Сумма должна помещаться в `int64`.
Из `new` заказ можно перевести в `processing` или `cancelled`, из `processing`
в `completed` или `cancelled`. Оба конечных статуса менять нельзя.

Неверный JSON, ID или данные дают 400, отсутствующий заказ — 404,
запрещённый переход — 409, внутренняя ошибка — 500. Пример ответа при 409

```json
{"error":"status transition is not allowed","code":"INVALID_STATUS_TRANSITION"}
```

## Устройство сервиса

- `internal/handler` разбирает JSON и преобразует ошибки в HTTP-ответы.
  Middleware пишет в JSON-лог метод, путь, код ответа, длительность и ID запроса.
  При панике клиент получает 500 без внутренних подробностей.
- `internal/service` проверяет позиции, считает сумму и разрешает переходы статусов.
  Сервис получает хранилище через интерфейс `order.Repository`.
- `internal/repository/memory` присваивает ID и сохраняет заказы. Проверка старого
  статуса, смена статуса и запись истории выполняются под одной блокировкой.

## Проверка

```sh
go test ./...
go test ./internal/service/... -cover
go test -race ./...
go vet ./...
go build ./...
```

Табличные тесты проверяют валидацию, стоимость, чтение заказов, переходы
и историю. Дополнительно проверяются HTTP-ответы и конкурирующие изменения статуса.

Для обновления [Swagger](docs/swagger.json) после изменения аннотаций выполните

```sh
go run github.com/swaggo/swag/cmd/swag@v1.16.6 init \
  -g main.go -d cmd/api,internal/handler,internal/order -o docs -ot go,json
```

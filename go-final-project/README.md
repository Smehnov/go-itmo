# Сервис заказов на Go

REST API для каталога, корзины и заказов. PostgreSQL хранит заказы и историю
статусов. Сервис корзины хранит товары в памяти до перезапуска.

[Презентация проекта (PDF, 5 слайдов)](docs/defense.pdf)

## Запуск

Нужны Docker Compose v2 и свободные порты 8080 и 55432.

```sh
cp -n .env.example .env
docker compose up --build -d
```

[Проверка сервера](http://localhost:8080/health) · [Swagger UI](http://localhost:8080/swagger/index.html)

Для доступа к корзине получите JWT через `POST /api/v1/auth/login` с именем
`demo` и паролем `DEMO_PASSWORD` из `.env`. В Swagger UI введите `Bearer <токен>`
в поле Authorize. Каталог и заказы доступны без входа.

Команда `docker compose down` останавливает сервисы и сохраняет данные PostgreSQL.

## Тесты

С Go 1.26 или новее выполните `go test ./...`. Без `TEST_DATABASE_URL` тест
PostgreSQL пропускается. Для каждого нового тома создайте базу `orders_test`
один раз, затем запустите тест.

```sh
docker compose exec -T db createdb -U orders orders_test
source .env
TEST_DATABASE_URL="$TEST_DATABASE_URL" go test -count=1 ./internal/repository/postgres
```

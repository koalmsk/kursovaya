# kursovaya

## Сервис отправлений

Из корня проекта запустите PostgreSQL и сервис (нужны Docker Compose и Go).

```sh
docker compose up -d --wait postgres
export DATABASE_URL='postgres://shipments:local-dev@127.0.0.1:55432/shipments?sslmode=disable'
go run ./cmd/shipments
```

В другом терминале создайте отправление.

```sh
curl -i http://127.0.0.1:8080/api/shipments \
  -H 'Content-Type: application/json' \
  -d '{"origin":"Москва, Россия","destination":"Стамбул, Турция"}'
```

Ответ содержит трек-номер в поле `tracking_number` и адрес карточки в заголовке
`Location`. Подставьте полученный номер в запрос:

```sh
curl http://127.0.0.1:8080/api/shipments/ТРЕК-НОМЕР
```

Статусы HTTP: 201 при создании, 200 при поиске, 404 для неизвестного номера,
400 для некорректного запроса. Для остановки сервиса нажмите Ctrl+C, затем
выполните `docker compose down`. Данные сохраняются в именованном томе.
Проверка кода: `go test ./...`.

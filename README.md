# kursovaya

## Веб-интерфейс

Запустите Docker Desktop и из корня проекта выполните:

```sh
docker compose up --build -d --wait
```

1. На [странице оператора](http://127.0.0.1:8082) создайте отправление
   «Москва, Россия → Стамбул, Турция» и скопируйте трек-номер.
2. На [странице клиента](http://127.0.0.1:8082/tracking.html) вставьте номер
   и нажмите «Найти». Появятся текущий статус и история.
3. Вернитесь на страницу оператора и смените статус. На странице клиента
   снова нажмите «Найти» и проверьте, что история обновилась.

Это учебное разделение интерфейса. Вход под ролью оператора не предусмотрен.

Compose запускает пять сервисов: frontend, gateway, shipments, tracking и
postgres. Gateway отдаёт страницу и направляет запросы в Go API.
Для остановки стека выполните `docker compose down`. Данные остаются в томе.

## Выпуск и развёртывание в Docker Swarm

GitHub Actions запускает тесты, собирает образы под Linux ARM64 и проверяет
сценарий через Compose. После успешной проверки push в main публикует четыре
образа в GHCR с полным SHA коммита. На pull request выполняются проверки.

Скопируйте полный SHA успешного запуска. На учебном Mac с Docker Desktop
и активным Swarm выполните из корня проекта:

```sh
export IMAGE_TAG='ПОЛНЫЙ_SHA_КОММИТА'
docker stack deploy --with-registry-auth -c stack.yaml kursovaya-swarm
docker stack services kursovaya-swarm
```

Если пакет GHCR приватный, перед деплоем войдите через `docker login ghcr.io`
с токеном GitHub с правом `read:packages`. Стенд использует отдельный том
PostgreSQL и порт 18082. Просмотр в браузере:

- [Оператор](http://127.0.0.1:18082/)
- [Клиент](http://127.0.0.1:18082/tracking.html)

Проверка API той же командой, что запускает CI:

```sh
WEB_PORT=18082 bash scripts/smoke-test.sh
```

Для этой команды нужны curl и jq. Стек предназначен для одноузлового
учебного Swarm. Команда `docker stack rm kursovaya-swarm` останавливает его.

## Запуск Go-сервисов отдельно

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

## Сервис отслеживания

Оставьте PostgreSQL и `shipments` запущенными. В новой вкладке терминала
из корня проекта запустите `tracking`.

```sh
export DATABASE_URL='postgres://shipments:local-dev@127.0.0.1:55432/shipments?sslmode=disable'
go run ./cmd/tracking
```

По умолчанию `tracking` слушает порт 8081 и проверяет отправления через
`shipments` на порту 8080. Адрес сервиса отправлений можно задать
переменной `SHIPMENTS_URL`.

В отдельной вкладке создайте отправление и подставьте его трек-номер.
Первое обращение к `tracking` записывает начальное событие «Принято».
Время этого события соответствует первому обращению к `tracking`.

```sh
NUMBER='ПОДСТАВЬ-ТРЕК-НОМЕР'
TRACKING="http://127.0.0.1:8081/api/tracking/$NUMBER"

curl -i "$TRACKING"
curl -i "$TRACKING/events" -H 'Content-Type: application/json' -d '{"status":"В пути"}'
curl -i "$TRACKING/events" -H 'Content-Type: application/json' -d '{"status":"Доставлено"}'
curl -i "$TRACKING"
```

Запись события возвращает 201, чтение истории — 200. Неизвестный трек-номер
возвращает 404, повторный этап и переход через этап — 409.

Обычный `go test ./...` проверяет ответы tracking на неизвестный трек-номер
и сбой shipments. Чтобы дополнительно проверить переходы и историю на
PostgreSQL, запустите базу и выполните:

```sh
TRACKING_TEST_DATABASE_URL='postgres://shipments:local-dev@127.0.0.1:55432/shipments?sslmode=disable' \
  go test -v ./cmd/tracking
```

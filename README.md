# LogsParser

Небольшой сервис на Go для тестового задания по парсингу логов.

Он читает архивы с логами из `data/`, разбирает нужные секции, сохраняет данные в PostgreSQL и отдает результат через HTTP API.

## Что используется

- Go 1.25
- PostgreSQL 16
- Docker Compose
- `net/http`
- `database/sql` + драйвер `pgx`

## Что парсится

Основной файл: `ibdiagnet2.db_csv`.

Из него используются секции:

- `NODES`
- `PORTS`
- `SYSTEM_GENERAL_INFORMATION`

Дополнительно читается `ibdiagnet2.sharp_an_info`, если он есть рядом с основным файлом.

В базе лежат четыре основные таблицы:

- `logs`
- `nodes`
- `ports`
- `nodes_info`

Топология сейчас собирается как список узлов, где у каждого узла есть порты и дополнительная информация. В этих логах я не нашел явных полей вида peer/remote, поэтому связи порт-порт отдельно не строю.

## Запуск

Сначала можно скопировать пример настроек:

```bash
cp .env.example .env
```

Потом поднять проект:

```bash
docker compose up --build -d
```

По умолчанию приложение слушает `8080`. В моей локальной `.env` стоит `PORT=8008`, поэтому Postman-коллекция настроена на `http://localhost:8008`. Если оставить порт `8080`, в коллекции надо поменять переменную `base_url`.

PostgreSQL внутри docker compose работает на `5432`. На хост он пробрасывается через `POSTGRES_PORT`, по умолчанию это `5632`.

Миграции запускаются при старте приложения. SQL-файлы лежат в `migrations/`.

## Где должны лежать логи

По ТЗ путь передается до архива внутри `data/`. Поддерживаются `.zip`, `.tar`, `.tar.gz` и `.tgz`.

Пример:

```text
data/log.zip
```

Внутри архива должен быть `ibdiagnet2.db_csv`. Файл `ibdiagnet2.sharp_an_info` можно не класть, парсер все равно продолжит работу.

Для локальной проверки можно передать и уже распакованную папку:

```text
data/log/ibdiagnet2.db_csv
data/log/ibdiagnet2.sharp_an_info
```

## API

В примерах ниже используется переменная `API_URL`. Для моей локальной `.env` это:

```bash
export API_URL=http://localhost:8008
```

Если запускать с портом по умолчанию, надо поставить `http://localhost:8080`.

### Проверка сервиса

```bash
curl "$API_URL/health"
```

### Запустить парсинг

Путь можно передать обычным текстом:

```bash
curl -X POST "$API_URL/api/v1/parse/" \
  -d 'log.zip'
```

Или JSON:

```bash
curl -X POST "$API_URL/api/v1/parse/" \
  -H 'Content-Type: application/json' \
  -d '{"path":"log.zip"}'
```

`log.zip` означает архив `data/log.zip`.

Ответ:

```json
{"log_id":1}
```

### Получить информацию о логе

```bash
curl "$API_URL/api/v1/log/1"
```

В ответе будет статус парсинга, путь до архива, количество узлов и портов.

### Получить топологию

```bash
curl "$API_URL/api/v1/topology/1"
```

Ответ содержит узлы, порты этих узлов и данные из `nodes_info`.

### Получить узел

```bash
curl "$API_URL/api/v1/node/0xswitch1"
```

В ТЗ для этой ручки нет `log_id`, поэтому я беру узел из последнего загруженного лога, где есть такой `node_guid`.

### Получить порты узла

```bash
curl "$API_URL/api/v1/port/0xswitch1"
```

Логика такая же: берется последний лог, где найден этот узел.

## Переменные окружения

```text
PORT=8080
DATABASE_URL=postgres://postgres:postgres@db:5432/logsparser?sslmode=disable
LOG_LEVEL=info
DATA_DIR=/app/data
MIGRATIONS_DIR=/app/migrations
POSTGRES_PORT=5632
```

Коротко по ним:

- `PORT` - порт HTTP-сервера
- `DATABASE_URL` - подключение к PostgreSQL
- `LOG_LEVEL` - уровень логов
- `DATA_DIR` - папка с логами внутри контейнера
- `MIGRATIONS_DIR` - папка с миграциями
- `POSTGRES_PORT` - внешний порт PostgreSQL

## Postman

В корне есть файл `LogsParser.postman_collection.json`. Его можно импортировать в Postman и запустить запросы по порядку: health, parse, log, topology, node, ports.

Коллекция использует переменную `log_path=log.zip`, поэтому перед проверкой архив должен лежать по пути `data/log.zip`.

## Быстрая проверка

```bash
go test ./...
go vet ./...
docker compose config
docker compose up --build -d
```

После запуска:

```bash
export API_URL=http://localhost:8008
curl "$API_URL/health"
curl -X POST "$API_URL/api/v1/parse/" -d 'log.zip'
curl "$API_URL/api/v1/log/1"
curl "$API_URL/api/v1/topology/1"
```

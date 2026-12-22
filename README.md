# Go Smart Meets

Сервис для расшифровки встреч: загружаете аудио -> сервис транскрибирует и генерирует summary. LLM-агент позволяет задавать вопросы о прошедших встречах.

## Как это работает

1. **Аутентификация** - регистрация/логин, JWT access-токены + refresh-токены (хранятся хешированными в Redis, с ротацией), пароли - argon2id.
2. **Загрузка аудио** - клиентский  стриминг, проверка размера и SHA-256 checksum'а на лету, объект кладётся в S3 (RustFS / MinIO), встреча создаётся в статусе `pending`.
3. **Обработка** - фоновая очередь на [River](https://riverqueue.com/) поверх Postgres: транскрипция (whisper.cpp, HTTP API) -> минута встречи -> саммари через LLM (OpenAI-совместимый API, агент на [Eino](https://github.com/cloudwego/eino)). Статусы видны через `GetMeetingStatus`, упавшую встречу можно перезапустить (`RetryMeeting`).
4. **Работа с результатом** - стриминговая выгрузка вложений (транскрипт, минуты, саммари), поиск по тексту, чат по встрече с LLM.

## Стек

- **Go** + [fx](https://github.com/uber-go/fx) (DI)
- **gRPC** + protobuf/buf; CLI-клиент на kong
- **PostgreSQL** через [sqlc](https://sqlc.dev/) (типобезопасные запросы) + миграции goose
- **River** (фоновые джобы), **Redis/Valkey** (refresh-токены, кеш)
- **S3** (aws-sdk-go-v2), **whisper.cpp** (docker), **LLM** (OpenAI-совместимый)

## Архитектура

```
cmd/smart-meets-server, cmd/smart-meets-client
  └─ internal/server, internal/client      - сборка приложения (fx), gRPC-клиент
      └─ internal/impl/service             - транспортный слой (proto + интерсепторы)
          └─ internal/app/usecase          - сценарии, dto, интерфейсы
              └─ internal/app/usecase/helper - многошаговые процессы (upload, attachments)
                  └─ internal/impl/repository, ... - БД, S3, Redis, whisper, LLM
```

Доменные типы и state machine встречи - в `internal/domain`. Каждый шаг обработки (`transcribe` -> `summary`) - отдельная River-джоба с ретраями; джобы пишут статус встречи в одной транзакции с бизнес-изменениями (UoW поверх `pgx.BeginFunc`).

## Запуск

Нужны Go, Docker (compose), goose, buf, sqlc - версии закреплены в `mise.toml`.

```bash
# сборка клиента и сервера (появятся в ./bin)
make [release]

# postgres + rustfs + valkey (docker-compose.yaml)
make up           
# # whisper.cpp 
docker compose -f docker-compose.whisper.yaml up -d

make migrate-up
make run-server   # запустит bin/smart-meets-server
make run-client   # интерактивный CLI-клиент
```

Конфигурация - `server.config.yaml` (путь задаётся `-c` или `SMART_MEETS_CONFIG`; см. `server.config.example.yaml`). Инфраструктурные порты/пароли - в `.env`. Пример рассчитан на запуск инфры из compose локально (`localhost`).

## Разработка

```bash
make gen          # sqlc generate + buf generate
make mocks        # mockery
make lint         # golangci-lint, deadcode, sqlc compile, buf lint
make test         # unit-тесты
make cover-html   # покрытие (out/coverage.html)
```

# Тестовая инфраструктура

Здесь находятся вспомогательные файлы запуска тестов. Сами Go-тесты остаются
в соответствующих пакетах, frontend-тесты — в `frontend/test`.

- `compose/integration.yaml` — изолированные PostgreSQL и сервер для интеграционных проверок.
- `compose/backup-test.yaml` — тестовый Samba-сервер.
- `compose/backup-integration.yaml` и `scripts/backup-integration.sh` — сквозная проверка резервирования и восстановления с покрытием серверного бинарника.
- `compose/prod-smoke.override.yaml` и `scripts/prod-compose-smoke.sh` — тестовые образ, секреты и порты поверх production Compose.
- `images/samba/` — Dockerfile и конфигурация тестового Samba.

Запуск из корня репозитория:

```bash
make integration-test
make storage-smoke-test
```

`make integration-test` сначала запускает пакетные Go-тесты с именем `Integration`
на PostgreSQL с совместимыми pg_dump/pg_restore, затем проверяет backup/restore через инструментированный
сервер и Samba. Профили этих интеграционных сценариев и их объединение сохраняются
в `build/release-evidence/`. Пакетные сценарии измеряют код `./internal/...`,
включая вызовы из HTTP-обработчиков в сервисы и репозитории. Обычные unit-тесты
в профиль не входят. Порт основного стека задаёт `DOCFLOW_TEST_POSTGRES_PORT`
(55432 по умолчанию), порт стека резервирования — `DOCFLOW_TEST_BACKUP_POSTGRES_PORT`
(55433 по умолчанию).
Для ручной работы с первым
стеком доступны `make integration-db-up` и `make integration-db-down`.

`make storage-smoke-test` запускает `docs/examples/docker-compose.prod.example.yaml`
с тестовым override. Он проверяет Caddy и сохранность контролей при перезапуске сервера. Отчёты находятся в
`build/transition-evidence/prod-compose-smoke/`.

Тестовые команды удаляют собственные тестовые тома при завершении. Не используйте
тестовые учётные данные и Compose override для рабочего окружения.

Покрытие frontend измеряется двумя командами из каталога `frontend`:

```bash
npm run coverage:utils
npm run coverage:components
```

Node запускает utility-тесты из свежего каталога компиляции, сохраняет карты
исходников и пишет LCOV в `build/release-evidence/frontend-coverage/utils/`.
Vitest измеряет файлы `frontend/src/**/*.{ts,tsx}` без деклараций `*.d.ts` и
записывает сводку JSON в соседний каталог `components/`. У профилей разные
наборы исходников и тестов, поэтому сводки следует читать по отдельности.

Для отдельного замера планов полнотекстового поиска, захвата outbox, журнала
и ссылок внешних ключей задайте `DOCFLOW_INTEGRATION_INDEX_REVIEW=1` и запустите
`go test ./internal/server/repository -run '^TestSearchOutboxAndJournalIndexPlansIntegration$' -v`
с DSN одноразовой базы в `DOCFLOW_INTEGRATION_DSN`. Пробные индексы создаются
в откатываемой транзакции. Измерение возвращает планы и объём обращений к
буферам без порогов по времени.

# Журнал проверки 1f5bf66845f48efa7b96e359af745386dd4bfa59

29.12.2026. Два чистых клона через git clone --no-hardlinks с полной историей. Рабочий .env не копировался. Для тестов использовались отдельные порты, временные тома и отдельные проекты Compose. Секреты и необработанные логи не включены. Linux amd64, Go 1.27.5, Make 4.4.1, Docker Engine 29.8.0, Compose v5.5.1, Python 3.14.4, Vite 8.4.2, Vitest 5.1.2, ESLint 10.16.0.

## Последовательность запусков

1. POSTGRES_VERSION=18.3 make release-gate, Node 25.9.0, npm 11.12.1. Код 2, 10/11. Docker не нашёл postgres:18.3-alpine3.25. npm ci завершился успешно с EBADENGINE для jsdom, vitest и w3c-xmlserializer. Остальные шаги прошли. Ошибка относится к сочетанию локальной конфигурации и тега контейнера.
2. docker pull postgres:18.7-alpine3.25 и POSTGRES_VERSION=18.7 make integration-test, коды 0. Версия соответствует docs/examples/.envExample. Оба инструмента PostgreSQL в образе подтвердили 18.7. Использован отдельный сервер с Go coverage. Smoke-тесты и сведение профилей завершились успешно.
3. На новом чистом клоне с Node 26.15.1 и npm 11.21.3 выполнен POSTGRES_VERSION=18.7 make release-gate, код 0. Пройдено 11/11. Ниже коды команд make по журналам этапов.

Цель Make | Первый запуск | Контрольный запуск
---|---|---
| release-assets-check | 0 | 0 |
| docs-links-check | 0 | 0 |
| frontend-ci | 0 | 0 |
| frontend-build | 0 | 0 |
| go-test | 0 | 0 |
| integration-test | 2 | 0 |
| go-vet | 0 | 0 |
| govulncheck | 0 | 0 |
| frontend-lint | 0 | 0 |
| frontend-test | 0 | 0 |
| npm-audit | 0 | 0 |

Настройки обоих прогонов для воспроизведения в одноразовом окружении с отдельными свободными портами приведены ниже. Перед запуском проверено отсутствие ранее существующих тестовых контейнеров и томов. Make удаляет тестовые тома.

```bash
export DOCFLOW_TEST_POSTGRES_PORT=56491
export DOCFLOW_TEST_BACKUP_POSTGRES_PORT=56492
export DOCFLOW_TEST_SERVER_PORT=58491
POSTGRES_VERSION=18.7 make release-gate
```

## Отдельные измерения в первом клоне

Команда | Exit | Результат
---|---|---
go test -p=4 -count=1 -covermode=set -coverpkg=./internal/... -coverprofile=../unit.out ./internal/... | 0 | Без DOCFLOW_INTEGRATION_DSN, 30 пакетов ok
npm run coverage:utils | 0 | 17 тестов, Node 25.9.0
npm run coverage:components | 0 | 221 тест, V8, один worker
go tool cover -func=../unit.out | 0 | 62,0% операторов
go tool cover -func=../merged.out | 0 | 10750/13497 (79,65%) для internal

Интеграционные профили созданы штатным tools/merge-go-coverage.py с проверкой источника и контрольных сумм. Для отчёта отдельный Python-расчёт объединил их с unit.out из того же чистого клона по пути файла и координатам блока, проверил равенство числа операторов и выбрал максимальный счётчик. Ограничение internal исключает cmd из профиля инструментированного сервера. Для покрытия не смешивались прогоны из разных клонов.

## Локальные артефакты

В рабочем каталоге build/release-evidence/audit-1f5bf66 сохранены объединённый merged.out, сводка metrics.json, профили отдельных этапов без повторяющихся записей, исходный integration-combined-coverage.out с provenance и результаты frontend. Каталог исключён из Git. В отчёт не включены необработанные логи контейнеров. Для всех трёх исходных интеграционных профилей первого клона сверены SHA-256 и идентификатор 462:1f5bf66845f48efa7b96e359af745386dd4bfa59. Сводные данные в разделе 11 доступны независимо от локальных файлов.

Контрольный запуск выполнялся после очистки стенда. Попытка запуска во время удаления временного тома была остановлена проверкой занятости до make. Вторая попытка началась с пустого стенда. Для первого прогона и контрольного использовались разные чистые деревья исходников одного коммита.

## Серверные сценарии

Шаг | Проверка | Отдельный integration-test | Контрольный gate
---|---|---|---
| smb-lock | TestSMBRoundtripIntegration | 0.04s | 0.03s |
| api-seed | TestBuiltServerControlsIntegration | 0.25s | 0.25s |
| server-backup | TestBuiltServerBackupIntegration | 8.18s | 8.20s |
| admin-replacement | TestBuiltAdminRestoreIntegration | 43.96s | 43.95s |
| admin-restored-api | TestBuiltServerControlsIntegration | 0.07s | 0.09s |
| admin-reset-v4 | TestBuiltAdminRestoreIntegration | 54.36s | 54.36s |
| admin-reset-v4-api | TestBuiltServerControlsIntegration | 0.09s | 0.07s |

Время тестов включает опрос состояния. Оно не является измерением RTO.

## Архив проверки 3719cda

Ниже приведён журнал до исправлений. Ограничения среды в этом блоке относятся к первому аудиту.


Linux amd64, Git 2.53.0, GNU Make 4.4.1, Bash 5.3.9, Python 3.14.4, Go 1.27.5, Docker Compose v5.5.1, Node 25.9.0, npm 11.12.1, TypeScript 6.0.3, Vite 8.4.2, Vitest 5.1.2, ESLint 10.16.0. Команды npm в frontend. Во временной копии установлен GOPROXY=off, отдельный GOCACHE, npm offline, DOCFLOW_INTEGRATION_DSN снят. До сборки UI для embed был создан пустой временный dist/index.html. Финальная сборка bin использовала собранный UI. Проверки в таблице сгруппированы, код 0 в группе относится к каждому успешному шагу.

Команда | Exit | Результат
---|---|---
git rev-parse HEAD, git status --short, git ls-files | 0 | Срез в 01. Для чтения использовались rg, sed, grep и просмотр файлов. Это выборка, не автоматический анализ всех строк
make docs-links-check | 0 | 11 Markdown исходного дерева
docker compose config -q | 0 | Только локальная схема, без запуска
git ls-files '*.sh' через xargs -n1 bash -n | 0 | Синтаксис отслеживаемых shell-скриптов
npm ls --all | 0 | Установленное дерево
npm run build | 0 | tsc, Vite, бюджеты. Предупреждение об импорте в 04
npm run coverage:utils | 0 | 5 файлов, Node coverage
npm run coverage:components | 0 | 44 файла, 217 тестов
npm run lint | 0 | ESLint
go mod verify | 1 | Нет локального mimetype, загрузка отключена
go build -tags webkit2_41 ./... | 1 | VCS status 128 в копии без .git, также нужен objx для mocks
go build -buildvcs=false -tags webkit2_41 . ./cmd/... ./tools/... | 0 | Компиляция точек входа
go build -buildvcs=false -tags webkit2_41 -o ./bin/ . ./cmd/... | 0 | Desktop, docflow-server, seq-init. Без упаковки Wails
go run -buildvcs=false ./tools/releasegen -source docs/releases.yaml -out internal/shared/releaseassets/current_release.yaml -wails-config wails.json -check | 0 | Артефакты согласованы
go test -tags webkit2_41 -coverprofile=go.cov ./... | 1 | DF-01, три отказа httptest listen, два setup failed из-за objx и недоступного для записи кеша модулей
go test -buildvcs=false -coverprofile=local.cov ./internal/desktop/serverclient ./internal/desktop/services ./internal/server | 0 | Повтор с loopback, 75,2%, 71,6%, 57,0%
go vet -tags webkit2_41 ./... | 1 | objx v0.8.0, не диагностическое предупреждение кода
go vet -buildvcs=false -tags webkit2_41 . ./cmd/... ./tools/... ./internal/desktop/... ./internal/server ./internal/server/repository | 0 | Только указанные пакеты
go tool cover -func=go.cov | 0 | Частичный профиль 53,8%
python3 tools/merge-go-coverage.py stamp audit 3719cda PROFILE для go.cov и local.cov, затем merge audit 3719cda all.cov go.cov local.cov | 0 | Объединены блоки set одной копии, метки созданы при обработке
go tool cover -func=all.cov, grep -v frontend/node_modules/ all.cov >project.cov, go tool cover -func=project.cov | 0 | 57,5% и 58,5%, границы в 11
go test -run '^$' -bench '^BenchmarkReportExportParallel$' -benchtime=1x -benchmem ./internal/server | 0 | Данные в 04
Тот же benchmark с -memprofile=mem вместо -benchmem, go tool pprof -top -alloc_space mem | 0 | Выделения по стекам
BUNDLE_BASELINE=$PWD/old.json node frontend/scripts/check-bundle-size.mjs | 0 | Синтетическая база с одним ключом column-oldhash.js размером 1, DF-09
go test . | 1 | Отдельная чистая копия без dist, DF-10

Не запускались npm ci, сетевые аудиты и загрузки, миграции, release-gate и Compose-стенды, поскольку установка не разрешена, а сценарии стендов удаляют тома. Для профилирования использован автономный benchmark без БД. Логи с локальными путями и данными окружения не включены. Воспроизведения в карточках, отсутствующие в этом журнале, являются предложенными тестами.

# Карта проекта и план

## Повторная проверка 1f5bf66



Проверенный кандидат содержит 822 отслеживаемых файла. В frontend/src добавлен общий хук features/statistics/useStatisticsRefresh.ts. Изменения приложения зафиксированы в 326c982, 878fd05, 1f5bf66.

## Исходный аудит 3719cda

> Ниже сохранены факты, номера строк и рекомендации на дату исходного аудита. Актуальный статус приведён в разделе 18.

Срез 3719cda24acb5d60d29b1ccd97325521a981a919, 29.12.2026. В начале только неотслеживаемый docs/audit-prompt.md. 821 файл под Git, 498 Go, 149 в frontend/src. Локальные настройки, .env и пользовательские данные не переносились. Временный каталог содержал отслеживаемые файлы и копию установленных node_modules.

Вход | Назначение | Данные и взаимодействие
---|---|---
main.go, frontend/src/main.tsx | Desktop, React 19.3.1, Ant Design 6.7.3, Zustand, Wails v2.17.2 | Встроенный dist, Wails services, HTTP через serverclient
cmd/docflow-server/main.go | API, bootstrap, maintenance, healthcheck | PostgreSQL, фоновые worker, Seq, SMB
cmd/seq-init/main.go | Инициализация логирования | Seq
tools/releasegen/main.go, tools/buildmeta/main.go | Версия, release notes, идентификатор сборки | YAML, wails.json, метаданные
tools/dbperf/main.go | Измерения SQL | Отдельная тестовая БД
Makefile, build/make, scripts, testing/scripts, tools/*.sh | Сборка, deployment и проверки | Docker Compose, Caddy, PostgreSQL, Seq, Samba в тестах

Go 1.27.5, lib/pq 1.12.3, golang-migrate 4.20.1. Frontend использует TypeScript 6.0.3 и Vite 8.4.2. Версии инфраструктурных образов зависят от окружения. Отдельная очередь сообщений для outbox не нужна, состояние хранится в PostgreSQL.

План проходов и фактический маршрут — инвентаризация, сборка и измерения в копии, сопоставление React → binding → HTTP → service → SQL, разбор фоновых операций, сверка документации, повторные проверки сбоев, реестр. В фокусе регистрация и правка документов, отчёты, контроль сроков, публикация событий и резервирование. Ролевые справочники, профиль, административные операции и интеграции исследованы выборочно.

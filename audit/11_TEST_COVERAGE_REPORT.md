# Покрытие · 1f5bf66

**Go, внутренние пакеты — 10750/13497 (79,65%) операторов.** Для каждого блока mode=set взят максимум по прогонам одного снимка. Повторно записанные блоки считаются один раз. Включены моки и вспомогательные пакеты под internal. Исполняемые команды, tools, root и сторонние файлы исключены. Исходные 58,5% были измерены без server/services, без интеграций и с другим набором пакетов. Разницу нельзя приписывать исправлениям.

Профиль | Go statements
---|---
| Без внешних сервисов | 8373/13497 (62,04%) |
| Тесты с PostgreSQL | 7004/13497 (51,89%) |
| Инструментированный сервер резервирования | 2597/11167 (23,26%) |
| Интеграции вместе | 7700/13497 (57,05%) |
| Объединение всех доступных блоков | 10750/13497 (79,65%) |

## Пакеты Go

Путь | Без стенда | Итог
---|---|---
| internal/desktop/app | 67/79 (84,81%) | 67/79 (84,81%) |
| internal/desktop/config | 33/35 (94,29%) | 33/35 (94,29%) |
| internal/desktop/logging | 109/130 (83,85%) | 109/130 (83,85%) |
| internal/desktop/operations | 34/34 (100,00%) | 34/34 (100,00%) |
| internal/desktop/serverclient | 691/915 (75,52%) | 702/915 (76,72%) |
| internal/desktop/services | 622/865 (71,91%) | 622/865 (71,91%) |
| internal/dto | 251/252 (99,60%) | 251/252 (99,60%) |
| internal/models | 169/194 (87,11%) | 179/194 (92,27%) |
| internal/server | 1653/2858 (57,84%) | 2192/2858 (76,70%) |
| internal/server/background | 91/103 (88,35%) | 91/103 (88,35%) |
| internal/server/backup | 638/1553 (41,08%) | 1135/1553 (73,08%) |
| internal/server/backup/smb | 13/113 (11,50%) | 86/113 (76,11%) |
| internal/server/config | 60/62 (96,77%) | 60/62 (96,77%) |
| internal/server/database | 166/232 (71,55%) | 198/232 (85,34%) |
| internal/server/effects | 11/14 (78,57%) | 11/14 (78,57%) |
| internal/server/liveevents | 59/71 (83,10%) | 59/71 (83,10%) |
| internal/server/logging | 33/45 (73,33%) | 39/45 (86,67%) |
| internal/server/mocks | 144/223 (64,57%) | 144/223 (64,57%) |
| internal/server/observability | 67/77 (87,01%) | 67/77 (87,01%) |
| internal/server/outbox | 103/164 (62,80%) | 129/164 (78,66%) |
| internal/server/repository | 1820/3275 (55,57%) | 2730/3275 (83,36%) |
| internal/server/security | 35/38 (92,11%) | 35/38 (92,11%) |
| internal/server/services | 1401/2021 (69,32%) | 1652/2021 (81,74%) |
| internal/server/testutil/integrationdb | 18/40 (45,00%) | 30/40 (75,00%) |
| internal/shared/attachmentname | 9/9 (100,00%) | 9/9 (100,00%) |
| internal/shared/buildinfo | 13/17 (76,47%) | 15/17 (88,24%) |
| internal/shared/logger | 14/22 (63,64%) | 22/22 (100,00%) |
| internal/shared/personalname | 16/16 (100,00%) | 16/16 (100,00%) |
| internal/shared/releaseassets | 5/7 (71,43%) | 5/7 (71,43%) |
| internal/shared/startupdiag | 28/33 (84,85%) | 28/33 (84,85%) |

## Frontend

Vitest V8 по src с исключением деклараций. Пройден 221 тест в 44 файлах. Тесты Node измеряют только загруженные утилиты. Два профиля frontend перекрываются и не складываются. Для Go line, branch, condition и процент вызванных функций не измерены.

Набор | Lines | Branches | Functions | Statements
---|---|---|---|---
| Компоненты | 69,12% | 58,21% | 61,31% | 67,87% |
| Утилиты | 82,68% | 79,01% | 94,74% | — |

### Компонентный прогон по файлам

Путь | Lines | Branches | Functions | Statements
---|---|---|---|---
| src/App.tsx | 67,07% | 50,87% | 59,09% | 67,44% |
| src/main.tsx | 0% | — | — | 0% |
| src/components/AboutProgramModal.tsx | 0% | 0% | 0% | 0% |
| src/components/AppRouter.tsx | 81,81% | 70% | 61,53% | 75% |
| src/components/DocumentComments.tsx | 100% | 92,59% | 100% | 97,87% |
| src/components/DocumentEditButton.tsx | 100% | 100% | 100% | 100% |
| src/components/DocumentFilterPanel.tsx | 100% | 50% | 100% | 100% |
| src/components/DocumentKindPage.tsx | 75% | 66,66% | 66,66% | 60% |
| src/components/DocumentListPage.tsx | 100% | — | 100% | 100% |
| src/components/DocumentListPageHeader.tsx | 100% | 100% | 100% | 100% |
| src/components/DocumentListTable.tsx | 100% | 66,66% | 75% | 80% |
| src/components/DocumentSearchPanel.tsx | 100% | 84,61% | 100% | 100% |
| src/components/DocumentViewModal.tsx | 72,72% | 79,41% | 58,82% | 71,83% |
| src/components/JournalList.tsx | 96,66% | 62,5% | 100% | 96,66% |
| src/components/LinkedDocumentBadge.tsx | 20% | 0% | 0% | 20% |
| src/components/MainLayout.tsx | 0% | 0% | 0% | 0% |
| src/components/RecentDocumentsPanel.tsx | 93,93% | 75% | 100% | 95% |
| src/components/RegistrationDeskTable.tsx | 96,15% | 88,88% | 72,72% | 84,84% |
| src/components/RelatedDocumentModal.tsx | 60% | 66,66% | 40% | 60% |
| src/components/SystemBootstrapGate.tsx | 96,55% | 93,1% | 83,33% | 96,55% |
| src/components/UserEventsModal.tsx | 95,83% | 62,5% | 91,66% | 94,11% |
| src/components/UserNameFields.tsx | 100% | 90% | 100% | 100% |
| src/components/WorkspaceEventTimeline.tsx | 100% | 86,2% | 100% | 100% |
| src/components/WorkspaceUserEventsPanel.tsx | 90% | 66,66% | 83,33% | 84,61% |
| src/components/DocumentLinks/LinkGraph.tsx | 12,5% | 0% | 0% | 11,65% |
| src/components/DocumentLinks/LinksTab.tsx | 59,33% | 44,18% | 67,5% | 60% |
| src/components/DocumentLinks/graphDate.ts | 100% | 50% | 100% | 75% |
| src/components/documentDetails/AdministrativeOrderDetails.tsx | 40% | 0% | 0% | 40% |
| src/components/documentDetails/CitizenAppealDetails.tsx | 28,57% | 0% | 0% | 28,57% |
| src/components/documentDetails/DetailPrimitives.tsx | 100% | — | 100% | 100% |
| src/components/documentDetails/IncomingDocumentDetails.tsx | 50% | 52,94% | 25% | 50% |
| src/components/documentDetails/OutgoingDocumentDetails.tsx | 100% | — | 100% | 100% |
| src/components/documentFilters/AdministrativeOrderFilters.tsx | 20% | 0% | 0% | 20% |
| src/components/documentFilters/CitizenAppealFilters.tsx | 28,57% | 0% | 0% | 28,57% |
| src/components/documentFilters/IncomingLetterFilters.tsx | 14,28% | — | 0% | 14,28% |
| src/components/documentFilters/OutgoingLetterFilters.tsx | 25% | 0% | 0% | 25% |
| src/components/documentFilters/filterPrimitives.tsx | 55,55% | 0% | 0% | 55,55% |
| src/components/documentForms/AdministrativeOrderDocumentForm.tsx | 40% | 42,85% | 12,5% | 36,36% |
| src/components/documentForms/CitizenAppealDocumentForm.tsx | 57,89% | 42,1% | 41,66% | 54,54% |
| src/components/documentForms/DocumentPersonInput.tsx | 93,75% | 84,61% | 66,66% | 86,36% |
| src/components/documentForms/IncomingLetterDocumentForm.tsx | 65,21% | 54,28% | 61,53% | 58,62% |
| src/components/documentForms/OutgoingLetterDocumentForm.tsx | 87,5% | 58,33% | 80% | 70% |
| src/components/documentForms/formBlocks.tsx | 100% | 76,47% | 100% | 100% |
| src/components/layout/AppHeader.tsx | 0% | 0% | 0% | 0% |
| src/components/layout/AppSidebar.tsx | 75% | 53,57% | 50% | 77,77% |
| src/components/layout/HeaderLandscape.tsx | 0% | 0% | 0% | 0% |
| src/components/layout/RegisterDocumentAction.tsx | 0% | 0% | 0% | 0% |
| src/components/modals/BirthdayIllustration.tsx | 100% | — | 100% | 100% |
| src/components/modals/OrganizationSetupModal.tsx | 0% | — | 0% | 0% |
| src/config/documentLinkConfig.ts | 34,61% | 10% | 60% | 34,61% |
| src/config/documentPageConfigs.tsx | 100% | 50% | 100% | 100% |
| src/constants/adminDraft.ts | 66,66% | 0% | 0% | 66,66% |
| src/constants/documentKinds.ts | 93,1% | 64,28% | 80% | 93,1% |
| src/constants/documentTypes.ts | 100% | — | 100% | 100% |
| src/events/documentEvents.ts | 100% | 100% | 100% | 100% |
| src/events/serverEvents.ts | 100% | 100% | 100% | 100% |
| src/events/userEvents.ts | 80% | 50% | 75% | 81,81% |
| src/features/deadlines/DeadlineControls.tsx | 85,82% | 75,23% | 73,68% | 72,09% |
| src/features/deadlines/deadlineEvents.ts | 100% | 66,66% | 100% | 100% |
| src/features/reports/DepartmentLoadChart.tsx | 0% | — | 0% | 0% |
| src/features/settings/AuditLogTab.tsx | 89,47% | 61,53% | 80% | 79,54% |
| src/features/settings/BackupCatalog.tsx | 89,7% | 87,23% | 79,31% | 83,87% |
| src/features/settings/BackupJournal.tsx | 96,66% | 91,66% | 93,75% | 92,68% |
| src/features/settings/BackupProgress.tsx | 100% | 100% | 100% | 100% |
| src/features/settings/BackupTab.tsx | 94,23% | 79,72% | 87,17% | 90,97% |
| src/features/settings/DeadlineExecutorsTab.tsx | 0% | 0% | 0% | 0% |
| src/features/settings/DepartmentsTab.tsx | 0% | 0% | 0% | 0% |
| src/features/settings/DocumentPeopleTab.tsx | 78,57% | 78,57% | 61,53% | 73,68% |
| src/features/settings/DocumentSectionsTab.tsx | 90,32% | 64,7% | 77,77% | 84,21% |
| src/features/settings/MigrationsTab.tsx | 65,57% | 60,97% | 50% | 66,12% |
| src/features/settings/NomenclatureTab.tsx | 60,16% | 42,85% | 61,76% | 59,01% |
| src/features/settings/OutboxTab.tsx | 84% | 53,12% | 80% | 80% |
| src/features/settings/ReferenceDirectoriesTab.tsx | 17,59% | 0% | 8,57% | 17,59% |
| src/features/settings/SystemSettingsTab.tsx | 0% | 0% | 0% | 0% |
| src/features/settings/TechnicalLogsTab.tsx | 75% | 67,56% | 52,94% | 74,5% |
| src/features/settings/UsersTab.tsx | 53,12% | 31,25% | 33,33% | 52,27% |
| src/features/settings/backupLabels.ts | 100% | 57,14% | 100% | 100% |
| src/features/statistics/DeadlineCharts.tsx | 0% | — | 0% | 0% |
| src/features/statistics/DeadlineStatisticsTab.tsx | 93,02% | 79,31% | 76,47% | 89,58% |
| src/features/statistics/DocumentCharts.tsx | 0% | — | 0% | 0% |
| src/features/statistics/DocumentStatisticsTab.tsx | 86,53% | 64,44% | 77,77% | 84,21% |
| src/features/statistics/SystemStatisticsTab.tsx | 82,6% | 88,09% | 90% | 80,64% |
| src/features/statistics/statisticsConstants.ts | 100% | — | — | 100% |
| src/features/statistics/statisticsShared.tsx | 72,22% | 21,05% | 37,5% | 65% |
| src/features/statistics/useStatisticsRefresh.ts | 100% | 100% | 100% | 100% |
| src/hooks/useBrandName.ts | 0% | 0% | 0% | 0% |
| src/hooks/useCurrentAccessSummary.ts | 77,46% | 71,79% | 100% | 80,72% |
| src/hooks/useDirectoryCrud.ts | 88% | 50% | 100% | 85,18% |
| src/hooks/useDocumentCommandKey.ts | 100% | 100% | 100% | 100% |
| src/hooks/useDocumentDetails.ts | 64,28% | 17,64% | 44,44% | 60,6% |
| src/hooks/useDocumentEdits.ts | 99,19% | 67,64% | 95,23% | 89,61% |
| src/hooks/useDocumentKindAccess.ts | 100% | — | 100% | 100% |
| src/hooks/useDocumentKindModals.ts | 90,47% | 55,55% | 100% | 92% |
| src/hooks/useDocumentKindPageAccess.ts | 100% | 80% | 100% | 100% |
| src/hooks/useDocumentListPage.ts | 98,83% | 79,31% | 96,15% | 97% |
| src/hooks/useDocumentRefresh.ts | 100% | 76,92% | 100% | 97,36% |
| src/hooks/useDocumentRegistrationActions.ts | 97,5% | 92,3% | 100% | 97,61% |
| src/hooks/useLatestRequest.ts | 100% | — | 100% | 100% |
| src/hooks/useNomenclaturesForKind.ts | 94,11% | 60% | 100% | 94,11% |
| src/hooks/useOrganizationDay.ts | 100% | 50% | 100% | 100% |
| src/hooks/useOrganizationSetup.ts | 0% | 0% | 0% | 0% |
| src/hooks/useReferenceSearch.ts | 96,87% | 85,18% | 100% | 97,14% |
| src/hooks/useSeason.ts | 100% | — | 100% | 100% |
| src/hooks/useSessionEvents.ts | 100% | 75% | 83,33% | 100% |
| src/hooks/useUserEventsSync.ts | 95,65% | 60% | 61,53% | 85,29% |
| src/modules/documentKinds/administrativeOrder/editFormValues.ts | 50% | 0% | 0% | 33,33% |
| src/modules/documentKinds/administrativeOrder/filters.ts | 100% | 100% | 100% | 100% |
| src/modules/documentKinds/administrativeOrder/index.ts | — | — | — | — |
| src/modules/documentKinds/administrativeOrder/pageConfig.tsx | 30% | 0% | 22,22% | 30% |
| src/modules/documentKinds/citizenAppeal/editFormValues.ts | 25% | 0% | 0% | 20% |
| src/modules/documentKinds/citizenAppeal/filters.ts | 100% | 91,66% | 100% | 100% |
| src/modules/documentKinds/citizenAppeal/index.ts | — | — | — | — |
| src/modules/documentKinds/citizenAppeal/pageConfig.tsx | 25% | 12,5% | 20% | 25% |
| src/modules/documentKinds/incomingLetter/editFormValues.ts | 33,33% | 0% | 0% | 25% |
| src/modules/documentKinds/incomingLetter/filters.ts | 100% | 91,66% | 100% | 100% |
| src/modules/documentKinds/incomingLetter/index.ts | — | — | — | — |
| src/modules/documentKinds/incomingLetter/pageConfig.tsx | 21,42% | 9,09% | 20% | 21,42% |
| src/modules/documentKinds/outgoingLetter/editFormValues.ts | 100% | — | 0% | 50% |
| src/modules/documentKinds/outgoingLetter/filters.ts | 100% | 100% | 100% | 100% |
| src/modules/documentKinds/outgoingLetter/index.ts | — | — | — | — |
| src/modules/documentKinds/outgoingLetter/pageConfig.tsx | 30% | 0% | 22,22% | 30% |
| src/pages/CitizenAppealsPage.tsx | 47,22% | 5,63% | 12% | 40,47% |
| src/pages/DeadlineControlsPage.tsx | 50% | 50% | 33,33% | 50% |
| src/pages/DeadlineDashboardPage.tsx | 98,5% | 80% | 76,31% | 83,03% |
| src/pages/IncomingPage.tsx | 48,61% | 7,14% | 16,66% | 42,85% |
| src/pages/LoginPage.tsx | 81,44% | 79,66% | 78,26% | 82,52% |
| src/pages/OrdersPage.tsx | 55,88% | 48,38% | 38,46% | 52,56% |
| src/pages/OutgoingPage.tsx | 50,9% | 18,18% | 22,22% | 47,54% |
| src/pages/ProfilePage.tsx | 51,85% | 62,5% | 42,85% | 50,9% |
| src/pages/ReferencesPage.tsx | 100% | — | 100% | 100% |
| src/pages/ReportsPage.tsx | 79,12% | 77,31% | 60,6% | 74,4% |
| src/pages/SettingsPage.tsx | 100% | 100% | 50% | 83,33% |
| src/pages/StatisticsPage.tsx | 92,3% | 100% | 60% | 87,5% |
| src/store/accessSummaryCache.ts | 97,14% | 83,33% | 100% | 97,29% |
| src/store/useAuthStore.ts | 74,66% | 60% | 75% | 74,39% |
| src/store/useDraftLinkStore.ts | 100% | 100% | 100% | 100% |
| src/store/useRegisterDocumentStore.ts | 100% | 50% | 100% | 100% |
| src/store/useUserEventsStore.ts | 50% | — | 50% | 66,66% |
| src/theme/AppThemeContext.ts | 0% | — | — | 0% |
| src/theme/AppThemeProvider.tsx | 0% | 0% | 0% | 0% |
| src/theme/useAppTheme.ts | 0% | 0% | 0% | 0% |
| src/utils/appError.ts | 75% | 61,42% | 88,88% | 75,43% |
| src/utils/coalescedRequest.ts | 100% | 87,5% | 100% | 100% |
| src/utils/deadlineJournal.ts | 100% | 86% | 100% | 100% |
| src/utils/dirtyForm.ts | 71,42% | 75% | 100% | 71,42% |
| src/utils/latestRequest.ts | 100% | 100% | 100% | 100% |
| src/utils/shortUserName.ts | 100% | 100% | 100% | 100% |
| src/utils/workspaceHeading.ts | 100% | 91,66% | 100% | 100% |

## Go по файлам

Путь | Statements
---|---
| internal/desktop/app/app.go | 67/79 (84,81%) |
| internal/desktop/config/config.go | 33/35 (94,29%) |
| internal/desktop/logging/logging.go | 19/26 (73,08%) |
| internal/desktop/logging/server_writer.go | 88/100 (88,00%) |
| internal/desktop/logging/wails_adapter.go | 2/4 (50,00%) |
| internal/desktop/operations/lifecycle.go | 34/34 (100,00%) |
| internal/desktop/serverclient/admin_operations.go | 11/12 (91,67%) |
| internal/desktop/serverclient/auth.go | 127/151 (84,11%) |
| internal/desktop/serverclient/backup.go | 16/37 (43,24%) |
| internal/desktop/serverclient/comments.go | 7/8 (87,50%) |
| internal/desktop/serverclient/deadline_controls.go | 6/25 (24,00%) |
| internal/desktop/serverclient/documents.go | 51/65 (78,46%) |
| internal/desktop/serverclient/errors.go | 34/40 (85,00%) |
| internal/desktop/serverclient/events.go | 88/109 (80,73%) |
| internal/desktop/serverclient/links.go | 13/15 (86,67%) |
| internal/desktop/serverclient/migrations.go | 36/43 (83,72%) |
| internal/desktop/serverclient/nomenclature.go | 34/38 (89,47%) |
| internal/desktop/serverclient/references.go | 41/63 (65,08%) |
| internal/desktop/serverclient/reporting.go | 22/32 (68,75%) |
| internal/desktop/serverclient/session.go | 69/71 (97,18%) |
| internal/desktop/serverclient/settings.go | 17/23 (73,91%) |
| internal/desktop/serverclient/statistics.go | 9/24 (37,50%) |
| internal/desktop/serverclient/system.go | 34/42 (80,95%) |
| internal/desktop/serverclient/telemetry.go | 2/3 (66,67%) |
| internal/desktop/serverclient/tls_roots.go | 6/8 (75,00%) |
| internal/desktop/serverclient/user_administration.go | 29/45 (64,44%) |
| internal/desktop/serverclient/users.go | 41/49 (83,67%) |
| internal/desktop/serverclient/workflows.go | 9/12 (75,00%) |
| internal/desktop/services/admin_audit_log_service.go | 6/6 (100,00%) |
| internal/desktop/services/administrative_order_service.go | 6/6 (100,00%) |
| internal/desktop/services/auth_service.go | 54/57 (94,74%) |
| internal/desktop/services/backup.go | 0/70 (0,00%) |
| internal/desktop/services/comment_service.go | 1/7 (14,29%) |
| internal/desktop/services/credential_service.go | 9/10 (90,00%) |
| internal/desktop/services/deadline_control_service.go | 1/45 (2,22%) |
| internal/desktop/services/department_service.go | 21/21 (100,00%) |
| internal/desktop/services/document_access_admin_service.go | 9/11 (81,82%) |
| internal/desktop/services/document_kind_service.go | 13/16 (81,25%) |
| internal/desktop/services/document_people_service.go | 1/10 (10,00%) |
| internal/desktop/services/document_query_service.go | 17/17 (100,00%) |
| internal/desktop/services/document_registration_service.go | 30/35 (85,71%) |
| internal/desktop/services/download_dir_linux.go | 20/22 (90,91%) |
| internal/desktop/services/export_file.go | 18/22 (81,82%) |
| internal/desktop/services/journal_service.go | 6/6 (100,00%) |
| internal/desktop/services/link_service.go | 12/21 (57,14%) |
| internal/desktop/services/nomenclature_service.go | 25/27 (92,59%) |
| internal/desktop/services/outbox_admin_service.go | 10/16 (62,50%) |
| internal/desktop/services/principal.go | 15/15 (100,00%) |
| internal/desktop/services/reference_service.go | 45/52 (86,54%) |
| internal/desktop/services/release_note_service.go | 53/58 (91,38%) |
| internal/desktop/services/reporting_service.go | 17/26 (65,38%) |
| internal/desktop/services/settings.go | 74/79 (93,67%) |
| internal/desktop/services/statistics_service.go | 19/47 (40,43%) |
| internal/desktop/services/system_service.go | 33/39 (84,62%) |
| internal/desktop/services/technical_logs.go | 15/18 (83,33%) |
| internal/desktop/services/theme_service.go | 41/45 (91,11%) |
| internal/desktop/services/user_event_service.go | 22/22 (100,00%) |
| internal/desktop/services/user_service.go | 23/28 (82,14%) |
| internal/desktop/services/workspace_service.go | 6/11 (54,55%) |
| internal/dto/document_commands_decode.go | 60/60 (100,00%) |
| internal/dto/mapper_audit.go | 29/30 (96,67%) |
| internal/dto/mapper_directories.go | 43/43 (100,00%) |
| internal/dto/mapper_documents.go | 109/109 (100,00%) |
| internal/dto/mapper_workflows.go | 10/10 (100,00%) |
| internal/models/deadline_control.go | 68/79 (86,08%) |
| internal/models/document.go | 6/6 (100,00%) |
| internal/models/document_cursor.go | 10/13 (76,92%) |
| internal/models/document_kind.go | 18/18 (100,00%) |
| internal/models/error_details.go | 26/26 (100,00%) |
| internal/models/errors.go | 24/24 (100,00%) |
| internal/models/migration_compatibility.go | 5/5 (100,00%) |
| internal/models/user.go | 22/23 (95,65%) |
| internal/server/admin_operations.go | 19/30 (63,33%) |
| internal/server/app.go | 114/156 (73,08%) |
| internal/server/auth.go | 197/236 (83,47%) |
| internal/server/background/lifecycle.go | 91/103 (88,35%) |
| internal/server/backup.go | 99/154 (64,29%) |
| internal/server/backup/archive.go | 94/123 (76,42%) |
| internal/server/backup/catalog.go | 98/114 (85,96%) |
| internal/server/backup/delete.go | 57/75 (76,00%) |
| internal/server/backup/operations.go | 198/262 (75,57%) |
| internal/server/backup/postgres.go | 104/137 (75,91%) |
| internal/server/backup/prepare.go | 31/41 (75,61%) |
| internal/server/backup/progress.go | 28/31 (90,32%) |
| internal/server/backup/remote.go | 14/25 (56,00%) |
| internal/server/backup/replacement.go | 82/119 (68,91%) |
| internal/server/backup/restore.go | 27/38 (71,05%) |
| internal/server/backup/secrets.go | 25/31 (80,65%) |
| internal/server/backup/service.go | 286/424 (67,45%) |
| internal/server/backup/settings.go | 51/80 (63,75%) |
| internal/server/backup/smb/client.go | 86/113 (76,11%) |
| internal/server/backup/space.go | 18/26 (69,23%) |
| internal/server/backup/space_linux.go | 3/3 (100,00%) |
| internal/server/backup/target.go | 19/24 (79,17%) |
| internal/server/blocked_restore.go | 20/43 (46,51%) |
| internal/server/comments.go | 21/25 (84,00%) |
| internal/server/config.go | 39/51 (76,47%) |
| internal/server/config/config.go | 4/4 (100,00%) |
| internal/server/config/server_env.go | 56/58 (96,55%) |
| internal/server/database/background_lease.go | 24/34 (70,59%) |
| internal/server/database/postgres.go | 174/198 (87,88%) |
| internal/server/deadline_controls.go | 12/42 (28,57%) |
| internal/server/diagnostics.go | 69/76 (90,79%) |
| internal/server/document_commands.go | 54/64 (84,38%) |
| internal/server/document_edits.go | 46/56 (82,14%) |
| internal/server/document_queries.go | 32/42 (76,19%) |
| internal/server/effects/outbox.go | 11/14 (78,57%) |
| internal/server/errors.go | 19/22 (86,36%) |
| internal/server/events.go | 119/157 (75,80%) |
| internal/server/instance.go | 9/12 (75,00%) |
| internal/server/leased_worker.go | 25/38 (65,79%) |
| internal/server/links.go | 26/30 (86,67%) |
| internal/server/liveevents/bus.go | 22/22 (100,00%) |
| internal/server/liveevents/changes.go | 37/49 (75,51%) |
| internal/server/logging/logging.go | 6/10 (60,00%) |
| internal/server/logging/seq_writer.go | 33/35 (94,29%) |
| internal/server/maintenance.go | 11/11 (100,00%) |
| internal/server/management.go | 411/460 (89,35%) |
| internal/server/migration_rollback_audit.go | 12/16 (75,00%) |
| internal/server/mocks/IncomingDocStore.go | 24/44 (54,55%) |
| internal/server/mocks/JournalStore.go | 16/20 (80,00%) |
| internal/server/mocks/LinkStore.go | 52/75 (69,33%) |
| internal/server/mocks/OutgoingDocStore.go | 20/44 (45,45%) |
| internal/server/mocks/ReferenceStore.go | 16/20 (80,00%) |
| internal/server/mocks/UserStore.go | 16/20 (80,00%) |
| internal/server/nomenclature_management.go | 59/90 (65,56%) |
| internal/server/observability/registry.go | 67/77 (87,01%) |
| internal/server/outbox/worker.go | 129/164 (78,66%) |
| internal/server/probe.go | 16/21 (76,19%) |
| internal/server/profile.go | 19/27 (70,37%) |
| internal/server/reference_management.go | 99/141 (70,21%) |
| internal/server/reporting.go | 21/25 (84,00%) |
| internal/server/reporting_export.go | 130/139 (93,53%) |
| internal/server/repository/access_filter.go | 16/16 (100,00%) |
| internal/server/repository/admin_audit_log_repo.go | 22/25 (88,00%) |
| internal/server/repository/administrative_order_repo.go | 242/283 (85,51%) |
| internal/server/repository/citizen_appeal_repo.go | 181/218 (83,03%) |
| internal/server/repository/comments.go | 34/36 (94,44%) |
| internal/server/repository/deadline_control_repo.go | 196/246 (79,67%) |
| internal/server/repository/department_repository.go | 84/108 (77,78%) |
| internal/server/repository/document_access_repo.go | 54/66 (81,82%) |
| internal/server/repository/document_command_idempotency.go | 29/38 (76,32%) |
| internal/server/repository/document_cursor.go | 8/9 (88,89%) |
| internal/server/repository/document_edits.go | 43/54 (79,63%) |
| internal/server/repository/document_people.go | 57/66 (86,36%) |
| internal/server/repository/document_registration.go | 85/106 (80,19%) |
| internal/server/repository/document_registration_link.go | 18/21 (85,71%) |
| internal/server/repository/document_repo.go | 22/26 (84,62%) |
| internal/server/repository/document_search.go | 36/42 (85,71%) |
| internal/server/repository/document_visibility.go | 16/19 (84,21%) |
| internal/server/repository/document_visibility_scopes.go | 20/20 (100,00%) |
| internal/server/repository/incoming_doc_repo.go | 287/339 (84,66%) |
| internal/server/repository/journal_repo.go | 17/19 (89,47%) |
| internal/server/repository/link_repo.go | 81/98 (82,65%) |
| internal/server/repository/nomenclature_repo.go | 81/102 (79,41%) |
| internal/server/repository/outbox_repo.go | 88/104 (84,62%) |
| internal/server/repository/outgoing_doc_repo.go | 171/196 (87,24%) |
| internal/server/repository/reference_repo.go | 117/150 (78,00%) |
| internal/server/repository/reporting_repo.go | 118/133 (88,72%) |
| internal/server/repository/section_worker.go | 65/73 (89,04%) |
| internal/server/repository/sections.go | 69/85 (81,18%) |
| internal/server/repository/server_session_repo.go | 24/29 (82,76%) |
| internal/server/repository/settings.go | 25/29 (86,21%) |
| internal/server/repository/sql_values.go | 3/3 (100,00%) |
| internal/server/repository/statistics_repo.go | 146/168 (86,90%) |
| internal/server/repository/user_event_repo.go | 49/55 (89,09%) |
| internal/server/repository/user_repo.go | 191/254 (75,20%) |
| internal/server/repository/workspace_documents.go | 34/38 (89,47%) |
| internal/server/repository/workspace_repo.go | 1/1 (100,00%) |
| internal/server/sections.go | 20/33 (60,61%) |
| internal/server/security/password.go | 35/38 (92,11%) |
| internal/server/services/admin_audit_log_service.go | 11/14 (78,57%) |
| internal/server/services/admin_number_override.go | 10/11 (90,91%) |
| internal/server/services/administrative_order_command_handler.go | 130/155 (83,87%) |
| internal/server/services/administrative_order_query_handler.go | 10/10 (100,00%) |
| internal/server/services/administrative_order_service.go | 23/29 (79,31%) |
| internal/server/services/citizen_appeal_command_handler.go | 163/194 (84,02%) |
| internal/server/services/citizen_appeal_query_handler.go | 10/10 (100,00%) |
| internal/server/services/comment_service.go | 12/13 (92,31%) |
| internal/server/services/deadline_control_service.go | 316/431 (73,32%) |
| internal/server/services/document_access_service.go | 106/130 (81,54%) |
| internal/server/services/document_correspondent.go | 11/13 (84,62%) |
| internal/server/services/document_kind_command_handler.go | 42/46 (91,30%) |
| internal/server/services/document_kind_query_handler.go | 8/8 (100,00%) |
| internal/server/services/document_pages.go | 5/5 (100,00%) |
| internal/server/services/document_query_engine.go | 45/51 (88,24%) |
| internal/server/services/document_registration_link.go | 16/18 (88,89%) |
| internal/server/services/incoming_letter_command_handler.go | 125/149 (83,89%) |
| internal/server/services/incoming_letter_query_handler.go | 10/10 (100,00%) |
| internal/server/services/journal_service.go | 13/13 (100,00%) |
| internal/server/services/link_service.go | 203/232 (87,50%) |
| internal/server/services/outbox_admin_service.go | 12/13 (92,31%) |
| internal/server/services/outgoing_letter_command_handler.go | 92/115 (80,00%) |
| internal/server/services/outgoing_letter_query_handler.go | 11/11 (100,00%) |
| internal/server/services/reporting_service.go | 47/70 (67,14%) |
| internal/server/services/statistics_service.go | 173/199 (86,93%) |
| internal/server/services/user_event_service.go | 28/30 (93,33%) |
| internal/server/services/workspace_service.go | 20/41 (48,78%) |
| internal/server/session_cleanup.go | 12/17 (70,59%) |
| internal/server/settings_management.go | 43/54 (79,63%) |
| internal/server/statistics.go | 43/74 (58,11%) |
| internal/server/system.go | 60/71 (84,51%) |
| internal/server/technical_logs.go | 71/84 (84,52%) |
| internal/server/telemetry.go | 34/45 (75,56%) |
| internal/server/testutil/integrationdb/document_people.go | 3/4 (75,00%) |
| internal/server/testutil/integrationdb/integrationdb.go | 27/36 (75,00%) |
| internal/server/user_administration.go | 97/138 (70,29%) |
| internal/server/users.go | 106/147 (72,11%) |
| internal/server/workflows.go | 8/31 (25,81%) |
| internal/shared/attachmentname/filename.go | 9/9 (100,00%) |
| internal/shared/buildinfo/buildinfo.go | 15/17 (88,24%) |
| internal/shared/logger/logger.go | 22/22 (100,00%) |
| internal/shared/personalname/name.go | 16/16 (100,00%) |
| internal/shared/releaseassets/version.go | 5/7 (71,43%) |
| internal/shared/startupdiag/startupdiag.go | 28/33 (84,85%) |

## Операторы внутри функций Go

Нулевое значение означает, что при этих запусках не зарегистрировано исполнение. Это не доказывает отсутствие теста или недостижимость функции.

```text
internal/desktop/app/app.go:35: NewDesktopServerClient 100.0%
internal/desktop/app/app.go:48: NewWailsOptions 100.0%
internal/desktop/app/app.go:54: newWailsOptionsWithDependencies 87.3%
internal/desktop/app/app.go:193: formatBackendError 73.7%
internal/desktop/config/config.go:26: Load 100.0%
internal/desktop/config/config.go:45: GetDefaultConfigPath 100.0%
internal/desktop/config/config.go:53: firstConfigPath 83.3%
internal/desktop/config/config.go:65: getDefaultConfigPathCandidates 100.0%
internal/desktop/config/config.go:71: buildDefaultConfigPathCandidates 93.8%
internal/desktop/logging/logging.go:22: SetUserIDProvider 100.0%
internal/desktop/logging/logging.go:27: currentUserIDProvider 100.0%
internal/desktop/logging/logging.go:39: Handle 100.0%
internal/desktop/logging/logging.go:49: WithAttrs 100.0%
internal/desktop/logging/logging.go:53: WithGroup 100.0%
internal/desktop/logging/logging.go:57: Init 0.0%
internal/desktop/logging/logging.go:75: Write 100.0%
internal/desktop/logging/server_writer.go:32: NewServerAsyncWriter 100.0%
internal/desktop/logging/server_writer.go:39: Write 88.9%
internal/desktop/logging/server_writer.go:56: parseTechnicalLogEvent 93.8%
internal/desktop/logging/server_writer.go:81: addTechnicalLogAttribute 72.2%
internal/desktop/logging/server_writer.go:119: sensitiveTechnicalLogKey 100.0%
internal/desktop/logging/server_writer.go:132: start 84.8%
internal/desktop/logging/server_writer.go:181: send 100.0%
internal/desktop/logging/server_writer.go:191: reportDropped 100.0%
internal/desktop/logging/server_writer.go:195: Close 100.0%
internal/desktop/logging/wails_adapter.go:13: NewWailsAdapter 100.0%
internal/desktop/logging/wails_adapter.go:17: Print 0.0%
internal/desktop/logging/wails_adapter.go:18: Trace 0.0%
internal/desktop/logging/wails_adapter.go:19: Debug 0.0%
internal/desktop/logging/wails_adapter.go:20: Info 0.0%
internal/desktop/logging/wails_adapter.go:21: Warning 0.0%
internal/desktop/logging/wails_adapter.go:23: Error 100.0%
internal/desktop/logging/wails_adapter.go:27: Fatal 0.0%
internal/desktop/operations/lifecycle.go:20: NewLifecycle 100.0%
internal/desktop/operations/lifecycle.go:29: OperationContext 100.0%
internal/desktop/operations/lifecycle.go:59: Shutdown 100.0%
internal/desktop/serverclient/admin_operations.go:23: GetAdminAuditLog 80.0%
internal/desktop/serverclient/admin_operations.go:32: GetOutboxStats 100.0%
internal/desktop/serverclient/admin_operations.go:38: GetFailedOutboxEvents 100.0%
internal/desktop/serverclient/admin_operations.go:44: RequeueOutboxEvent 100.0%
internal/desktop/serverclient/auth.go:30: NeedsInitialSetup 76.9%
internal/desktop/serverclient/auth.go:52: InitialSetup 71.4%
internal/desktop/serverclient/auth.go:73: UpdateProfile 100.0%
internal/desktop/serverclient/auth.go:87: Login 83.8%
internal/desktop/serverclient/auth.go:135: Logout 89.3%
internal/desktop/serverclient/auth.go:174: Me 92.3%
internal/desktop/serverclient/auth.go:194: ChangePassword 87.5%
internal/desktop/serverclient/auth.go:219: ChangeRequiredPassword 71.4%
internal/desktop/serverclient/auth.go:240: authenticatedRequest 100.0%
internal/desktop/serverclient/auth.go:244: authenticatedRequestWithBody 90.9%
internal/desktop/serverclient/backup.go:27: StartBackupOperation 85.7%
internal/desktop/serverclient/backup.go:40: GetBackupOperation 76.9%
internal/desktop/serverclient/backup.go:59: CancelBackupOperation 0.0%
internal/desktop/serverclient/backup.go:63: ListBackupCopies 0.0%
internal/desktop/serverclient/backup.go:69: GetBackupSettings 0.0%
internal/desktop/serverclient/backup.go:74: SaveBackupSettings 0.0%
internal/desktop/serverclient/backup.go:77: CheckBackupConnection 0.0%
internal/desktop/serverclient/backup.go:80: StartBackup 0.0%
internal/desktop/serverclient/backup.go:85: ListBackups 0.0%
internal/desktop/serverclient/backup.go:90: CancelBackup 0.0%
internal/desktop/serverclient/backup.go:94: RetryBackup 0.0%
internal/desktop/serverclient/comments.go:16: commentsPath 100.0%
internal/desktop/serverclient/comments.go:18: ListComments 100.0%
internal/desktop/serverclient/comments.go:24: AddComment 75.0%
internal/desktop/serverclient/deadline_controls.go:27: deadlineClientRequest 100.0%
internal/desktop/serverclient/deadline_controls.go:34: ListDeadlineExecutors 0.0%
internal/desktop/serverclient/deadline_controls.go:43: SaveExternalDeadlineExecutor 0.0%
internal/desktop/serverclient/deadline_controls.go:50: ListDeadlineControls 0.0%
internal/desktop/serverclient/deadline_controls.go:53: CreateDeadlineControl 0.0%
internal/desktop/serverclient/deadline_controls.go:56: UpdateDeadlineControl 0.0%
internal/desktop/serverclient/deadline_controls.go:59: CompleteDeadlineControl 100.0%
internal/desktop/serverclient/deadline_controls.go:62: CancelDeadlineControl 0.0%
internal/desktop/serverclient/deadline_controls.go:65: CreateDeadlineSeries 0.0%
internal/desktop/serverclient/deadline_controls.go:68: GetDeadlineSeries 0.0%
internal/desktop/serverclient/deadline_controls.go:71: UpdateDeadlineSeries 0.0%
internal/desktop/serverclient/deadline_controls.go:74: StopDeadlineSeries 0.0%
internal/desktop/serverclient/deadline_controls.go:77: ResumeDeadlineSeries 100.0%
internal/desktop/serverclient/deadline_controls.go:81: PreviewDeadlineSeriesResume 0.0%
internal/desktop/serverclient/documents.go:35: GetDocumentCard 83.3%
internal/desktop/serverclient/documents.go:46: ListDocuments 88.9%
internal/desktop/serverclient/documents.go:62: RegisterDocument 100.0%
internal/desktop/serverclient/documents.go:70: UpdateDocument 85.7%
internal/desktop/serverclient/documents.go:82: CreateAdminDocumentDraft 100.0%
internal/desktop/serverclient/documents.go:90: commandIdempotencyKey 85.7%
internal/desktop/serverclient/documents.go:102: documentCommandStringField 81.8%
internal/desktop/serverclient/documents.go:119: doDocumentCommand 60.0%
internal/desktop/serverclient/documents.go:139: SearchDocuments 75.0%
internal/desktop/serverclient/documents.go:147: DocumentEdit 0.0%
internal/desktop/serverclient/errors.go:13: validRequestID 100.0%
internal/desktop/serverclient/errors.go:20: responseRequestID 100.0%
internal/desktop/serverclient/errors.go:24: decodeAuthError 82.9%
internal/desktop/serverclient/events.go:29: ConfigureEvents 100.0%
internal/desktop/serverclient/events.go:35: startSessionEvents 78.6%
internal/desktop/serverclient/events.go:80: observeOperation 73.7%
internal/desktop/serverclient/events.go:108: reconnectEvents 77.5%
internal/desktop/serverclient/events.go:167: readEvents 94.7%
internal/desktop/serverclient/links.go:29: LinkDocuments 75.0%
internal/desktop/serverclient/links.go:37: UnlinkDocument 100.0%
internal/desktop/serverclient/links.go:41: GetDocumentLinks 100.0%
internal/desktop/serverclient/links.go:47: GetDocumentFlow 75.0%
internal/desktop/serverclient/links.go:55: GetDocumentJournal 100.0%
internal/desktop/serverclient/migrations.go:45: New 100.0%
internal/desktop/serverclient/migrations.go:49: NewWithOptions 80.0%
internal/desktop/serverclient/migrations.go:66: isLoopbackHost 100.0%
internal/desktop/serverclient/migrations.go:74: Status 0.0%
internal/desktop/serverclient/migrations.go:78: Apply 100.0%
internal/desktop/serverclient/migrations.go:82: Rollback 100.0%
internal/desktop/serverclient/migrations.go:92: do 82.6%
internal/desktop/serverclient/migrations.go:126: ServerURL 100.0%
internal/desktop/serverclient/nomenclature.go:43: ListNomenclature 91.7%
internal/desktop/serverclient/nomenclature.go:62: ListActiveNomenclature 83.3%
internal/desktop/serverclient/nomenclature.go:72: CreateNomenclature 80.0%
internal/desktop/serverclient/nomenclature.go:81: UpdateNomenclature 87.5%
internal/desktop/serverclient/nomenclature.go:94: DeleteNomenclature 100.0%
internal/desktop/serverclient/nomenclature.go:102: nomenclatureItemPath 100.0%
internal/desktop/serverclient/references.go:29: ListOrganizations 80.0%
internal/desktop/serverclient/references.go:38: ResolveOrganization 75.0%
internal/desktop/serverclient/references.go:46: UpdateOrganization 100.0%
internal/desktop/serverclient/references.go:54: DeleteOrganization 75.0%
internal/desktop/serverclient/references.go:62: MergeOrganizations 81.8%
internal/desktop/serverclient/references.go:81: ListResolutionExecutors 80.0%
internal/desktop/serverclient/references.go:90: UpdateResolutionExecutor 100.0%
internal/desktop/serverclient/references.go:98: DeleteResolutionExecutor 75.0%
internal/desktop/serverclient/references.go:106: referenceListPath 80.0%
internal/desktop/serverclient/references.go:115: referenceItemPath 100.0%
internal/desktop/serverclient/references.go:122: ListDocumentPeople 0.0%
internal/desktop/serverclient/references.go:129: SaveDocumentPerson 0.0%
internal/desktop/serverclient/references.go:139: DeleteDocumentPerson 0.0%
internal/desktop/serverclient/reporting.go:22: RunReport 75.0%
internal/desktop/serverclient/reporting.go:30: GetReportFilters 75.0%
internal/desktop/serverclient/reporting.go:38: ExportReport 66.7%
internal/desktop/serverclient/session.go:26: SessionState 100.0%
internal/desktop/serverclient/session.go:32: sessionStateLocked 100.0%
internal/desktop/serverclient/session.go:37: SetSessionEndedHandler 100.0%
internal/desktop/serverclient/session.go:43: sessionForRequest 100.0%
internal/desktop/serverclient/session.go:48: endSession 100.0%
internal/desktop/serverclient/session.go:74: doAuthenticated 97.1%
internal/desktop/serverclient/session.go:114: withRequestSession 100.0%
internal/desktop/serverclient/session.go:118: matchesSession 100.0%
internal/desktop/serverclient/session.go:133: Read 83.3%
internal/desktop/serverclient/session.go:143: Close 100.0%
internal/desktop/serverclient/settings.go:24: ListSettings 75.0%
internal/desktop/serverclient/settings.go:32: GetSystemSetting 85.7%
internal/desktop/serverclient/settings.go:44: UpdateSystemSetting 100.0%
internal/desktop/serverclient/settings.go:52: settingPath 100.0%
internal/desktop/serverclient/settings.go:60: QueryLogs 0.0%
internal/desktop/serverclient/statistics.go:43: getStatistics 75.0%
internal/desktop/serverclient/statistics.go:51: GetDocumentStatistics 100.0%
internal/desktop/serverclient/statistics.go:55: GetDocumentReport 80.0%
internal/desktop/serverclient/statistics.go:64: GetDocumentFilterOptions 0.0%
internal/desktop/serverclient/statistics.go:68: GetDeadlineStatistics 0.0%
internal/desktop/serverclient/statistics.go:72: GetDeadlineReport 0.0%
internal/desktop/serverclient/statistics.go:81: GetDeadlineFilterOptions 0.0%
internal/desktop/serverclient/statistics.go:85: GetSystemStatistics 0.0%
internal/desktop/serverclient/statistics.go:89: GetWorkspaceDocuments 100.0%
internal/desktop/serverclient/statistics.go:93: Registrations 0.0%
internal/desktop/serverclient/system.go:34: Error 0.0%
internal/desktop/serverclient/system.go:35: Unwrap 100.0%
internal/desktop/serverclient/system.go:37: SystemRequestErrorKind 75.0%
internal/desktop/serverclient/system.go:45: SystemStatus 83.3%
internal/desktop/serverclient/system.go:56: Compatibility 0.0%
internal/desktop/serverclient/system.go:60: compatibility 90.0%
internal/desktop/serverclient/system.go:76: doSystemGET 84.2%
internal/desktop/serverclient/telemetry.go:14: SendTechnicalLogs 66.7%
internal/desktop/serverclient/tls_roots.go:15: newHTTPClient 75.0%
internal/desktop/serverclient/user_administration.go:33: GetUserAccessProfile 71.4%
internal/desktop/serverclient/user_administration.go:45: UpdateUserAccessProfile 75.0%
internal/desktop/serverclient/user_administration.go:53: ListDepartments 75.0%
internal/desktop/serverclient/user_administration.go:61: CreateDepartment 80.0%
internal/desktop/serverclient/user_administration.go:73: UpdateDepartment 87.5%
internal/desktop/serverclient/user_administration.go:89: DeleteDepartment 100.0%
internal/desktop/serverclient/user_administration.go:97: GetCurrentAccessSummary 75.0%
internal/desktop/serverclient/user_administration.go:105: ListDocumentSections 0.0%
internal/desktop/serverclient/user_administration.go:113: RebuildDocumentSections 0.0%
internal/desktop/serverclient/users.go:23: ListUsers 100.0%
internal/desktop/serverclient/users.go:31: CreateUser 75.0%
internal/desktop/serverclient/users.go:39: UpdateUser 71.4%
internal/desktop/serverclient/users.go:51: ResetUserPassword 66.7%
internal/desktop/serverclient/users.go:68: doUserRequest 100.0%
internal/desktop/serverclient/users.go:72: doUserRequestWithIdempotency 91.7%
internal/desktop/serverclient/workflows.go:23: ListUserEvents 100.0%
internal/desktop/serverclient/workflows.go:29: GetUnreadUserEventCount 100.0%
internal/desktop/serverclient/workflows.go:37: MarkDocumentUserEventsRead 0.0%
internal/desktop/serverclient/workflows.go:41: MarkAllUserEventsRead 0.0%
internal/desktop/serverclient/workflows.go:45: MarkAdministrativeOrderAcknowledged 75.0%
internal/desktop/services/admin_audit_log_service.go:14: NewAdminAuditLogService 100.0%
internal/desktop/services/admin_audit_log_service.go:20: GetAll 100.0%
internal/desktop/services/administrative_order_service.go:16: NewAdministrativeOrderService 100.0%
internal/desktop/services/administrative_order_service.go:22: MarkAcknowledged 100.0%
internal/desktop/services/auth_service.go:30: NewAuthService 100.0%
internal/desktop/services/auth_service.go:34: operationContext 100.0%
internal/desktop/services/auth_service.go:40: Login 83.3%
internal/desktop/services/auth_service.go:60: Logout 100.0%
internal/desktop/services/auth_service.go:71: currentUser 100.0%
internal/desktop/services/auth_service.go:81: ChangePassword 100.0%
internal/desktop/services/auth_service.go:91: ChangeRequiredPassword 100.0%
internal/desktop/services/auth_service.go:101: UpdateProfile 100.0%
internal/desktop/services/auth_service.go:111: GetSessionState 66.7%
internal/desktop/services/auth_service.go:118: NeedsInitialSetup 100.0%
internal/desktop/services/auth_service.go:128: InitialSetup 100.0%
internal/desktop/services/backup.go:8: StartBackupOperation 0.0%
internal/desktop/services/backup.go:18: GetBackupOperation 0.0%
internal/desktop/services/backup.go:28: CancelBackupOperation 0.0%
internal/desktop/services/backup.go:38: backupClient 0.0%
internal/desktop/services/backup.go:45: GetBackupSettings 0.0%
internal/desktop/services/backup.go:54: SaveBackupSettings 0.0%
internal/desktop/services/backup.go:63: CheckBackupConnection 0.0%
internal/desktop/services/backup.go:72: StartBackup 0.0%
internal/desktop/services/backup.go:81: ListBackups 0.0%
internal/desktop/services/backup.go:91: ListBackupCopies 0.0%
internal/desktop/services/backup.go:100: CancelBackup 0.0%
internal/desktop/services/backup.go:110: RetryBackup 0.0%
internal/desktop/services/comment_service.go:13: NewCommentService 100.0%
internal/desktop/services/comment_service.go:17: List 0.0%
internal/desktop/services/comment_service.go:23: Add 0.0%
internal/desktop/services/credential_service.go:14: NewCredentialService 100.0%
internal/desktop/services/credential_service.go:18: Read 100.0%
internal/desktop/services/credential_service.go:26: Save 100.0%
internal/desktop/services/credential_service.go:30: Forget 75.0%
internal/desktop/services/deadline_control_service.go:16: NewDeadlineControlService 100.0%
internal/desktop/services/deadline_control_service.go:19: context 0.0%
internal/desktop/services/deadline_control_service.go:24: ListExecutors 0.0%
internal/desktop/services/deadline_control_service.go:29: SaveExternalExecutor 0.0%
internal/desktop/services/deadline_control_service.go:34: List 0.0%
internal/desktop/services/deadline_control_service.go:39: Create 0.0%
internal/desktop/services/deadline_control_service.go:44: Update 0.0%
internal/desktop/services/deadline_control_service.go:49: Complete 0.0%
internal/desktop/services/deadline_control_service.go:54: Cancel 0.0%
internal/desktop/services/deadline_control_service.go:59: CreateSeries 0.0%
internal/desktop/services/deadline_control_service.go:64: GetSeries 0.0%
internal/desktop/services/deadline_control_service.go:69: UpdateSeries 0.0%
internal/desktop/services/deadline_control_service.go:74: StopSeries 0.0%
internal/desktop/services/deadline_control_service.go:79: ResumeSeries 0.0%
internal/desktop/services/deadline_control_service.go:85: PreviewResume 0.0%
internal/desktop/services/department_service.go:20: NewDepartmentService 100.0%
internal/desktop/services/department_service.go:25: GetAllDepartments 100.0%
internal/desktop/services/department_service.go:35: CreateDepartment 100.0%
internal/desktop/services/department_service.go:45: UpdateDepartment 100.0%
internal/desktop/services/department_service.go:55: DeleteDepartment 100.0%
internal/desktop/services/document_access_admin_service.go:16: NewDocumentAccessAdminService 100.0%
internal/desktop/services/document_access_admin_service.go:21: GetUserAccessProfile 80.0%
internal/desktop/services/document_access_admin_service.go:31: UpdateUserAccessProfile 80.0%
internal/desktop/services/document_kind_service.go:16: NewDocumentKindService 100.0%
internal/desktop/services/document_kind_service.go:21: GetCurrentAccessSummary 80.0%
internal/desktop/services/document_kind_service.go:30: ListDocumentSections 80.0%
internal/desktop/services/document_kind_service.go:38: RebuildDocumentSections 80.0%
internal/desktop/services/document_people_service.go:10: NewDocumentPeopleService 100.0%
internal/desktop/services/document_people_service.go:13: List 0.0%
internal/desktop/services/document_people_service.go:18: Save 0.0%
internal/desktop/services/document_people_service.go:24: Delete 0.0%
internal/desktop/services/document_query_service.go:20: NewDocumentQueryService 100.0%
internal/desktop/services/document_query_service.go:24: GetByID 100.0%
internal/desktop/services/document_query_service.go:33: GetList 100.0%
internal/desktop/services/document_query_service.go:42: documentQueryContext 100.0%
internal/desktop/services/document_query_service.go:46: Search 100.0%
internal/desktop/services/document_registration_service.go:18: NewDocumentRegistrationService 100.0%
internal/desktop/services/document_registration_service.go:23: Register 100.0%
internal/desktop/services/document_registration_service.go:42: Update 100.0%
internal/desktop/services/document_registration_service.go:61: CreateAdminDraft 100.0%
internal/desktop/services/document_registration_service.go:74: DocumentEdit 0.0%
internal/desktop/services/download_dir_linux.go:10: defaultDownloadDir 90.9%
internal/desktop/services/export_file.go:12: writeExportFile 81.8%
internal/desktop/services/journal_service.go:14: NewJournalService 100.0%
internal/desktop/services/journal_service.go:20: GetByDocumentID 100.0%
internal/desktop/services/link_service.go:15: NewLinkService 100.0%
internal/desktop/services/link_service.go:21: LinkDocuments 100.0%
internal/desktop/services/link_service.go:30: UnlinkDocument 40.0%
internal/desktop/services/link_service.go:39: GetDocumentLinks 40.0%
internal/desktop/services/link_service.go:48: GetDocumentFlow 40.0%
internal/desktop/services/nomenclature_service.go:19: NewNomenclatureService 100.0%
internal/desktop/services/nomenclature_service.go:23: GetAll 100.0%
internal/desktop/services/nomenclature_service.go:32: GetActiveForKind 80.0%
internal/desktop/services/nomenclature_service.go:41: Create 100.0%
internal/desktop/services/nomenclature_service.go:50: Update 80.0%
internal/desktop/services/nomenclature_service.go:59: Delete 100.0%
internal/desktop/services/nomenclature_service.go:68: nomenclatureContext 100.0%
internal/desktop/services/outbox_admin_service.go:17: NewOutboxAdminService 100.0%
internal/desktop/services/outbox_admin_service.go:23: GetStats 40.0%
internal/desktop/services/outbox_admin_service.go:32: GetFailed 40.0%
internal/desktop/services/outbox_admin_service.go:41: Requeue 100.0%
internal/desktop/services/principal.go:16: NewPrincipal 100.0%
internal/desktop/services/principal.go:18: GetCurrentUser 100.0%
internal/desktop/services/principal.go:20: GetCurrentUserID 100.0%
internal/desktop/services/principal.go:22: RequireSystemPermission 100.0%
internal/desktop/services/reference_service.go:19: NewReferenceService 100.0%
internal/desktop/services/reference_service.go:23: GetOrganizations 100.0%
internal/desktop/services/reference_service.go:32: SearchOrganizations 80.0%
internal/desktop/services/reference_service.go:41: FindOrCreateOrganization 80.0%
internal/desktop/services/reference_service.go:50: UpdateOrganization 100.0%
internal/desktop/services/reference_service.go:59: DeleteOrganization 80.0%
internal/desktop/services/reference_service.go:68: MergeOrganizations 80.0%
internal/desktop/services/reference_service.go:77: GetResolutionExecutors 100.0%
internal/desktop/services/reference_service.go:86: SearchResolutionExecutors 80.0%
internal/desktop/services/reference_service.go:95: UpdateResolutionExecutor 80.0%
internal/desktop/services/reference_service.go:104: DeleteResolutionExecutor 80.0%
internal/desktop/services/reference_service.go:113: referenceContext 100.0%
internal/desktop/services/release_note_service.go:35: NewReleaseNoteService 71.4%
internal/desktop/services/release_note_service.go:53: GetCurrent 100.0%
internal/desktop/services/release_note_service.go:65: MarkCurrentViewed 81.8%
internal/desktop/services/release_note_service.go:90: parseEmbeddedCurrentRelease 100.0%
internal/desktop/services/release_note_service.go:130: getReleaseStatePath 75.0%
internal/desktop/services/release_note_service.go:139: readState 100.0%
internal/desktop/services/reporting_service.go:19: NewReportingService 100.0%
internal/desktop/services/reporting_service.go:23: operationContext 100.0%
internal/desktop/services/reporting_service.go:29: Run 0.0%
internal/desktop/services/reporting_service.go:35: GetFilters 0.0%
internal/desktop/services/reporting_service.go:41: Export 78.6%
internal/desktop/services/settings.go:30: NewSettingsService 100.0%
internal/desktop/services/settings.go:35: GetAll 100.0%
internal/desktop/services/settings.go:45: Update 100.0%
internal/desktop/services/settings.go:55: RunMigrations 100.0%
internal/desktop/services/settings.go:68: ApplyMigrations 81.8%
internal/desktop/services/settings.go:85: GetMigrationStatus 90.0%
internal/desktop/services/settings.go:102: RollbackMigration 92.9%
internal/desktop/services/settings.go:124: currentMigrationLogin 87.5%
internal/desktop/services/settings.go:139: GetOrganizationShortName 100.0%
internal/desktop/services/settings.go:147: validateRollbackMigrationRequest 100.0%
internal/desktop/services/settings.go:163: getSetting 100.0%
internal/desktop/services/settings.go:172: settingsContext 100.0%
internal/desktop/services/statistics_service.go:17: NewStatisticsService 100.0%
internal/desktop/services/statistics_service.go:23: statisticsClientContext 100.0%
internal/desktop/services/statistics_service.go:27: GetDocumentStatistics 40.0%
internal/desktop/services/statistics_service.go:36: GetDocumentReport 100.0%
internal/desktop/services/statistics_service.go:45: GetDocumentFilterOptions 40.0%
internal/desktop/services/statistics_service.go:54: GetDeadlineStatistics 40.0%
internal/desktop/services/statistics_service.go:63: GetDeadlineReport 40.0%
internal/desktop/services/statistics_service.go:72: GetDeadlineFilterOptions 40.0%
internal/desktop/services/statistics_service.go:81: GetSystemStatistics 13.3%
internal/desktop/services/system_service.go:21: NewSystemService 100.0%
internal/desktop/services/system_service.go:31: GetBootstrapStatus 82.8%
internal/desktop/services/system_service.go:75: bootstrapFailure 80.0%
internal/desktop/services/technical_logs.go:12: QueryLogs 85.7%
internal/desktop/services/technical_logs.go:24: ExportLogs 81.8%
internal/desktop/services/theme_service.go:30: NewThemeService 75.0%
internal/desktop/services/theme_service.go:40: GetTheme 100.0%
internal/desktop/services/theme_service.go:50: SetTheme 100.0%
internal/desktop/services/theme_service.go:62: getThemeStatePath 75.0%
internal/desktop/services/theme_service.go:71: readState 100.0%
internal/desktop/services/theme_service.go:91: writeStateLocked 75.0%
internal/desktop/services/theme_service.go:108: resolveAppTheme 100.0%
internal/desktop/services/theme_service.go:117: normalizeAppTheme 100.0%
internal/desktop/services/user_event_service.go:16: NewUserEventService 100.0%
internal/desktop/services/user_event_service.go:22: userEventClientContext 100.0%
internal/desktop/services/user_event_service.go:26: GetCurrentUserEvents 100.0%
internal/desktop/services/user_event_service.go:36: GetUnreadCount 100.0%
internal/desktop/services/user_event_service.go:46: MarkDocumentRead 100.0%
internal/desktop/services/user_event_service.go:56: MarkAllRead 100.0%
internal/desktop/services/user_service.go:20: NewUserService 100.0%
internal/desktop/services/user_service.go:24: serverClient 66.7%
internal/desktop/services/user_service.go:32: GetAllUsers 83.3%
internal/desktop/services/user_service.go:43: CreateUser 83.3%
internal/desktop/services/user_service.go:54: UpdateUser 83.3%
internal/desktop/services/user_service.go:65: ResetPassword 83.3%
internal/desktop/services/workspace_service.go:16: NewWorkspaceService 100.0%
internal/desktop/services/workspace_service.go:22: GetRecentDocuments 100.0%
internal/desktop/services/workspace_service.go:31: Registrations 0.0%
internal/dto/document_commands_decode.go:12: NormalizeDocumentRegisterRequest 100.0%
internal/dto/document_commands_decode.go:65: NormalizeDocumentUpdateRequest 100.0%
internal/dto/document_commands_decode.go:116: decodeDocumentCommandRequest 100.0%
internal/dto/mapper_audit.go:6: MapUserEvent 100.0%
internal/dto/mapper_audit.go:13: MapUserEvents 85.7%
internal/dto/mapper_audit.go:26: MapJournalEntry 100.0%
internal/dto/mapper_audit.go:33: MapJournalEntries 100.0%
internal/dto/mapper_audit.go:46: MapAdminAuditLog 100.0%
internal/dto/mapper_audit.go:53: MapAdminAuditLogs 100.0%
internal/dto/mapper_directories.go:5: MapUser 100.0%
internal/dto/mapper_directories.go:15: MapDepartment 100.0%
internal/dto/mapper_directories.go:21: MapNomenclature 100.0%
internal/dto/mapper_directories.go:27: MapOrganization 100.0%
internal/dto/mapper_directories.go:33: MapUsers 100.0%
internal/dto/mapper_directories.go:45: MapDepartments 100.0%
internal/dto/mapper_directories.go:57: MapNomenclatures 100.0%
internal/dto/mapper_directories.go:69: MapOrganizations 100.0%
internal/dto/mapper_documents.go:8: MapIncomingDocument 100.0%
internal/dto/mapper_documents.go:35: MapDocumentCorrespondentRegistrations 100.0%
internal/dto/mapper_documents.go:52: MapDocumentResolutions 100.0%
internal/dto/mapper_documents.go:69: MapCitizenAppealDocument 100.0%
internal/dto/mapper_documents.go:99: MapOutgoingDocument 100.0%
internal/dto/mapper_documents.go:124: MapAdministrativeOrderAcknowledgmentPeople 100.0%
internal/dto/mapper_documents.go:141: MapAdministrativeOrderDocument 100.0%
internal/dto/mapper_documents.go:167: MapIncomingDocumentCard 100.0%
internal/dto/mapper_documents.go:181: MapOutgoingDocumentCard 100.0%
internal/dto/mapper_documents.go:195: MapCitizenAppealDocumentCard 100.0%
internal/dto/mapper_documents.go:209: MapAdministrativeOrderDocumentCard 100.0%
internal/dto/mapper_documents.go:223: MapIncomingDocumentListItem 100.0%
internal/dto/mapper_documents.go:254: MapOutgoingDocumentListItem 100.0%
internal/dto/mapper_documents.go:283: MapCitizenAppealDocumentListItem 100.0%
internal/dto/mapper_documents.go:325: MapAdministrativeOrderDocumentListItem 100.0%
internal/dto/mapper_documents.go:362: MapDocumentListItemsFromIncoming 100.0%
internal/dto/mapper_documents.go:377: MapDocumentListItemsFromOutgoing 100.0%
internal/dto/mapper_documents.go:392: MapDocumentListItemsFromCitizenAppeals 100.0%
internal/dto/mapper_documents.go:407: MapDocumentListItemsFromAdministrativeOrders 100.0%
internal/dto/mapper_documents.go:424: MapResolutionExecutor 100.0%
internal/dto/mapper_documents.go:432: MapResolutionExecutors 100.0%
internal/dto/mapper_workflows.go:7: MapDocumentLink 100.0%
internal/dto/mapper_workflows.go:14: MapDocumentLinks 100.0%
internal/models/deadline_control.go:21: OrganizationLocation 100.0%
internal/models/deadline_control.go:25: OrganizationToday 100.0%
internal/models/deadline_control.go:29: ParseDeadlineDate 100.0%
internal/models/deadline_control.go:55: Validate 83.3%
internal/models/deadline_control.go:100: Validate 80.8%
internal/models/deadline_control.go:157: Validate 88.9%
internal/models/deadline_control.go:179: Next 90.5%
internal/models/deadline_control.go:211: Matches 80.0%
internal/models/document.go:43: NormalizeDocumentType 100.0%
internal/models/document.go:47: IsAllowedDocumentType 100.0%
internal/models/document.go:287: ValidatePageNumber 100.0%
internal/models/document_cursor.go:21: EncodeDocumentCursor 75.0%
internal/models/document_cursor.go:30: DecodeDocumentCursor 77.8%
internal/models/document_kind.go:21: AllDocumentKindSpecs 100.0%
internal/models/document_kind.go:28: GetDocumentKindSpec 100.0%
internal/models/document_kind.go:39: SupportsAction 100.0%
internal/models/document_kind.go:55: Label 100.0%
internal/models/error_details.go:7: PublicErrorMessage 100.0%
internal/models/error_details.go:17: ErrorCauses 100.0%
internal/models/error_details.go:42: Error 100.0%
internal/models/error_details.go:43: Unwrap 100.0%
internal/models/error_details.go:44: RequestID 100.0%
internal/models/error_details.go:46: WithRequestID 100.0%
internal/models/error_details.go:53: ErrorRequestID 100.0%
internal/models/errors.go:18: Error 100.0%
internal/models/errors.go:25: Unwrap 100.0%
internal/models/errors.go:29: SafeMessage 100.0%
internal/models/errors.go:36: SafeKind 100.0%
internal/models/errors.go:43: StatusCode 100.0%
internal/models/errors.go:65: NewBadRequest 100.0%
internal/models/errors.go:69: NewBadRequestWrapped 100.0%
internal/models/errors.go:74: NewForbidden 100.0%
internal/models/errors.go:79: NewNotFound 100.0%
internal/models/errors.go:83: NewConflict 100.0%
internal/models/errors.go:87: NewConflictWrapped 100.0%
internal/models/errors.go:91: NewInternal 100.0%
internal/models/errors.go:95: AsAppError 100.0%
internal/models/migration_compatibility.go:14: Error 100.0%
internal/models/user.go:87: FullName 100.0%
internal/models/user.go:91: FullName 100.0%
internal/models/user.go:95: FullName 100.0%
internal/models/user.go:99: NormalizeName 100.0%
internal/models/user.go:108: NormalizeName 100.0%
internal/models/user.go:117: NormalizeName 100.0%
internal/models/user.go:126: NormalizeName 80.0%
internal/server/admin_operations.go:21: parsePositiveInt 75.0%
internal/server/admin_operations.go:29: getAdminAuditLog 75.0%
internal/server/admin_operations.go:47: getOutboxStats 0.0%
internal/server/admin_operations.go:56: getFailedOutboxEvents 60.0%
internal/server/admin_operations.go:65: requeueOutboxEvent 100.0%
internal/server/app.go:50: New 83.3%
internal/server/app.go:63: newWithDependencies 82.4%
internal/server/app.go:197: Run 78.2%
internal/server/app.go:268: Close 83.3%
internal/server/app.go:279: HealthCheck 0.0%
internal/server/auth.go:50: setupRequired 75.0%
internal/server/auth.go:63: initialSetupAdmin 64.3%
internal/server/auth.go:113: verifyAuthenticationPassword 100.0%
internal/server/auth.go:143: login 90.0%
internal/server/auth.go:221: logout 66.7%
internal/server/auth.go:231: me 100.0%
internal/server/auth.go:235: changePassword 84.6%
internal/server/auth.go:254: changeRequiredPassword 77.1%
internal/server/auth.go:318: recordFailedLogin 75.0%
internal/server/auth.go:328: updatePassword 83.3%
internal/server/auth.go:339: writePasswordUpdateError 75.0%
internal/server/auth.go:347: requireSession 91.3%
internal/server/auth.go:379: requirePermission 100.0%
internal/server/auth.go:390: authenticatedFromContext 100.0%
internal/server/auth.go:395: bearerToken 100.0%
internal/server/auth.go:400: newSessionToken 83.3%
internal/server/auth.go:410: passwordChangeRequired 100.0%
internal/server/background/lifecycle.go:47: NewLifecycle 100.0%
internal/server/background/lifecycle.go:57: SetApplicationContext 100.0%
internal/server/background/lifecycle.go:63: ReconcileSchema 100.0%
internal/server/background/lifecycle.go:69: reconcileSchemaLocked 92.9%
internal/server/background/lifecycle.go:133: PrepareRollback 66.7%
internal/server/background/lifecycle.go:153: CompleteRollback 100.0%
internal/server/background/lifecycle.go:166: CheckReady 100.0%
internal/server/background/lifecycle.go:176: Stop 83.3%
internal/server/background/lifecycle.go:204: setMaintenance 100.0%
internal/server/background/lifecycle.go:210: stopWithTimeout 75.0%
internal/server/backup.go:17: backupSnapshot 77.8%
internal/server/backup.go:60: backupRoutes 71.4%
internal/server/backup.go:115: backupAvailable 50.0%
internal/server/backup.go:123: backupCatalog 66.7%
internal/server/backup.go:136: backupSettings 61.5%
internal/server/backup.go:155: saveBackupSettings 50.0%
internal/server/backup.go:170: checkBackup 62.5%
internal/server/backup.go:182: startBackup 57.1%
internal/server/backup.go:196: backupReadOnlyAdmin 86.7%
internal/server/backup.go:218: backupJobs 71.4%
internal/server/backup.go:229: cancelBackup 0.0%
internal/server/backup.go:240: retryBackup 0.0%
internal/server/backup/archive.go:31: FileDigest 85.7%
internal/server/backup/archive.go:41: writeJSONFile 80.0%
internal/server/backup/archive.go:57: Pack 78.6%
internal/server/backup/archive.go:99: Unpack 76.2%
internal/server/backup/archive.go:185: VerifyFiles 83.3%
internal/server/backup/archive.go:196: drainTarPadding 55.6%
internal/server/backup/catalog.go:19: validCopyID 100.0%
internal/server/backup/catalog.go:29: markerName 100.0%
internal/server/backup/catalog.go:31: parseCopyMarker 93.3%
internal/server/backup/catalog.go:56: readCopyMarker 80.0%
internal/server/backup/catalog.go:74: Catalog 96.4%
internal/server/backup/catalog.go:153: Catalog 63.3%
internal/server/backup/delete.go:19: deleteOperation 71.4%
internal/server/backup/delete.go:32: markDeleted 55.6%
internal/server/backup/delete.go:48: readDeletion 87.5%
internal/server/backup/delete.go:63: deleteRemote 78.4%
internal/server/backup/operations.go:32: operations 87.5%
internal/server/backup/operations.go:55: operation 72.7%
internal/server/backup/operations.go:73: persistOperation 76.0%
internal/server/backup/operations.go:108: OperationStatus 100.0%
internal/server/backup/operations.go:120: StartOperation 74.6%
internal/server/backup/operations.go:202: operationConfirmation 100.0%
internal/server/backup/operations.go:207: noPendingWork 73.7%
internal/server/backup/operations.go:238: operationFinished 100.0%
internal/server/backup/operations.go:246: CancelOperation 73.3%
internal/server/backup/operations.go:268: runOperation 74.0%
internal/server/backup/operations.go:335: executeOperation 68.4%
internal/server/backup/operations.go:390: operationPhase 100.0%
internal/server/backup/operations.go:398: noPendingOperations 69.2%
internal/server/backup/postgres.go:22: command 78.3%
internal/server/backup/postgres.go:51: Open 57.1%
internal/server/backup/postgres.go:64: CheckDumpVersion 80.0%
internal/server/backup/postgres.go:87: Dump 72.7%
internal/server/backup/postgres.go:117: ValidateDump 75.0%
internal/server/backup/postgres.go:131: DumpSchema 83.3%
internal/server/backup/postgres.go:173: RequireEmpty 72.7%
internal/server/backup/postgres.go:189: Restore 66.7%
internal/server/backup/postgres.go:205: ValidateControlReferences 71.4%
internal/server/backup/postgres.go:225: Write 80.0%
internal/server/backup/prepare.go:18: PrepareRestore 69.2%
internal/server/backup/prepare.go:41: downloadSelected 77.8%
internal/server/backup/prepare.go:80: sameCopy 100.0%
internal/server/backup/progress.go:11: appendStage 100.0%
internal/server/backup/progress.go:20: flushAudit 89.3%
internal/server/backup/remote.go:21: RemoteCopies 82.4%
internal/server/backup/remote.go:44: DownloadCopy 0.0%
internal/server/backup/replacement.go:15: replaceOperation 63.0%
internal/server/backup/replacement.go:56: safetySnapshot 65.4%
internal/server/backup/replacement.go:94: installReplacement 65.0%
internal/server/backup/replacement.go:127: coordinateReplacement 76.1%
internal/server/backup/restore.go:12: restorePrepared 70.0%
internal/server/backup/restore.go:41: durableMarker 69.2%
internal/server/backup/restore.go:60: syncDirectory 80.0%
internal/server/backup/secrets.go:25: LoadSecretBox 71.4%
internal/server/backup/secrets.go:36: NewSecretBox 80.0%
internal/server/backup/secrets.go:51: Encrypt 80.0%
internal/server/backup/secrets.go:59: Decrypt 88.9%
internal/server/backup/service.go:42: exhaustedTransfer 100.0%
internal/server/backup/service.go:51: pending 100.0%
internal/server/backup/service.go:60: View 66.7%
internal/server/backup/service.go:87: Busy 0.0%
internal/server/backup/service.go:93: Ready 75.0%
internal/server/backup/service.go:112: Settings 100.0%
internal/server/backup/service.go:116: SaveSettings 68.0%
internal/server/backup/service.go:153: Check 69.2%
internal/server/backup/service.go:172: Jobs 71.4%
internal/server/backup/service.go:184: jobViews 100.0%
internal/server/backup/service.go:195: jobs 81.0%
internal/server/backup/service.go:224: persist 84.4%
internal/server/backup/service.go:270: Start 65.1%
internal/server/backup/service.go:333: Cancel 0.0%
internal/server/backup/service.go:342: Run 84.0%
internal/server/backup/service.go:381: tick 73.9%
internal/server/backup/service.go:443: execute 64.4%
internal/server/backup/service.go:571: remoteCopy 100.0%
internal/server/backup/service.go:580: checkPublication 90.0%
internal/server/backup/service.go:597: recordPublication 88.9%
internal/server/backup/service.go:611: finishPublication 50.0%
internal/server/backup/service.go:623: retention 29.6%
internal/server/backup/service.go:665: Retry 48.3%
internal/server/backup/settings.go:28: DefaultSettings 100.0%
internal/server/backup/settings.go:31: Validate 68.8%
internal/server/backup/settings.go:59: Due 87.0%
internal/server/backup/settings.go:95: Load 90.0%
internal/server/backup/settings.go:109: Save 66.7%
internal/server/backup/settings.go:128: Next 11.1%
internal/server/backup/smb/client.go:25: Validate 63.6%
internal/server/backup/smb/client.go:43: validPath 100.0%
internal/server/backup/smb/client.go:63: Lock 76.9%
internal/server/backup/smb/client.go:82: Open 68.4%
internal/server/backup/smb/client.go:108: Close 100.0%
internal/server/backup/smb/client.go:113: name 66.7%
internal/server/backup/smb/client.go:121: Check 75.0%
internal/server/backup/smb/client.go:138: Write 78.6%
internal/server/backup/smb/client.go:158: Open 75.0%
internal/server/backup/smb/client.go:165: Verify 72.7%
internal/server/backup/smb/client.go:181: Rename 71.4%
internal/server/backup/smb/client.go:192: Remove 83.3%
internal/server/backup/smb/client.go:202: List 100.0%
internal/server/backup/space.go:10: checkStagingSpace 69.2%
internal/server/backup/space_linux.go:5: freeBytes 100.0%
internal/server/backup/target.go:10: requireDedicatedTarget 79.2%
internal/server/blocked_restore.go:16: newBlockedApp 60.6%
internal/server/blocked_restore.go:59: runBlocked 0.0%
internal/server/comments.go:18: documentComments 84.0%
internal/server/config.go:14: ValidateConfig 80.0%
internal/server/config.go:62: ResolveOutboxOptions 62.5%
internal/server/config.go:96: validateOptionalRange 100.0%
internal/server/config/config.go:59: ConnectionString 100.0%
internal/server/config/config.go:65: ConnectionParameters 100.0%
internal/server/config/server_env.go:13: LoadServer 100.0%
internal/server/config/server_env.go:21: applyServerEnvironment 96.0%
internal/server/config/server_env.go:75: stringValue 100.0%
internal/server/config/server_env.go:81: intValue 100.0%
internal/server/config/server_env.go:94: boolValue 87.5%
internal/server/config/server_env.go:108: secretValue 100.0%
internal/server/database/background_lease.go:20: TryAcquireBackgroundWorkerLease 66.7%
internal/server/database/background_lease.go:43: Release 73.7%
internal/server/database/postgres.go:43: Connect 90.0%
internal/server/database/postgres.go:62: Wrap 100.0%
internal/server/database/postgres.go:68: SQLDB 100.0%
internal/server/database/postgres.go:72: ReplacePool 100.0%
internal/server/database/postgres.go:78: Close 100.0%
internal/server/database/postgres.go:80: Stats 100.0%
internal/server/database/postgres.go:85: Query 100.0%
internal/server/database/postgres.go:89: QueryContext 100.0%
internal/server/database/postgres.go:104: QueryRow 100.0%
internal/server/database/postgres.go:108: QueryRowContext 100.0%
internal/server/database/postgres.go:119: Exec 100.0%
internal/server/database/postgres.go:123: ExecContext 100.0%
internal/server/database/postgres.go:132: Begin 100.0%
internal/server/database/postgres.go:136: BeginTx 100.0%
internal/server/database/postgres.go:153: SetMetrics 66.7%
internal/server/database/postgres.go:160: observe 100.0%
internal/server/database/postgres.go:168: withOperationTimeout 66.7%
internal/server/database/postgres.go:179: configureConnectionPool 100.0%
internal/server/database/postgres.go:189: RunMigrations 77.8%
internal/server/database/postgres.go:208: GetMigrationStatus 100.0%
internal/server/database/postgres.go:239: CheckMigrationCompatibility 62.5%
internal/server/database/postgres.go:262: IsApplicationSchemaInitialized 75.0%
internal/server/database/postgres.go:276: RollbackMigration 77.8%
internal/server/database/postgres.go:294: newMigrator 78.6%
internal/server/database/postgres.go:325: newMigrationDatabaseDriver 88.9%
internal/server/database/postgres.go:345: inspectMigrationCatalog 92.3%
internal/server/database/postgres.go:394: readMigrationDir 81.8%
internal/server/database/postgres.go:414: validateMigrationDirectory 87.5%
internal/server/database/postgres.go:428: isDefaultMigrationsPath 100.0%
internal/server/database/postgres.go:432: closeMigrator 66.7%
internal/server/database/postgres.go:439: applyMigrationCompatibility 100.0%
internal/server/database/postgres.go:446: LatestSchemaVersion 75.0%
internal/server/deadline_controls.go:26: deadlineService 100.0%
internal/server/deadline_controls.go:30: deadlineRequest 77.8%
internal/server/deadline_controls.go:43: deadlineResponse 0.0%
internal/server/deadline_controls.go:50: listDeadlineExecutors 0.0%
internal/server/deadline_controls.go:54: createDeadlineExecutor 0.0%
internal/server/deadline_controls.go:59: updateDeadlineExecutor 0.0%
internal/server/deadline_controls.go:64: queryDeadlineControls 100.0%
internal/server/deadline_controls.go:69: createDeadlineControl 100.0%
internal/server/deadline_controls.go:74: updateDeadlineControl 0.0%
internal/server/deadline_controls.go:79: completeDeadlineControl 0.0%
internal/server/deadline_controls.go:84: cancelDeadlineControl 0.0%
internal/server/deadline_controls.go:89: createDeadlineSeries 0.0%
internal/server/deadline_controls.go:94: getDeadlineSeries 0.0%
internal/server/deadline_controls.go:98: updateDeadlineSeries 0.0%
internal/server/deadline_controls.go:103: stopDeadlineSeries 0.0%
internal/server/deadline_controls.go:108: resumeDeadlineSeries 0.0%
internal/server/deadline_controls.go:114: previewDeadlineSeriesResume 0.0%
internal/server/diagnostics.go:29: newServerDiagnostics 100.0%
internal/server/diagnostics.go:33: GetSystemDiagnostics 88.9%
internal/server/diagnostics.go:58: serviceStatistics 81.2%
internal/server/diagnostics.go:82: addRuntimeMetrics 93.1%
internal/server/diagnostics.go:121: operationMetrics 100.0%
internal/server/diagnostics.go:129: counterMetrics 100.0%
internal/server/diagnostics.go:137: gaugeMetrics 100.0%
internal/server/document_commands.go:20: documentIdempotencyKey 100.0%
internal/server/document_commands.go:29: decodeDocumentCommand 100.0%
internal/server/document_commands.go:40: registerDocument 100.0%
internal/server/document_commands.go:60: updateDocument 84.0%
internal/server/document_commands.go:94: createAdminDocumentDraft 57.1%
internal/server/document_edits.go:17: editKey 83.3%
internal/server/document_edits.go:27: notifyEdit 50.0%
internal/server/document_edits.go:33: documentEdit 77.8%
internal/server/document_edits.go:47: handleDocumentEdit 84.6%
internal/server/document_queries.go:27: RequireAuthenticated 66.7%
internal/server/document_queries.go:34: GetCurrentUser 66.7%
internal/server/document_queries.go:41: GetCurrentUserUUID 66.7%
internal/server/document_queries.go:48: RequireSystemPermission 83.3%
internal/server/document_queries.go:60: HasSystemPermission 100.0%
internal/server/document_queries.go:64: getDocumentCard 66.7%
internal/server/document_queries.go:74: listDocuments 81.8%
internal/server/document_queries.go:92: searchDocuments 77.8%
internal/server/effects/outbox.go:12: NewJournalOutboxEvent 75.0%
internal/server/effects/outbox.go:20: NewAdminAuditOutboxEvent 83.3%
internal/server/effects/outbox.go:30: NewUserEventOutboxEvent 75.0%
internal/server/errors.go:47: publicAPIMessage 75.0%
internal/server/errors.go:72: ensureRequestID 100.0%
internal/server/errors.go:81: writeAPIError 100.0%
internal/server/errors.go:85: writeAPIStateError 100.0%
internal/server/errors.go:91: logAPIError 100.0%
internal/server/events.go:17: eventPrincipal 80.0%
internal/server/events.go:41: Header 100.0%
internal/server/events.go:42: WriteHeader 0.0%
internal/server/events.go:43: Write 100.0%
internal/server/events.go:45: beginEvents 100.0%
internal/server/events.go:50: writeEvent 75.0%
internal/server/events.go:64: sessionEvents 100.0%
internal/server/events.go:70: streamSessionEvents 81.8%
internal/server/events.go:153: operationEvents 69.6%
internal/server/events.go:190: operationTerminal 66.7%
internal/server/events.go:204: eventChanges 71.4%
internal/server/events.go:216: readableChanges 65.8%
internal/server/instance.go:14: acquireInstance 62.5%
internal/server/instance.go:26: releaseInstance 100.0%
internal/server/leased_worker.go:23: Run 77.8%
internal/server/leased_worker.go:38: waitForLease 45.0%
internal/server/leased_worker.go:72: Run 100.0%
internal/server/links.go:27: linkService 100.0%
internal/server/links.go:31: journalService 100.0%
internal/server/links.go:35: createDocumentLink 100.0%
internal/server/links.go:49: deleteDocumentLink 50.0%
internal/server/links.go:57: listDocumentLinks 60.0%
internal/server/links.go:66: getDocumentLinkGraph 100.0%
internal/server/links.go:75: getDocumentJournal 100.0%
internal/server/liveevents/bus.go:13: Subscribe 100.0%
internal/server/liveevents/bus.go:37: Publish 100.0%
internal/server/liveevents/changes.go:24: SubscribeChanges 100.0%
internal/server/liveevents/changes.go:46: PublishChange 81.8%
internal/server/liveevents/changes.go:83: mergeUserIDs 0.0%
internal/server/logging/logging.go:11: Init 60.0%
internal/server/logging/seq_writer.go:28: NewSeqAsyncWriter 100.0%
internal/server/logging/seq_writer.go:43: Write 88.9%
internal/server/logging/seq_writer.go:64: start 100.0%
internal/server/logging/seq_writer.go:74: send 87.5%
internal/server/logging/seq_writer.go:89: Close 100.0%
internal/server/maintenance.go:10: requireReadySchema 100.0%
internal/server/management.go:119: newManagementAPI 90.0%
internal/server/management.go:283: Handler 100.0%
internal/server/management.go:414: writeLiveness 100.0%
internal/server/management.go:418: ready 80.0%
internal/server/management.go:434: status 100.0%
internal/server/management.go:443: apply 79.3%
internal/server/management.go:484: rollback 72.0%
internal/server/management.go:553: acquireSchemaLease 87.5%
internal/server/management.go:566: authenticateAdmin 100.0%
internal/server/management.go:598: remoteHost 75.0%
internal/server/management.go:606: authenticationAllowed 100.0%
internal/server/management.go:656: removeExpiredAuthenticationEntries 100.0%
internal/server/management.go:664: authenticationEntryAvailable 100.0%
internal/server/management.go:674: recordAuthenticationFailure 72.7%
internal/server/management.go:691: clearAuthenticationFailures 100.0%
internal/server/management.go:697: auditAction 75.0%
internal/server/management.go:706: validateRollback 57.1%
internal/server/management.go:719: contains 100.0%
internal/server/management.go:728: decodeJSON 100.0%
internal/server/management.go:732: decodeJSONLimit 100.0%
internal/server/management.go:751: writeJSON 100.0%
internal/server/management.go:762: WriteHeader 75.0%
internal/server/management.go:770: Write 100.0%
internal/server/management.go:777: ReadFrom 0.0%
internal/server/management.go:787: Unwrap 100.0%
internal/server/management.go:789: requestLogging 88.2%
internal/server/migration_rollback_audit.go:24: recordRollbackAudit 75.0%
internal/server/mocks/IncomingDocStore.go:19: GetByID 73.3%
internal/server/mocks/IncomingDocStore.go:49: GetByIDs 88.9%
internal/server/mocks/IncomingDocStore.go:65: GetList 0.0%
internal/server/mocks/IncomingDocStore.go:96: NewIncomingDocStore 100.0%
internal/server/mocks/JournalStore.go:20: GetByDocumentID 73.3%
internal/server/mocks/JournalStore.go:51: NewJournalStore 100.0%
internal/server/mocks/LinkStore.go:20: CreateAndCancelOrderWithOutbox 0.0%
internal/server/mocks/LinkStore.go:32: CreateWithOutbox 77.8%
internal/server/mocks/LinkStore.go:50: DeleteWithOutbox 77.8%
internal/server/mocks/LinkStore.go:69: GetByDocumentID 73.3%
internal/server/mocks/LinkStore.go:99: GetByID 73.3%
internal/server/mocks/LinkStore.go:129: GetGraph 73.3%
internal/server/mocks/LinkStore.go:160: NewLinkStore 100.0%
internal/server/mocks/OutgoingDocStore.go:19: GetByID 73.3%
internal/server/mocks/OutgoingDocStore.go:49: GetByIDs 44.4%
internal/server/mocks/OutgoingDocStore.go:65: GetList 0.0%
internal/server/mocks/OutgoingDocStore.go:96: NewOutgoingDocStore 100.0%
internal/server/mocks/ReferenceStore.go:17: FindOrCreateResolutionExecutor 73.3%
internal/server/mocks/ReferenceStore.go:48: NewReferenceStore 100.0%
internal/server/mocks/UserStore.go:17: GetByID 73.3%
internal/server/mocks/UserStore.go:48: NewUserStore 100.0%
internal/server/nomenclature_management.go:44: listNomenclature 55.6%
internal/server/nomenclature_management.go:58: listActiveNomenclature 60.0%
internal/server/nomenclature_management.go:67: normalizeNomenclatureFields 87.5%
internal/server/nomenclature_management.go:83: caseTitle 100.0%
internal/server/nomenclature_management.go:91: createNomenclature 52.2%
internal/server/nomenclature_management.go:123: updateNomenclature 63.2%
internal/server/nomenclature_management.go:150: deleteNomenclature 72.7%
internal/server/nomenclature_management.go:167: optionalQueryInt 75.0%
internal/server/nomenclature_management.go:175: parseNomenclatureID 60.0%
internal/server/nomenclature_management.go:184: nomenclatureAuditEffect 100.0%
internal/server/observability/registry.go:57: NewRegistry 66.7%
internal/server/observability/registry.go:64: WindowSize 66.7%
internal/server/observability/registry.go:71: AddCounter 80.0%
internal/server/observability/registry.go:81: SetGauge 80.0%
internal/server/observability/registry.go:92: Observe 94.1%
internal/server/observability/registry.go:121: Snapshot 100.0%
internal/server/observability/registry.go:150: Gauges 90.0%
internal/server/observability/registry.go:164: Counters 90.0%
internal/server/observability/registry.go:178: percentile 62.5%
internal/server/outbox/worker.go:57: DefaultOptions 100.0%
internal/server/outbox/worker.go:68: WithDefaults 100.0%
internal/server/outbox/worker.go:91: Validate 61.5%
internal/server/outbox/worker.go:113: NewWorker 75.0%
internal/server/outbox/worker.go:121: NewWorkerWithOptions 66.7%
internal/server/outbox/worker.go:132: SetMetrics 100.0%
internal/server/outbox/worker.go:134: Run 80.0%
internal/server/outbox/worker.go:169: cleanupProcessed 76.9%
internal/server/outbox/worker.go:190: observeQueue 60.0%
internal/server/outbox/worker.go:211: observeRequiredAudit 53.8%
internal/server/outbox/worker.go:231: ProcessOnce 100.0%
internal/server/outbox/worker.go:237: ProcessOnceContext 80.8%
internal/server/outbox/worker.go:278: retryDelay 83.3%
internal/server/outbox/worker.go:289: process 85.7%
internal/server/outbox/worker.go:337: journalChange 100.0%
internal/server/probe.go:13: ProbeLive 76.2%
internal/server/profile.go:14: updateOwnProfile 70.4%
internal/server/reference_management.go:38: listOrganizations 80.0%
internal/server/reference_management.go:54: resolveOrganization 55.6%
internal/server/reference_management.go:68: updateOrganization 66.7%
internal/server/reference_management.go:90: deleteOrganization 72.7%
internal/server/reference_management.go:107: mergeOrganization 61.9%
internal/server/reference_management.go:137: listResolutionExecutors 80.0%
internal/server/reference_management.go:153: updateResolutionExecutor 66.7%
internal/server/reference_management.go:175: deleteResolutionExecutor 72.7%
internal/server/reference_management.go:192: parseReferenceID 60.0%
internal/server/reference_management.go:201: referenceAuditEffect 100.0%
internal/server/reference_management.go:206: listDocumentPeople 60.0%
internal/server/reference_management.go:215: saveDocumentPerson 70.6%
internal/server/reference_management.go:240: deleteDocumentPerson 90.0%
internal/server/reporting.go:10: reportService 100.0%
internal/server/reporting.go:19: runReport 83.3%
internal/server/reporting.go:37: reportFilterOptions 75.0%
internal/server/reporting_export.go:25: Write 100.0%
internal/server/reporting_export.go:32: exportReport 81.8%
internal/server/reporting_export.go:77: reportTitle 83.3%
internal/server/reporting_export.go:92: reportHeaders 100.0%
internal/server/reporting_export.go:105: reportValues 100.0%
internal/server/reporting_export.go:118: safeSpreadsheetText 66.7%
internal/server/reporting_export.go:125: reportXLSX 95.7%
internal/server/reporting_export.go:158: reportPDF 100.0%
internal/server/reporting_export.go:215: reportPDFWidths 100.0%
internal/server/reporting_export.go:228: reportSummaryText 100.0%
internal/server/reporting_export.go:232: reportTotals 100.0%
internal/server/repository/access_filter.go:9: documentListAccessScope 100.0%
internal/server/repository/access_filter.go:18: applyDocumentListAccess 100.0%
internal/server/repository/access_filter.go:28: normalizePagination 100.0%
internal/server/repository/admin_audit_log_repo.go:18: NewAdminAuditLogRepository 100.0%
internal/server/repository/admin_audit_log_repo.go:23: Create 100.0%
internal/server/repository/admin_audit_log_repo.go:34: CreateFromOutbox 100.0%
internal/server/repository/admin_audit_log_repo.go:44: GetAll 83.3%
internal/server/repository/administrative_order_repo.go:22: SetOutbox 100.0%
internal/server/repository/administrative_order_repo.go:25: NewAdministrativeOrderRepository 100.0%
internal/server/repository/administrative_order_repo.go:30: GetList 84.9%
internal/server/repository/administrative_order_repo.go:158: GetByID 90.9%
internal/server/repository/administrative_order_repo.go:191: GetByIDs 76.9%
internal/server/repository/administrative_order_repo.go:217: CreateWithJournal 81.6%
internal/server/repository/administrative_order_repo.go:297: UpdateWithOutbox 83.3%
internal/server/repository/administrative_order_repo.go:365: MarkAcknowledgmentPersonWithOutbox 75.0%
internal/server/repository/administrative_order_repo.go:393: GetAcknowledgmentPersonByID 85.7%
internal/server/repository/administrative_order_repo.go:414: GetAcknowledgmentPeople 100.0%
internal/server/repository/administrative_order_repo.go:418: getAdministrativeOrderAcknowledgmentPeople 84.6%
internal/server/repository/administrative_order_repo.go:449: getAcknowledgmentPeopleByDocumentIDs 73.3%
internal/server/repository/administrative_order_repo.go:486: scanAdministrativeOrder 100.0%
internal/server/repository/administrative_order_repo.go:508: scanAdministrativeOrderAcknowledgmentPerson 100.0%
internal/server/repository/administrative_order_repo.go:527: replaceAdministrativeOrderAcknowledgmentPeopleTx 93.2%
internal/server/repository/citizen_appeal_repo.go:21: SetOutbox 100.0%
internal/server/repository/citizen_appeal_repo.go:24: NewCitizenAppealRepository 100.0%
internal/server/repository/citizen_appeal_repo.go:44: scanCitizenAppealDoc 100.0%
internal/server/repository/citizen_appeal_repo.go:61: hydrateCommonDetails 72.7%
internal/server/repository/citizen_appeal_repo.go:80: GetList 88.2%
internal/server/repository/citizen_appeal_repo.go:252: GetByID 77.8%
internal/server/repository/citizen_appeal_repo.go:271: GetByIDs 76.9%
internal/server/repository/citizen_appeal_repo.go:297: CreateWithJournal 82.5%
internal/server/repository/citizen_appeal_repo.go:379: UpdateWithOutbox 73.7%
internal/server/repository/comments.go:18: NewCommentRepository 100.0%
internal/server/repository/comments.go:23: List 92.3%
internal/server/repository/comments.go:59: Add 100.0%
internal/server/repository/deadline_control_repo.go:25: NewDeadlineControlRepository 100.0%
internal/server/repository/deadline_control_repo.go:33: CanRead 100.0%
internal/server/repository/deadline_control_repo.go:38: CanManage 100.0%
internal/server/repository/deadline_control_repo.go:51: scanDeadlineControl 85.7%
internal/server/repository/deadline_control_repo.go:61: GetControl 100.0%
internal/server/repository/deadline_control_repo.go:69: scanDeadlineSeries 85.7%
internal/server/repository/deadline_control_repo.go:79: GetSeries 100.0%
internal/server/repository/deadline_control_repo.go:83: ListControls 84.6%
internal/server/repository/deadline_control_repo.go:160: Scan 100.0%
internal/server/repository/deadline_control_repo.go:167: WithDocument 75.8%
internal/server/repository/deadline_control_repo.go:224: GetControl 100.0%
internal/server/repository/deadline_control_repo.go:227: GetSeries 100.0%
internal/server/repository/deadline_control_repo.go:230: SaveControl 81.8%
internal/server/repository/deadline_control_repo.go:249: SaveSeries 75.0%
internal/server/repository/deadline_control_repo.go:264: EligibleExecutors 75.0%
internal/server/repository/deadline_control_repo.go:305: Emit 100.0%
internal/server/repository/deadline_control_repo.go:308: RecipientUserIDs 81.8%
internal/server/repository/deadline_control_repo.go:324: ControllerUserIDs 81.8%
internal/server/repository/deadline_control_repo.go:343: scanDeadlineExecutor 80.0%
internal/server/repository/deadline_control_repo.go:351: ListExecutors 86.7%
internal/server/repository/deadline_control_repo.go:372: SaveExternalExecutor 68.9%
internal/server/repository/department_repository.go:19: SetOutbox 100.0%
internal/server/repository/department_repository.go:22: NewDepartmentRepository 100.0%
internal/server/repository/department_repository.go:27: GetAll 78.8%
internal/server/repository/department_repository.go:86: CreateWithOutbox 77.8%
internal/server/repository/department_repository.go:135: UpdateWithOutbox 77.4%
internal/server/repository/department_repository.go:192: DeleteWithOutbox 73.3%
internal/server/repository/document_access_repo.go:16: SetOutbox 100.0%
internal/server/repository/document_access_repo.go:19: NewDocumentAccessRepository 100.0%
internal/server/repository/document_access_repo.go:24: HasPermission 100.0%
internal/server/repository/document_access_repo.go:47: GetAllowedActions 80.0%
internal/server/repository/document_access_repo.go:78: GetUserAccessProfile 83.3%
internal/server/repository/document_access_repo.go:131: ReplaceUserAccessProfileWithOutbox 100.0%
internal/server/repository/document_access_repo.go:135: replaceUserAccessProfile 73.7%
internal/server/repository/document_command_idempotency.go:12: reserveDocumentCommandTx 77.4%
internal/server/repository/document_command_idempotency.go:73: completeDocumentCommandTx 71.4%
internal/server/repository/document_cursor.go:11: applyDocumentCursor 88.9%
internal/server/repository/document_edits.go:14: EditStatuses 84.6%
internal/server/repository/document_edits.go:36: AcquireEdit 73.9%
internal/server/repository/document_edits.go:74: RenewEdit 100.0%
internal/server/repository/document_edits.go:82: ReleaseEdit 80.0%
internal/server/repository/document_edits.go:91: requireEdit 75.0%
internal/server/repository/document_edits.go:106: consumeDocumentEdit 100.0%
internal/server/repository/document_people.go:12: ListDocumentPeople 83.3%
internal/server/repository/document_people.go:40: SaveDocumentPerson 81.8%
internal/server/repository/document_people.go:60: saveOrganizationContact 100.0%
internal/server/repository/document_people.go:68: resolveIncomingSignatory 88.9%
internal/server/repository/document_people.go:110: DeleteDocumentPerson 83.3%
internal/server/repository/document_registration.go:23: resolveRegistrationNumberTx 95.0%
internal/server/repository/document_registration.go:66: resolveAdminRegistrationNumberTx 60.7%
internal/server/repository/document_registration.go:125: formatDocumentNumber 100.0%
internal/server/repository/document_registration.go:140: formatDocumentNumberWithSuffix 71.4%
internal/server/repository/document_registration.go:155: shiftRegistrationNumbersTx 82.6%
internal/server/repository/document_registration.go:201: parseFormattedDocumentNumber 83.3%
internal/server/repository/document_registration.go:221: updateDocumentRegistrationNumberTx 66.7%
internal/server/repository/document_registration.go:233: isUniqueViolation 100.0%
internal/server/repository/document_registration_link.go:14: createRegistrationLinkTx 85.7%
internal/server/repository/document_repo.go:20: NewDocumentRepository 100.0%
internal/server/repository/document_repo.go:25: GetByID 85.7%
internal/server/repository/document_repo.go:48: GetByIDs 83.3%
internal/server/repository/document_search.go:15: searchPreview 100.0%
internal/server/repository/document_search.go:23: SearchDocuments 79.3%
internal/server/repository/document_search.go:67: documentSearchQuery 100.0%
internal/server/repository/document_visibility.go:9: CanReadDocument 100.0%
internal/server/repository/document_visibility.go:14: GetReadableDocumentIDs 76.9%
internal/server/repository/document_visibility.go:33: documentReadPredicate 100.0%
internal/server/repository/document_visibility.go:39: visibleDocumentClosure 100.0%
internal/server/repository/document_visibility.go:47: visibleDocumentsForPrincipals 100.0%
internal/server/repository/document_visibility_scopes.go:14: documentVisibilityScopes 100.0%
internal/server/repository/incoming_doc_repo.go:23: SetOutbox 100.0%
internal/server/repository/incoming_doc_repo.go:26: NewIncomingDocumentRepository 100.0%
internal/server/repository/incoming_doc_repo.go:46: scanIncomingDoc 100.0%
internal/server/repository/incoming_doc_repo.go:68: loadResolution 85.7%
internal/server/repository/incoming_doc_repo.go:88: loadFirstDocumentResolutionsByDocumentIDs 75.0%
internal/server/repository/incoming_doc_repo.go:129: applyResolution 100.0%
internal/server/repository/incoming_doc_repo.go:138: loadDocumentResolutions 76.9%
internal/server/repository/incoming_doc_repo.go:170: loadDocumentResolutionsByDocumentIDs 53.3%
internal/server/repository/incoming_doc_repo.go:206: loadDocumentCorrespondents 76.9%
internal/server/repository/incoming_doc_repo.go:240: loadDocumentCorrespondentsByDocumentIDs 73.3%
internal/server/repository/incoming_doc_repo.go:278: replaceCorrespondents 85.7%
internal/server/repository/incoming_doc_repo.go:319: replaceResolution 100.0%
internal/server/repository/incoming_doc_repo.go:332: replaceResolutions 100.0%
internal/server/repository/incoming_doc_repo.go:355: incomingDocumentListQuery 98.3%
internal/server/repository/incoming_doc_repo.go:478: GetList 85.0%
internal/server/repository/incoming_doc_repo.go:542: GetByID 78.6%
internal/server/repository/incoming_doc_repo.go:568: GetByIDs 81.2%
internal/server/repository/incoming_doc_repo.go:606: CreateWithJournal 84.8%
internal/server/repository/incoming_doc_repo.go:690: UpdateWithOutbox 81.1%
internal/server/repository/incoming_doc_repo.go:768: saveEditExecutors 100.0%
internal/server/repository/journal_repo.go:17: NewJournalRepository 100.0%
internal/server/repository/journal_repo.go:21: CreateFromOutbox 100.0%
internal/server/repository/journal_repo.go:38: GetByDocumentID 87.5%
internal/server/repository/link_repo.go:21: SetOutbox 100.0%
internal/server/repository/link_repo.go:28: NewLinkRepository 100.0%
internal/server/repository/link_repo.go:32: CreateWithOutbox 91.7%
internal/server/repository/link_repo.go:52: CreateAndCancelOrderWithOutbox 78.6%
internal/server/repository/link_repo.go:75: insertDocumentLink 100.0%
internal/server/repository/link_repo.go:84: cancelAdministrativeOrderByLink 60.0%
internal/server/repository/link_repo.go:101: DeleteWithOutbox 75.0%
internal/server/repository/link_repo.go:127: GetByID 87.5%
internal/server/repository/link_repo.go:147: GetByDocumentID 87.0%
internal/server/repository/link_repo.go:206: GetGraph 78.6%
internal/server/repository/nomenclature_repo.go:19: SetOutbox 100.0%
internal/server/repository/nomenclature_repo.go:22: NewNomenclatureRepository 100.0%
internal/server/repository/nomenclature_repo.go:27: GetAll 88.0%
internal/server/repository/nomenclature_repo.go:71: GetByID 85.7%
internal/server/repository/nomenclature_repo.go:91: CreateWithOutbox 71.4%
internal/server/repository/nomenclature_repo.go:114: UpdateWithOutbox 76.9%
internal/server/repository/nomenclature_repo.go:159: DeleteWithOutbox 73.3%
internal/server/repository/nomenclature_repo.go:183: GetActiveByKind 76.9%
internal/server/repository/outbox_repo.go:29: NewOutboxRepository 100.0%
internal/server/repository/outbox_repo.go:34: enqueueOutboxEffects 100.0%
internal/server/repository/outbox_repo.go:50: enqueueDocumentCreationJournalTx 75.0%
internal/server/repository/outbox_repo.go:58: EnqueueTx 81.8%
internal/server/repository/outbox_repo.go:82: Enqueue 85.7%
internal/server/repository/outbox_repo.go:105: ClaimPending 76.2%
internal/server/repository/outbox_repo.go:136: MarkProcessed 100.0%
internal/server/repository/outbox_repo.go:145: MarkFailed 75.0%
internal/server/repository/outbox_repo.go:158: outboxClaimUpdated 75.0%
internal/server/repository/outbox_repo.go:167: Requeue 88.9%
internal/server/repository/outbox_repo.go:184: Stats 100.0%
internal/server/repository/outbox_repo.go:198: QueueStats 100.0%
internal/server/repository/outbox_repo.go:212: DeleteProcessedBefore 77.8%
internal/server/repository/outbox_repo.go:237: RequiredAuditStats 100.0%
internal/server/repository/outbox_repo.go:250: GetFailed 84.6%
internal/server/repository/outbox_repo.go:272: ReleaseStaleClaims 100.0%
internal/server/repository/outgoing_doc_repo.go:21: SetOutbox 100.0%
internal/server/repository/outgoing_doc_repo.go:24: NewOutgoingDocumentRepository 100.0%
internal/server/repository/outgoing_doc_repo.go:29: GetList 94.2%
internal/server/repository/outgoing_doc_repo.go:159: GetByID 85.7%
internal/server/repository/outgoing_doc_repo.go:200: GetByIDs 76.9%
internal/server/repository/outgoing_doc_repo.go:230: CreateWithJournal 87.2%
internal/server/repository/outgoing_doc_repo.go:315: resolveOutgoingRecipient 83.3%
internal/server/repository/outgoing_doc_repo.go:326: UpdateWithOutbox 79.2%
internal/server/repository/outgoing_doc_repo.go:422: saveLetterExecutor 100.0%
internal/server/repository/reference_repo.go:20: SetOutbox 100.0%
internal/server/repository/reference_repo.go:22: execWithOutbox 80.0%
internal/server/repository/reference_repo.go:46: NewReferenceRepository 100.0%
internal/server/repository/reference_repo.go:53: GetAllOrganizations 76.9%
internal/server/repository/reference_repo.go:78: FindOrCreateOrganization 100.0%
internal/server/repository/reference_repo.go:82: findOrCreateOrganization 90.9%
internal/server/repository/reference_repo.go:114: SearchOrganizations 76.9%
internal/server/repository/reference_repo.go:140: UpdateOrganizationWithOutbox 72.2%
internal/server/repository/reference_repo.go:168: invalidateOrganizationEdits 100.0%
internal/server/repository/reference_repo.go:176: DeleteOrganizationWithOutbox 100.0%
internal/server/repository/reference_repo.go:180: MergeOrganizationsWithOutbox 68.6%
internal/server/repository/reference_repo.go:239: GetAllResolutionExecutors 76.9%
internal/server/repository/reference_repo.go:263: FindOrCreateResolutionExecutor 90.9%
internal/server/repository/reference_repo.go:290: SearchResolutionExecutors 76.9%
internal/server/repository/reference_repo.go:315: UpdateResolutionExecutorWithOutbox 100.0%
internal/server/repository/reference_repo.go:319: DeleteResolutionExecutorWithOutbox 100.0%
internal/server/repository/reporting_repo.go:23: NewReportingRepository 100.0%
internal/server/repository/reporting_repo.go:26: ForDepartment 100.0%
internal/server/repository/reporting_repo.go:29: ForAll 100.0%
internal/server/repository/reporting_repo.go:33: reportPeriodColumn 100.0%
internal/server/repository/reporting_repo.go:45: Run 81.8%
internal/server/repository/reporting_repo.go:78: rows 89.5%
internal/server/repository/reporting_repo.go:165: controlQuery 100.0%
internal/server/repository/reporting_repo.go:180: deadlineReportArgs 100.0%
internal/server/repository/reporting_repo.go:184: uniqueDocumentCount 100.0%
internal/server/repository/reporting_repo.go:201: documentPeriodPredicate 100.0%
internal/server/repository/reporting_repo.go:207: filterDescription 95.5%
internal/server/repository/reporting_repo.go:243: openOverdueCount 100.0%
internal/server/repository/reporting_repo.go:249: FilterOptions 75.0%
internal/server/repository/reporting_repo.go:278: options 80.0%
internal/server/repository/reporting_repo.go:287: departmentsSQL 100.0%
internal/server/repository/reporting_repo.go:291: organizationsSQL 100.0%
internal/server/repository/section_worker.go:21: Run 100.0%
internal/server/repository/section_worker.go:100: Step 90.3%
internal/server/repository/section_worker.go:147: refreshDocuments 77.8%
internal/server/repository/section_worker.go:165: refreshBatch 87.5%
internal/server/repository/section_worker.go:191: refreshUser 85.7%
internal/server/repository/sections.go:16: SectionRevision 100.0%
internal/server/repository/sections.go:22: SectionCounts 87.5%
internal/server/repository/sections.go:38: SectionJob 100.0%
internal/server/repository/sections.go:44: ListSections 78.8%
internal/server/repository/sections.go:98: RebuildSections 78.9%
internal/server/repository/server_session_repo.go:18: NewServerSessionRepository 100.0%
internal/server/repository/server_session_repo.go:25: Create 87.5%
internal/server/repository/server_session_repo.go:58: GetActiveByTokenHash 85.7%
internal/server/repository/server_session_repo.go:75: RevokeByTokenHash 75.0%
internal/server/repository/server_session_repo.go:83: DeleteExpired 75.0%
internal/server/repository/server_session_repo.go:92: Activity 80.0%
internal/server/repository/settings.go:14: SetOutbox 100.0%
internal/server/repository/settings.go:17: NewSettingsRepository 100.0%
internal/server/repository/settings.go:22: Get 100.0%
internal/server/repository/settings.go:33: GetAll 84.6%
internal/server/repository/settings.go:55: UpdateWithOutbox 77.8%
internal/server/repository/sql_values.go:5: nullableSQLValue 100.0%
internal/server/repository/statistics_repo.go:27: NewStatisticsRepository 100.0%
internal/server/repository/statistics_repo.go:32: ForUser 100.0%
internal/server/repository/statistics_repo.go:35: ForDepartment 100.0%
internal/server/repository/statistics_repo.go:38: ForAll 100.0%
internal/server/repository/statistics_repo.go:41: deadlinePredicate 100.0%
internal/server/repository/statistics_repo.go:47: readPredicate 87.5%
internal/server/repository/statistics_repo.go:63: GetDocumentOverview 94.1%
internal/server/repository/statistics_repo.go:101: GetDocumentReport 88.6%
internal/server/repository/statistics_repo.go:162: GetNomenclatureOptions 80.0%
internal/server/repository/statistics_repo.go:172: nomenclatureOptionsSQL 100.0%
internal/server/repository/statistics_repo.go:182: GetUserOptions 80.0%
internal/server/repository/statistics_repo.go:192: userOptionsSQL 100.0%
internal/server/repository/statistics_repo.go:201: GetExecutorOptions 80.0%
internal/server/repository/statistics_repo.go:210: executorOptionsSQL 100.0%
internal/server/repository/statistics_repo.go:215: GetDeadlineMonthlyOverview 76.9%
internal/server/repository/statistics_repo.go:258: GetDeadlineMonthlyByExecutor 76.9%
internal/server/repository/statistics_repo.go:292: GetDeadlineOverdueRating 80.0%
internal/server/repository/statistics_repo.go:316: GetDeadlineStatusCounts 80.0%
internal/server/repository/statistics_repo.go:332: GetDeadlineReport 92.9%
internal/server/repository/statistics_repo.go:373: GetSystemUserCount 80.0%
internal/server/repository/statistics_repo.go:383: GetSystemDocumentCount 80.0%
internal/server/repository/statistics_repo.go:393: GetDBSize 100.0%
internal/server/repository/statistics_repo.go:402: scanOptions 88.9%
internal/server/repository/statistics_repo.go:417: scanReportRows 88.9%
internal/server/repository/user_event_repo.go:21: NewUserEventRepository 100.0%
internal/server/repository/user_event_repo.go:26: CreateFromOutbox 100.0%
internal/server/repository/user_event_repo.go:44: GetList 83.3%
internal/server/repository/user_event_repo.go:116: CountUnread 100.0%
internal/server/repository/user_event_repo.go:126: MarkDocumentRead 100.0%
internal/server/repository/user_event_repo.go:137: MarkAllRead 100.0%
internal/server/repository/user_event_repo.go:150: scanUserEvent 92.3%
internal/server/repository/user_repo.go:23: SetOutbox 100.0%
internal/server/repository/user_repo.go:28: NewUserRepository 100.0%
internal/server/repository/user_repo.go:41: getUserByCondition 88.9%
internal/server/repository/user_repo.go:81: GetByLogin 100.0%
internal/server/repository/user_repo.go:86: GetByID 100.0%
internal/server/repository/user_repo.go:91: GetAll 80.0%
internal/server/repository/user_repo.go:147: CreateWithOutbox 71.4%
internal/server/repository/user_repo.go:181: CreateInitialAdmin 73.7%
internal/server/repository/user_repo.go:222: UpdateWithOutbox 63.0%
internal/server/repository/user_repo.go:264: GetUserSystemPermissions 76.9%
internal/server/repository/user_repo.go:289: UpdatePassword 100.0%
internal/server/repository/user_repo.go:293: updatePassword 64.7%
internal/server/repository/user_repo.go:327: ResetPasswordWithOutbox 68.2%
internal/server/repository/user_repo.go:360: UpdateProfileWithOutbox 100.0%
internal/server/repository/user_repo.go:364: updateProfile 81.2%
internal/server/repository/user_repo.go:394: IncrementFailedLoginAttemptsWithOutbox 74.1%
internal/server/repository/user_repo.go:438: IsActiveAdministratorInvariant 100.0%
internal/server/repository/user_repo.go:443: recordProtectedAdministratorAttempt 71.4%
internal/server/repository/user_repo.go:475: batchLoadUserSystemPermissions 82.4%
internal/server/repository/user_repo.go:509: CountUsers 100.0%
internal/server/repository/workspace_documents.go:12: RecentDocuments 86.7%
internal/server/repository/workspace_documents.go:62: Registrations 91.3%
internal/server/repository/workspace_repo.go:8: NewWorkspaceRepository 100.0%
internal/server/sections.go:15: listSections 58.3%
internal/server/sections.go:31: rebuildSections 77.8%
internal/server/sections.go:44: sectionJob 50.0%
internal/server/security/password.go:12: VerifyPassword 100.0%
internal/server/security/password.go:19: ValidatePassword 100.0%
internal/server/security/password.go:52: HashPassword 75.0%
internal/server/security/password.go:61: GenerateTemporaryPassword 87.5%
internal/server/services/admin_audit_log_service.go:16: NewAdminAuditLogService 100.0%
internal/server/services/admin_audit_log_service.go:24: GetAll 76.9%
internal/server/services/admin_number_override.go:12: buildAdminNumberOverride 90.9%
internal/server/services/administrative_order_command_handler.go:24: NewAdministrativeOrderCommandHandler 100.0%
internal/server/services/administrative_order_command_handler.go:37: Kind 100.0%
internal/server/services/administrative_order_command_handler.go:42: Register 80.4%
internal/server/services/administrative_order_command_handler.go:129: RegisterDocument 100.0%
internal/server/services/administrative_order_command_handler.go:138: CreateAdminDraft 70.0%
internal/server/services/administrative_order_command_handler.go:195: Update 83.3%
internal/server/services/administrative_order_command_handler.go:272: UpdateDocument 100.0%
internal/server/services/administrative_order_command_handler.go:280: parseOptionalDate 100.0%
internal/server/services/administrative_order_command_handler.go:292: parseOptionalDateTime 100.0%
internal/server/services/administrative_order_command_handler.go:307: validateOrderActivity 100.0%
internal/server/services/administrative_order_command_handler.go:317: normalizeFullNames 100.0%
internal/server/services/administrative_order_query_handler.go:17: NewAdministrativeOrderQueryHandler 100.0%
internal/server/services/administrative_order_query_handler.go:22: Kind 100.0%
internal/server/services/administrative_order_query_handler.go:27: GetCard 100.0%
internal/server/services/administrative_order_query_handler.go:36: GetList 100.0%
internal/server/services/administrative_order_service.go:22: NewAdministrativeOrderService 100.0%
internal/server/services/administrative_order_service.go:35: MarkAcknowledged 78.6%
internal/server/services/citizen_appeal_command_handler.go:37: NewCitizenAppealCommandHandler 100.0%
internal/server/services/citizen_appeal_command_handler.go:52: Kind 100.0%
internal/server/services/citizen_appeal_command_handler.go:57: Register 83.0%
internal/server/services/citizen_appeal_command_handler.go:161: RegisterDocument 100.0%
internal/server/services/citizen_appeal_command_handler.go:171: CreateAdminDraft 70.0%
internal/server/services/citizen_appeal_command_handler.go:231: Update 77.1%
internal/server/services/citizen_appeal_command_handler.go:323: UpdateDocument 100.0%
internal/server/services/citizen_appeal_command_handler.go:332: buildCorrespondents 100.0%
internal/server/services/citizen_appeal_command_handler.go:349: buildResolutions 92.3%
internal/server/services/citizen_appeal_command_handler.go:378: ensureResolutionExecutors 88.9%
internal/server/services/citizen_appeal_command_handler.go:394: parseCommandDate 100.0%
internal/server/services/citizen_appeal_command_handler.go:402: normalizeAppealType 100.0%
internal/server/services/citizen_appeal_command_handler.go:410: validateCitizenAppealRequiredFields 100.0%
internal/server/services/citizen_appeal_command_handler.go:426: stringPtr 100.0%
internal/server/services/citizen_appeal_command_handler.go:430: optionalStringPtr 100.0%
internal/server/services/citizen_appeal_query_handler.go:17: NewCitizenAppealQueryHandler 100.0%
internal/server/services/citizen_appeal_query_handler.go:22: Kind 100.0%
internal/server/services/citizen_appeal_query_handler.go:27: GetCard 100.0%
internal/server/services/citizen_appeal_query_handler.go:37: GetList 100.0%
internal/server/services/comment_service.go:24: NewCommentService 100.0%
internal/server/services/comment_service.go:28: List 100.0%
internal/server/services/comment_service.go:35: Add 88.9%
internal/server/services/deadline_control_service.go:23: NewDeadlineControlService 100.0%
internal/server/services/deadline_control_service.go:27: NewDeadlineControlServiceWithClock 100.0%
internal/server/services/deadline_control_service.go:31: actor 66.7%
internal/server/services/deadline_control_service.go:37: validateDeadlineID 75.0%
internal/server/services/deadline_control_service.go:44: executorIDs 100.0%
internal/server/services/deadline_control_service.go:45: requireDeadlineVersion 100.0%
internal/server/services/deadline_control_service.go:51: requireActiveDeadline 100.0%
internal/server/services/deadline_control_service.go:57: requireEligibleDeadlineExecutors 83.3%
internal/server/services/deadline_control_service.go:68: ListExecutors 66.7%
internal/server/services/deadline_control_service.go:74: SaveExternalExecutor 66.7%
internal/server/services/deadline_control_service.go:89: List 68.8%
internal/server/services/deadline_control_service.go:116: newDeadlineControl 100.0%
internal/server/services/deadline_control_service.go:119: Create 80.0%
internal/server/services/deadline_control_service.go:142: Update 72.2%
internal/server/services/deadline_control_service.go:192: Complete 78.3%
internal/server/services/deadline_control_service.go:290: Cancel 70.5%
internal/server/services/deadline_control_service.go:351: CreateSeries 75.9%
internal/server/services/deadline_control_service.go:393: GetSeries 64.3%
internal/server/services/deadline_control_service.go:414: UpdateSeries 51.3%
internal/server/services/deadline_control_service.go:469: StopSeries 100.0%
internal/server/services/deadline_control_service.go:472: ResumeSeries 100.0%
internal/server/services/deadline_control_service.go:475: changeSeriesActivity 73.5%
internal/server/services/deadline_control_service.go:544: advanceSeries 81.8%
internal/server/services/deadline_control_service.go:560: deadlineJournalEvent 71.4%
internal/server/services/deadline_control_service.go:575: emitDeadlineChange 84.0%
internal/server/services/deadline_control_service.go:612: emitDeadlineSeriesChange 76.5%
internal/server/services/deadline_control_service.go:638: PreviewResume 73.9%
internal/server/services/document_access_service.go:18: NewDocumentAccessService 100.0%
internal/server/services/document_access_service.go:22: RequireDomainRead 100.0%
internal/server/services/document_access_service.go:23: uniqueDocumentIDs 100.0%
internal/server/services/document_access_service.go:34: RequireExists 66.7%
internal/server/services/document_access_service.go:44: getCurrentSubjects 66.7%
internal/server/services/document_access_service.go:58: hasPermission 62.5%
internal/server/services/document_access_service.go:73: GetCurrentReadUserID 100.0%
internal/server/services/document_access_service.go:76: RequireCreate 83.3%
internal/server/services/document_access_service.go:86: ResolveReadScope 66.7%
internal/server/services/document_access_service.go:96: RequireReadResolved 86.7%
internal/server/services/document_access_service.go:121: ResolveReadableDocumentIDs 77.8%
internal/server/services/document_access_service.go:150: ResolveReadableDocuments 93.8%
internal/server/services/document_access_service.go:174: RequireReadAnyType 75.0%
internal/server/services/document_access_service.go:181: RequireDocumentAction 81.8%
internal/server/services/document_access_service.go:198: RequireLink 100.0%
internal/server/services/document_access_service.go:202: ResolveLink 82.4%
internal/server/services/document_access_service.go:228: RequireViewJournal 100.0%
internal/server/services/document_correspondent.go:11: buildDocumentCorrespondent 84.6%
internal/server/services/document_kind_command_handler.go:12: documentCommandHash 75.0%
internal/server/services/document_kind_command_handler.go:37: NewDocumentKindCommandRegistry 100.0%
internal/server/services/document_kind_command_handler.go:50: Get 100.0%
internal/server/services/document_kind_command_handler.go:64: NewDocumentCommandEngine 100.0%
internal/server/services/document_kind_command_handler.go:69: Register 100.0%
internal/server/services/document_kind_command_handler.go:89: Update 90.9%
internal/server/services/document_kind_command_handler.go:109: CreateAdminDraft 81.8%
internal/server/services/document_kind_query_handler.go:23: NewDocumentKindQueryRegistry 100.0%
internal/server/services/document_kind_query_handler.go:36: Get 100.0%
internal/server/services/document_pages.go:5: validatePageCounts 100.0%
internal/server/services/document_query_engine.go:21: NewDocumentQueryEngine 100.0%
internal/server/services/document_query_engine.go:34: GetByID 85.7%
internal/server/services/document_query_engine.go:61: GetList 81.8%
internal/server/services/document_query_engine.go:82: Search 92.0%
internal/server/services/document_registration_link.go:10: buildRegistrationLink 88.9%
internal/server/services/incoming_letter_command_handler.go:25: Kind 100.0%
internal/server/services/incoming_letter_command_handler.go:30: NewIncomingLetterCommandHandler 100.0%
internal/server/services/incoming_letter_command_handler.go:45: Register 83.9%
internal/server/services/incoming_letter_command_handler.go:152: RegisterDocument 100.0%
internal/server/services/incoming_letter_command_handler.go:162: CreateAdminDraft 73.3%
internal/server/services/incoming_letter_command_handler.go:223: Update 83.7%
internal/server/services/incoming_letter_command_handler.go:303: buildCorrespondents 100.0%
internal/server/services/incoming_letter_command_handler.go:320: UpdateDocument 100.0%
internal/server/services/incoming_letter_query_handler.go:17: NewIncomingLetterQueryHandler 100.0%
internal/server/services/incoming_letter_query_handler.go:22: Kind 100.0%
internal/server/services/incoming_letter_query_handler.go:27: GetCard 100.0%
internal/server/services/incoming_letter_query_handler.go:37: GetList 100.0%
internal/server/services/journal_service.go:18: NewJournalService 100.0%
internal/server/services/journal_service.go:26: GetByDocumentID 100.0%
internal/server/services/link_service.go:29: NewLinkService 100.0%
internal/server/services/link_service.go:49: linkJournalEffects 85.7%
internal/server/services/link_service.go:62: LinkDocuments 85.2%
internal/server/services/link_service.go:118: UnlinkDocument 87.5%
internal/server/services/link_service.go:146: GetDocumentLinks 82.6%
internal/server/services/link_service.go:185: GetDocumentFlow 91.0%
internal/server/services/link_service.go:347: graphDateSortKey 66.7%
internal/server/services/link_service.go:361: loadGraphCards 89.7%
internal/server/services/link_service.go:409: validateDocumentLinkType 100.0%
internal/server/services/link_service.go:421: mapKeys 100.0%
internal/server/services/link_service.go:429: keepReadableGraphLinksReachableFromRoot 78.6%
internal/server/services/outbox_admin_service.go:17: NewOutboxAdminService 100.0%
internal/server/services/outbox_admin_service.go:21: GetStats 66.7%
internal/server/services/outbox_admin_service.go:28: GetFailed 100.0%
internal/server/services/outbox_admin_service.go:35: Requeue 100.0%
internal/server/services/outgoing_letter_command_handler.go:24: Kind 100.0%
internal/server/services/outgoing_letter_command_handler.go:29: NewOutgoingLetterCommandHandler 100.0%
internal/server/services/outgoing_letter_command_handler.go:42: Register 79.5%
internal/server/services/outgoing_letter_command_handler.go:120: RegisterDocument 100.0%
internal/server/services/outgoing_letter_command_handler.go:130: CreateAdminDraft 71.0%
internal/server/services/outgoing_letter_command_handler.go:188: Update 82.9%
internal/server/services/outgoing_letter_command_handler.go:256: UpdateDocument 100.0%
internal/server/services/outgoing_letter_query_handler.go:17: NewOutgoingLetterQueryHandler 100.0%
internal/server/services/outgoing_letter_query_handler.go:22: Kind 100.0%
internal/server/services/outgoing_letter_query_handler.go:27: GetCard 100.0%
internal/server/services/outgoing_letter_query_handler.go:37: GetList 100.0%
internal/server/services/reporting_service.go:21: NewReportingService 100.0%
internal/server/services/reporting_service.go:23: FilterOptions 100.0%
internal/server/services/reporting_service.go:27: ValidateReportRequest 51.1%
internal/server/services/reporting_service.go:105: Run 95.7%
internal/server/services/statistics_service.go:32: NewStatisticsService 100.0%
internal/server/services/statistics_service.go:37: GetDocumentStatistics 90.0%
internal/server/services/statistics_service.go:55: GetDocumentReport 81.8%
internal/server/services/statistics_service.go:97: GetDocumentFilterOptions 66.7%
internal/server/services/statistics_service.go:119: GetDeadlineStatistics 92.0%
internal/server/services/statistics_service.go:171: runStatisticsQueries 75.0%
internal/server/services/statistics_service.go:208: GetDeadlineReport 72.7%
internal/server/services/statistics_service.go:233: GetDeadlineFilterOptions 66.7%
internal/server/services/statistics_service.go:247: GetSystemStatistics 84.2%
internal/server/services/statistics_service.go:282: requirePermission 80.0%
internal/server/services/statistics_service.go:292: currentYearRange 100.0%
internal/server/services/statistics_service.go:298: parseStatisticsDateRange 100.0%
internal/server/services/statistics_service.go:320: validateOptionalUUID 100.0%
internal/server/services/statistics_service.go:330: documentKindOptions 100.0%
internal/server/services/statistics_service.go:342: documentKindCategories 100.0%
internal/server/services/statistics_service.go:350: withDocumentKindReportLabels 100.0%
internal/server/services/statistics_service.go:357: withDeadlineStatusLabels 100.0%
internal/server/services/statistics_service.go:367: categoriesFromPoints 100.0%
internal/server/services/statistics_service.go:375: completeMonthlySeries 100.0%
internal/server/services/statistics_service.go:410: sumReportRows 100.0%
internal/server/services/statistics_service.go:418: monthLabel 75.0%
internal/server/services/user_event_service.go:20: NewUserEventService 100.0%
internal/server/services/user_event_service.go:25: GetCurrentUserEvents 90.9%
internal/server/services/user_event_service.go:50: GetUnreadCount 100.0%
internal/server/services/user_event_service.go:59: MarkDocumentRead 85.7%
internal/server/services/user_event_service.go:72: MarkAllRead 100.0%
internal/server/services/user_event_service.go:80: currentUserUUID 100.0%
internal/server/services/workspace_service.go:16: NewWorkspaceService 100.0%
internal/server/services/workspace_service.go:21: GetRecentDocuments 82.6%
internal/server/services/workspace_service.go:60: Registrations 0.0%
internal/server/session_cleanup.go:17: Run 63.6%
internal/server/session_cleanup.go:38: cleanup 83.3%
internal/server/settings_management.go:24: listSettings 60.0%
internal/server/settings_management.go:33: getSetting 75.0%
internal/server/settings_management.go:46: updateSetting 73.9%
internal/server/settings_management.go:84: settingKey 100.0%
internal/server/settings_management.go:95: validateSystemSettingValue 100.0%
internal/server/settings_management.go:106: settingAuditLabel 85.7%
internal/server/statistics.go:41: workspaceService 100.0%
internal/server/statistics.go:44: statisticsService 100.0%
internal/server/statistics.go:53: resolveDataScope 100.0%
internal/server/statistics.go:81: writeStatisticsResult 100.0%
internal/server/statistics.go:89: getDocumentStatistics 100.0%
internal/server/statistics.go:97: getDocumentStatisticsFilters 0.0%
internal/server/statistics.go:105: getDeadlineStatistics 0.0%
internal/server/statistics.go:113: getDeadlineStatisticsFilters 0.0%
internal/server/statistics.go:121: getSystemStatistics 100.0%
internal/server/statistics.go:125: getDocumentStatisticsReport 88.9%
internal/server/statistics.go:139: getDeadlineStatisticsReport 0.0%
internal/server/statistics.go:153: getWorkspaceDocuments 100.0%
internal/server/statistics.go:158: getRegistrations 0.0%
internal/server/system.go:16: systemStatus 69.2%
internal/server/system.go:60: systemCompatibility 92.3%
internal/server/system.go:104: parseSemanticVersion 93.3%
internal/server/system.go:128: less 100.0%
internal/server/technical_logs.go:27: queryLogs 88.9%
internal/server/technical_logs.go:53: logParams 91.3%
internal/server/technical_logs.go:101: readSeq 77.3%
internal/server/technical_logs.go:133: logText 75.0%
internal/server/technical_logs.go:141: entry 87.5%
internal/server/telemetry.go:21: ingestTechnicalLogs 81.8%
internal/server/telemetry.go:57: validateTechnicalLogEvent 63.6%
internal/server/telemetry.go:76: sensitiveTechnicalLogKey 100.0%
internal/server/telemetry.go:89: technicalLogLevel 40.0%
internal/server/testutil/integrationdb/document_people.go:13: SeedLetterStaff 75.0%
internal/server/testutil/integrationdb/integrationdb.go:22: Open 61.9%
internal/server/testutil/integrationdb/integrationdb.go:54: ValidateDSN 100.0%
internal/server/testutil/integrationdb/integrationdb.go:65: databaseName 88.9%
internal/server/user_administration.go:32: getUserAccessProfile 77.8%
internal/server/user_administration.go:46: updateUserAccessProfile 79.3%
internal/server/user_administration.go:87: listDepartments 60.0%
internal/server/user_administration.go:96: createDepartment 57.1%
internal/server/user_administration.go:116: updateDepartment 55.6%
internal/server/user_administration.go:141: deleteDepartment 53.8%
internal/server/user_administration.go:160: currentAccessSummary 76.3%
internal/server/user_administration.go:237: targetUser 83.3%
internal/server/users.go:33: listUsers 75.0%
internal/server/users.go:46: createUser 70.0%
internal/server/users.go:99: updateUser 65.7%
internal/server/users.go:147: validateBirthDate 100.0%
internal/server/users.go:158: validateUserInput 50.0%
internal/server/users.go:170: resetUserPassword 74.1%
internal/server/users.go:207: userAuditEffect 66.7%
internal/server/users.go:216: activeAdministratorConflict 100.0%
internal/server/users.go:223: writeUserError 78.9%
internal/server/workflows.go:21: userEventService 100.0%
internal/server/workflows.go:25: administrativeOrderAcknowledgmentService 100.0%
internal/server/workflows.go:29: listUserEvents 0.0%
internal/server/workflows.go:43: getUnreadUserEventCount 0.0%
internal/server/workflows.go:52: markDocumentUserEventsRead 0.0%
internal/server/workflows.go:61: markAllUserEventsRead 60.0%
internal/server/workflows.go:70: markAdministrativeOrderAcknowledged 60.0%
internal/shared/attachmentname/filename.go:9: Normalize 100.0%
internal/shared/buildinfo/buildinfo.go:22: Current 100.0%
internal/shared/buildinfo/buildinfo.go:27: Valid 100.0%
internal/shared/buildinfo/buildinfo.go:31: Matches 100.0%
internal/shared/buildinfo/buildinfo.go:32: Version 100.0%
internal/shared/buildinfo/buildinfo.go:38: String 100.0%
internal/shared/buildinfo/buildinfo.go:39: Parse 100.0%
internal/shared/buildinfo/buildinfo.go:50: LDFlags 0.0%
internal/shared/logger/logger.go:10: CLEFHandlerOptions 100.0%
internal/shared/logger/logger.go:31: Install 100.0%
internal/shared/logger/logger.go:48: RedactText 100.0%
internal/shared/personalname/name.go:12: Normalize 100.0%
internal/shared/personalname/name.go:28: Display 100.0%
internal/shared/releaseassets/version.go:14: CurrentVersion 71.4%
internal/shared/startupdiag/startupdiag.go:20: Error 0.0%
internal/shared/startupdiag/startupdiag.go:28: normalized 100.0%
internal/shared/startupdiag/startupdiag.go:46: Write 100.0%
internal/shared/startupdiag/startupdiag.go:61: Log 88.9%
total: (statements) 79.7%
```

import React from 'react';
import { beforeEach, expect, test, vi } from 'vitest';
import { act, fireEvent, screen, waitFor } from '@testing-library/react';
import RegistrationDeskTable from '../../src/components/RegistrationDeskTable';
import DeadlineDashboardPage from '../../src/pages/DeadlineDashboardPage';
import { deadlinesChanged, organizationToday } from '../../src/features/deadlines/deadlineEvents';
import { deferred, renderWithApp } from '../componentTestUtils';
const api = vi.hoisted(() => ({ canExecute: true, canControl: true, Registrations: vi.fn(), List: vi.fn(), ListExecutors: vi.fn(), listeners: [] as Array<(event: { topic: string; resource?: string }) => void> }));
vi.mock('../../wailsjs/go/services/DeadlineControlService', () => api);
vi.mock('../../wailsjs/go/services/WorkspaceService', () => api);
vi.mock('../../src/events/serverEvents', () => ({ onServerEvent: (listener: (event: { topic: string; resource?: string }) => void) => { api.listeners.push(listener); return () => { api.listeners = api.listeners.filter((item) => item !== listener); }; } }));
vi.mock('../../src/hooks/useCurrentAccessSummary', () => ({ useCurrentAccessSummary: () => ({ hasDeadlineAccess: api.canExecute || api.canControl, summary: { isDocumentParticipant: api.canExecute }, hasAnyAction: () => api.canControl, registrationKinds: [{ code: "incoming_letter", label: "Входящее", pageKey: "incoming" }] }) }));
vi.mock('../../src/components/RecentDocumentsPanel', () => ({ default: () => null }));
vi.mock('../../src/components/DocumentSearchPanel', () => ({ default: () => null }));
vi.mock('../../src/components/WorkspaceUserEventsPanel', () => ({ default: () => null }));
vi.mock('../../src/components/DocumentViewModal', () => ({ default: () => null }));
beforeEach(() => { api.canExecute = true; api.canControl = true; api.ListExecutors.mockResolvedValue([]); });
test('dashboard navigation uses the same scope and dates as its counter', async () => {
  api.List.mockResolvedValue({ total: 3, items: [] });
  const open = vi.fn();
  renderWithApp(<DeadlineDashboardPage onOpenControls={open} onOpenRegister={vi.fn()} />);
  fireEvent.click(await screen.findByRole('button', { name: 'Сегодня' }));
  expect(open).toHaveBeenCalledWith({ mineOnly: true, manageOnly: false, status: 'active', dueFrom: organizationToday(), dueTo: organizationToday() });
  expect(api.List).toHaveBeenCalledWith(expect.objectContaining({ ...open.mock.calls[0][0], page: 1, pageSize: 1 }));
});

test('dashboard restores the active controls table and navigates to all active controls', async () => {
  api.List.mockResolvedValue({ total: 1, items: [{ id: 'control-1', documentId: 'doc-1', documentKind: 'incoming_letter', documentNumber: 'ВХ-42', subject: 'Подготовить ответ', dueDate: organizationToday() }] });
  const open = vi.fn();
  renderWithApp(<DeadlineDashboardPage onOpenControls={open} onOpenRegister={vi.fn()} />);
  expect(await screen.findByText('Подготовить ответ')).toBeInTheDocument();
  expect(screen.getByText('ВХ-42')).toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: 'Все сроки' }));
  expect(open).toHaveBeenCalledWith({ mineOnly: true, manageOnly: false, status: 'active' });
  expect(api.List).toHaveBeenCalledWith(expect.objectContaining({ status: 'active', pageSize: 5 }));
});


test('stopped series metric and query are available only in control mode', async () => {
  api.List.mockClear();
  api.List.mockResolvedValue({ total: 0, items: [] });
  const open = vi.fn();
  renderWithApp(<DeadlineDashboardPage onOpenControls={open} onOpenRegister={vi.fn()} />);
  await waitFor(() => expect(api.List).toHaveBeenCalledTimes(5));
  expect(screen.queryByRole('button', { name: 'Остановленные серии' })).not.toBeInTheDocument();
  expect(api.List.mock.calls.some(([filter]) => filter.seriesStoppedOnly)).toBe(false);
  fireEvent.click(screen.getByRole('button', { name: 'контроль' }));
  fireEvent.click(await screen.findByRole('button', { name: 'Остановленные серии' }));
  expect(open).toHaveBeenCalledWith({ mineOnly: false, manageOnly: true, status: '', seriesStoppedOnly: true });
  await waitFor(() => expect(api.List).toHaveBeenCalledWith(expect.objectContaining({ manageOnly: true, seriesStoppedOnly: true })));
});


test('control dashboard shows primary and coexecutors, my deadlines omit the column', async () => {
  api.ListExecutors.mockClear();
  api.List.mockResolvedValue({ total: 1, items: [{ id: 'control-1', executorId: 'person-1', coExecutorIds: ['person-2'], dueDate: organizationToday(), subject: 'Ответ' }] });
  api.ListExecutors.mockResolvedValue([{ id: 'person-1', name: 'Иванов Иван' }, { id: 'person-2', name: 'Петров Пётр' }]);
  renderWithApp(<DeadlineDashboardPage onOpenControls={vi.fn()} onOpenRegister={vi.fn()} />);
  await screen.findByText('Ответ');
  expect(screen.queryByRole('columnheader', { name: 'Исполнители' })).not.toBeInTheDocument();
  expect(api.ListExecutors).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'контроль' }));
  expect(await screen.findByText('Иванов Иван')).toBeInTheDocument();
  expect(screen.getByText('Соисполнители: Петров Пётр')).toBeInTheDocument();
  expect(api.ListExecutors).toHaveBeenCalledWith(true);
  fireEvent.click(screen.getByRole('button', { name: 'мои сроки' }));
  expect(screen.queryByRole('columnheader', { name: 'Исполнители' })).not.toBeInTheDocument();
});


test('dashboard does not poll every minute and reloads on organization midnight', async () => {
  vi.useFakeTimers();
  vi.setSystemTime(new Date('2026-10-19T18:57:00Z'));
  api.List.mockClear();
  api.List.mockResolvedValue({ total: 0, items: [] });
  let unmount = () => {};
  try {
    await act(async () => { ({ unmount } = renderWithApp(<DeadlineDashboardPage onOpenControls={vi.fn()} onOpenRegister={vi.fn()} />)); });
    expect(api.List).toHaveBeenCalledTimes(5);
    expect(screen.queryByRole('button', { name: 'Обновить' })).not.toBeInTheDocument();
    await act(async () => { vi.advanceTimersByTime(120_000); });
    expect(api.List).toHaveBeenCalledTimes(5);
    await act(async () => { vi.advanceTimersByTime(60_000); });
    expect(api.List).toHaveBeenCalledTimes(10);
    expect(api.List).toHaveBeenCalledWith(expect.objectContaining({ dueFrom: '2026-10-20', dueTo: '2026-10-20' }));
    await act(async () => { deadlinesChanged(); });
    expect(api.List).toHaveBeenCalledTimes(15);
    await act(async () => { api.listeners.forEach((listener) => listener({ topic: 'document-changed', resource: 'controls' })); vi.advanceTimersByTime(100); });
    expect(api.List).toHaveBeenCalledTimes(20);
    await act(async () => { api.listeners.forEach((listener) => listener({ topic: 'document-changed', resource: 'document' })); vi.advanceTimersByTime(100); });
    expect(api.List).toHaveBeenCalledTimes(25);
  } finally { unmount(); vi.useRealTimers(); }
});

test('dashboard offers retry only after a failed load', async () => {
  api.List.mockRejectedValueOnce(new Error('Нет связи')).mockResolvedValue({ total: 0, items: [] });
  renderWithApp(<DeadlineDashboardPage onOpenControls={vi.fn()} onOpenRegister={vi.fn()} />);
  fireEvent.click(await screen.findByRole('button', { name: 'Повторить' }));
  await waitFor(() => expect(screen.queryByRole('button', { name: 'Повторить' })).not.toBeInTheDocument());
  expect(screen.queryByRole('button', { name: 'Обновить' })).not.toBeInTheDocument();
});

test('dashboard discards a response arriving between access invalidation and refresh', async () => {
  vi.useFakeTimers();
  try {
    const pending = deferred<{ total: number; items: { id: string; subject: string; dueDate: string }[] }>();
    api.List.mockClear().mockReturnValueOnce(pending.promise).mockResolvedValue({ total: 0, items: [] });
    renderWithApp(<DeadlineDashboardPage onOpenControls={vi.fn()} onOpenRegister={vi.fn()} />);
    expect(api.List).toHaveBeenCalledTimes(5);
    act(() => api.listeners.forEach((listener) => listener({ topic: 'access-changed' })));
    await act(async () => pending.resolve({ total: 1, items: [{ id: 'stale', subject: 'Отозванный контроль', dueDate: organizationToday() }] }));
    expect(api.List).toHaveBeenCalledTimes(5);
    expect(screen.queryByText('Отозванный контроль')).not.toBeInTheDocument();
    await act(async () => { vi.advanceTimersByTime(100); });
    expect(api.List).toHaveBeenCalledTimes(10);
  } finally {
    vi.useRealTimers();
  }
});

test.each([
  [false, true, false],
  [true, false, true],
])('single deadline mode for executor=%s controller=%s', async (executor, controller, mine) => {
  api.canExecute = executor;
  api.canControl = controller;
  api.List.mockClear().mockResolvedValue({ items: [], total: 0 });
  renderWithApp(<DeadlineDashboardPage onOpenControls={vi.fn()} onOpenRegister={vi.fn()} />);
  await screen.findByText('Актуальные сроки');
  expect(screen.queryByRole('group', { name: 'Режим рабочего стола' })).toBeNull();
  expect(api.List.mock.calls.every(([filter]) => filter.mineOnly === mine && filter.manageOnly === !mine)).toBe(true);
  expect(api.List).toHaveBeenCalled();
});

test('registration-only desk loads both document tables without deadline requests', async () => {
  api.canExecute = api.canControl = false;
  api.List.mockClear();
  api.Registrations.mockResolvedValue({ items: [], total: 0, today: 2 });
  renderWithApp(<DeadlineDashboardPage onOpenControls={vi.fn()} onOpenRegister={vi.fn()} />);
  await screen.findByText('Вы зарегистрировали сегодня · 2');
  const history = screen.getByText('Мои последние регистрации');
  expect(history.parentElement?.parentElement).toContainElement(screen.getByText('Вы зарегистрировали сегодня · 2'));
  expect(history.compareDocumentPosition(screen.getByText('Без резолюции')) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  expect(screen.queryByText('Быстрая регистрация')).toBeNull();
  expect(screen.queryByLabelText('Поиск по номеру или содержанию')).toBeNull();
  expect(screen.queryByText('Актуальные сроки')).toBeNull();
  expect(screen.queryByRole('group', { name: 'Режим рабочего стола' })).toBeNull();
  fireEvent.click(screen.getByText('Только мои'));
  expect(api.Registrations).toHaveBeenCalledWith(expect.objectContaining({ pending: true, mineOnly: true }));
  expect(api.List).not.toHaveBeenCalled();
});

test('registration pagination respects the server limit and allows returning after a failed page load', async () => {
  const firstPage = { items: [{ id: 'doc-1', number: 'ВХ-1', kind: 'incoming_letter' }], total: 50_001, today: 1 };
  api.Registrations.mockImplementation(async ({ page }) => {
    if (page === 1) return firstPage;
    throw new Error('Ошибка загрузки');
  });
  renderWithApp(<RegistrationDeskTable pending refreshVersion={0} today="2026-12-10" onOpen={vi.fn()} />);
  expect(await screen.findByText('Всего · 50001')).toBeInTheDocument();
  expect(screen.queryByTitle('10001')).toBeNull();
  fireEvent.click(screen.getByText('10000'));
  await screen.findByText('Повторить');
  expect(screen.queryByText('ВХ-1')).toBeNull();
  fireEvent.click(screen.getByText('1'));
  expect(await screen.findByText('ВХ-1')).toBeInTheDocument();
});

test('registration desk ignores control events and batches document and link updates', async () => {
  vi.useFakeTimers();
  api.canExecute = api.canControl = false;
  api.Registrations.mockClear().mockResolvedValue({ items: [], total: 0, today: 0 });
  const changed = (resource: string) => api.listeners.forEach(listener => listener({ topic: 'document-changed', resource }));
  try {
    await act(async () => { renderWithApp(<DeadlineDashboardPage onOpenControls={vi.fn()} onOpenRegister={vi.fn()} />); });
    expect(api.Registrations).toHaveBeenCalledTimes(2);
    await act(async () => { changed('controls'); vi.advanceTimersByTime(100); });
    expect(api.Registrations).toHaveBeenCalledTimes(2);
    await act(async () => { changed('document'); });
    await act(async () => { changed('links'); vi.advanceTimersByTime(100); });
    expect(api.Registrations).toHaveBeenCalledTimes(4);
    await act(async () => { api.listeners.forEach(listener => listener({ topic: 'access-changed' })); });
    expect(api.Registrations).toHaveBeenCalledTimes(6);
  } finally { vi.useRealTimers(); }
});

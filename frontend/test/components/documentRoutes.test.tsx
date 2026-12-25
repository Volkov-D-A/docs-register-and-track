import React from 'react';
import { ConfigProvider } from 'antd';
import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import AppRouter from '../../src/components/AppRouter';
import { useCurrentAccessSummary } from '../../src/hooks/useCurrentAccessSummary';
import { resetCurrentAccessSummaryCache } from '../../src/store/accessSummaryCache';
import { useAuthStore } from '../../src/store/useAuthStore';
import { installWailsMock, renderWithApp } from '../componentTestUtils';

vi.mock('../../src/pages/DeadlineDashboardPage', () => ({ default: () => <div>Рабочий стол</div> }));

const previous = useAuthStore.getState();
afterEach(() => {
  useAuthStore.setState(previous);
  resetCurrentAccessSummaryCache();
});

function Route({ page }: { page: string }) {
  const access = useCurrentAccessSummary();
  return <AppRouter currentPage={page} fallbackPage="dashboard" accessReady={access.ready}
    canAccessPage={access.canAccessPage} deadlineNavigation={null} onOpenControls={vi.fn()} onOpenRegister={vi.fn()} />;
}

const routes = [
  ['incoming', 'incoming_letter'],
  ['outgoing', 'outgoing_letter'],
  ['appeals', 'citizen_appeal'],
  ['orders', 'administrative_order'],
];

function start(page: string, code: string, allowed: boolean, register: boolean, save = vi.fn(), participant = false) {
  resetCurrentAccessSummaryCache();
  useAuthStore.setState({ isAuthenticated: true, sessionRevision: 11, user: { ...previous.user!, id: 'reader' } });
  const list = vi.fn().mockResolvedValue({ items: [] });
  installWailsMock({
    DocumentKindService: { GetCurrentAccessSummary: vi.fn().mockResolvedValue({
      isDocumentParticipant: participant, sections: { dashboard: true, [page]: allowed }, systemPermissions: [],
      documentKinds: [{ code, availableActions: register ? ['register'] : page === 'controls' && !participant ? ['control_deadlines'] : [] }],
    }) },
    NomenclatureService: { GetActiveForKind: vi.fn().mockResolvedValue([{ id: 'nom', name: 'Приказы организации' }]) },
    DocumentRegistrationService: { Register: save },
    DocumentQueryService: { GetList: list },
    DeadlineControlService: { List: list, ListExecutors: vi.fn().mockResolvedValue([]) },
  });
  renderWithApp(<ConfigProvider theme={{ token: { motion: false } }}><Route page={page} /></ConfigProvider>);
  return list;
}

test.each([...routes, ['controls', '']])('denied section %s falls back before reading documents', async (page, kind) => {
  const list = start(page, kind, false, false);
  expect(await screen.findByText('Рабочий стол')).toBeInTheDocument();
  expect(list).not.toHaveBeenCalled();
});

test.each(routes)('reader can search %s without registering a document', async (page, kind) => {
  const list = start(page, kind, true, false);
  const input = await screen.findByPlaceholderText(/Поиск по номеру/, {}, { timeout: 20000 });
  expect(screen.queryByRole('button', { name: /Зарегистрировать/ })).not.toBeInTheDocument();
  await waitFor(() => expect(list).toHaveBeenCalledWith(kind, expect.objectContaining({ cursor: '' })));
  fireEvent.change(input, { target: { value: 'Проверка' } });
  fireEvent.keyDown(input, { key: 'Enter', code: 'Enter', keyCode: 13 });
  await waitFor(() => expect(list).toHaveBeenLastCalledWith(kind, expect.objectContaining({ search: 'Проверка', cursor: '' })));
});

test.each([true, false])('controls route chooses the permitted queue for participant=%s', async (participant) => {
  const list = start('controls', 'incoming_letter', true, false, undefined, participant);
  await screen.findByRole('heading', { name: 'Контроль сроков' }, { timeout: 10000 });
  await waitFor(() => expect(list).toHaveBeenCalledWith(expect.objectContaining({ mineOnly: participant, manageOnly: !participant })));
  fireEvent.click(screen.getByRole('button', { name: 'Просроченные' }));
  await waitFor(() => expect(list).toHaveBeenLastCalledWith(expect.objectContaining({ overdueOnly: true, mineOnly: participant, manageOnly: !participant })));
});

test('order registration keeps the form and command key on failure and refreshes the list on retry', async () => {
  const save = vi.fn().mockRejectedValueOnce({ code: 'VALIDATION_ERROR', message: 'Отказ регистрации' }).mockResolvedValueOnce({});
  const list = start('orders', 'administrative_order', true, true, save);
  fireEvent.click(await screen.findByRole('button', { name: /Зарегистрировать/ }, { timeout: 10000 }));
  const dialog = within(await screen.findByRole('dialog'));
  fireEvent.mouseDown(dialog.getByLabelText('Дело'));
  fireEvent.click(await screen.findByText('Приказы организации'));
  fireEvent.change(dialog.getByLabelText('Контроль за выполнением'), { target: { value: 'Секретарь' } });
  const title = dialog.getByLabelText('Заголовок');
  fireEvent.change(title, { target: { value: 'Проверка приказа' } });
  const submit = dialog.getByRole('button', { name: 'Зарегистрировать' });
  fireEvent.click(submit);
  expect(await screen.findByText(/Отказ регистрации/)).toBeInTheDocument();
  expect(title).toHaveValue('Проверка приказа');
  expect(save).toHaveBeenCalledWith('administrative_order', expect.objectContaining({
    title: 'Проверка приказа', nomenclatureId: 'nom', idempotencyKey: expect.any(String),
  }));
  list.mockClear();
  fireEvent.click(submit);
  expect(await screen.findByText('Приказ зарегистрирован')).toBeInTheDocument();
  expect(save).toHaveBeenCalledTimes(2);
  expect(save.mock.calls[1]).toEqual(save.mock.calls[0]);
  expect(list).toHaveBeenCalledTimes(1);
  await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
});

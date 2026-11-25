import React from 'react';
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, test, vi } from 'vitest';
import MigrationsTab from '../../src/features/settings/MigrationsTab';
import OutboxTab from '../../src/features/settings/OutboxTab';
import { installWailsMock, renderWithApp } from '../componentTestUtils';

describe('critical administration tabs', () => {
  test('migration execution requires confirmation and refreshes status', async () => {
    const getStatus = vi.fn()
      .mockResolvedValueOnce({ currentVersion: 10, availableCount: 11, latestAvailableVersion: 11, upToDate: false, schemaTooNew: false, dirty: false })
      .mockResolvedValueOnce({ currentVersion: 11, availableCount: 11, latestAvailableVersion: 11, upToDate: true, schemaTooNew: false, dirty: false });
    const runMigrations = vi.fn().mockResolvedValue(undefined);
    installWailsMock({ SettingsService: { GetMigrationStatus: getStatus, RunMigrations: runMigrations } });
    const user = userEvent.setup();
    renderWithApp(<MigrationsTab />);

    expect(await screen.findByText('Требуется обновление')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /Применить миграции/ }));
    expect(runMigrations).not.toHaveBeenCalled();
    await user.type(await screen.findByLabelText('Пароль администратора'), 'Passw0rd!');
    await user.click(await screen.findByRole('button', { name: 'Применить миграции' }));

    await waitFor(() => expect(runMigrations).toHaveBeenCalledWith('Passw0rd!'));
    await waitFor(() => expect(getStatus).toHaveBeenCalledTimes(2));
    expect(await screen.findByText('Актуальна')).toBeInTheDocument();
  });

  test.each([true, false])('outbox reloads after requeue only on success (%s)', async (success) => {
    const eventID = '123e4567-e89b-12d3-a456-426614174000';
    const getStats = vi.fn()
      .mockResolvedValueOnce({ Pending: 0, Processing: 0, Failed: 1, Processed: 5 })
      .mockResolvedValueOnce({ Pending: 1, Processing: 0, Failed: 0, Processed: 5 });
    const getFailed = vi.fn().mockResolvedValueOnce([{
      id: eventID,
      eventType: 'admin_audit',
      attempts: 10,
      lastError: 'database unavailable',
      failedAt: '2026-08-05T11:00:00Z',
    }]).mockResolvedValueOnce([]);
    const requeue = success
      ? vi.fn().mockResolvedValue(undefined)
      : vi.fn().mockRejectedValue({ code: 'VALIDATION_ERROR', message: 'Повтор отклонён' });
    installWailsMock({ OutboxAdminService: { GetStats: getStats, GetFailed: getFailed, Requeue: requeue } });
    const user = userEvent.setup();
    renderWithApp(<OutboxTab />);
    const failedCount = () => screen.getByText('Не обработаны').closest('.ant-statistic');

    expect(await screen.findByText('database unavailable')).toBeInTheDocument();
    expect(failedCount()).toHaveTextContent('Не обработаны1');
    await user.click(screen.getByRole('button', { name: /Повторить/ }));
    const confirmations = await screen.findAllByRole('button', { name: /Повторить/ });
    await user.click(confirmations.at(-1)!);

    expect(requeue).toHaveBeenCalledExactlyOnceWith(eventID);
    if (success) {
      expect(await screen.findByText('Терминально не обработанных задач нет')).toBeInTheDocument();
      expect(screen.queryByText('database unavailable')).not.toBeInTheDocument();
      expect(failedCount()).toHaveTextContent('Не обработаны0');
    } else {
      expect(await screen.findByText(/Повтор отклонён/)).toBeInTheDocument();
      expect(screen.getByText('database unavailable')).toBeInTheDocument();
      expect(failedCount()).toHaveTextContent('Не обработаны1');
      expect(getFailed).toHaveBeenCalledTimes(1);
    }
  });
});

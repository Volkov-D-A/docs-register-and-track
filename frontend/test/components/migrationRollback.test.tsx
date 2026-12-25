import React from 'react';
import { fireEvent, screen } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import MigrationsTab from '../../src/features/settings/MigrationsTab';
import { installWailsMock, renderWithApp } from '../componentTestUtils';

test('initial migration rollback warns of complete data loss before confirmation', async () => {
  const rollback = vi.fn();
  installWailsMock({ SettingsService: {
    GetMigrationStatus: vi.fn().mockResolvedValue({ currentVersion: 1, latestAvailableVersion: 1, availableCount: 1, upToDate: true }),
    RollbackMigration: rollback,
  } });
  renderWithApp(<MigrationsTab />);
  await screen.findByText('Актуальна');
  fireEvent.click(screen.getByRole('button', { name: /Откатить последнюю миграцию/ }));
  expect(await screen.findByText(/удалит все таблицы приложения/)).toHaveTextContent('документы и учётные записи');
  expect(rollback).not.toHaveBeenCalled();
});

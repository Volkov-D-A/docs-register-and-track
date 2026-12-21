import { act, fireEvent, render, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import TechnicalLogsTab from '../../src/features/settings/TechnicalLogsTab';
import { QueryLogs } from '../../wailsjs/go/services/SettingsService';

vi.mock('../../wailsjs/go/services/SettingsService', () => ({ QueryLogs: vi.fn(), ExportLogs: vi.fn() }));

it('останавливает автообновление после ошибки без повторного запроса', async () => {
  vi.useFakeTimers();
  vi.mocked(QueryLogs).mockResolvedValueOnce([]).mockRejectedValue(new Error('offline'));
  await act(async () => { render(<TechnicalLogsTab />); });
  const toggle = screen.getByLabelText('Автообновление');
  fireEvent.click(toggle);
  await act(async () => { await vi.advanceTimersByTimeAsync(15000); });
  expect(toggle).toHaveAttribute('aria-checked', 'false');
  await act(async () => { await vi.advanceTimersByTimeAsync(30000); });
  expect(QueryLogs).toHaveBeenCalledTimes(2);
});

import React from 'react';
import { act, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, test, vi } from 'vitest';
import SystemBootstrapGate from '../../src/components/SystemBootstrapGate';
import type { dto } from '../../wailsjs/go/models';
import { deferred, installWailsMock, renderWithApp } from '../componentTestUtils';

describe('SystemBootstrapGate', () => {
  test('shows the application only after a successful check', async () => {
    const pending = deferred<dto.BootstrapStatus>();
    const check = vi.fn().mockReturnValue(pending.promise);
    installWailsMock({ SystemService: { GetBootstrapStatus: check } });

    renderWithApp(<SystemBootstrapGate><div>Форма входа</div></SystemBootstrapGate>);

    expect(check).toHaveBeenCalled();
    expect(screen.getByText('Проверка сервера…')).toBeInTheDocument();
    expect(screen.queryByText('Форма входа')).not.toBeInTheDocument();

    await act(async () => {
      pending.resolve({ state: 'ready', code: 'ready', message: 'Готов' });
    });
    expect(await screen.findByText('Форма входа')).toBeInTheDocument();
    expect(screen.queryByText('Проверка сервера…')).not.toBeInTheDocument();
  });

  test('shows retry during maintenance without pending migrations', async () => {
    installWailsMock({
      SystemService: {
        GetBootstrapStatus: vi.fn().mockResolvedValue({ state: 'maintenance', code: 'maintenance', message: 'Обслуживание' }),
      },
    });

    renderWithApp(<SystemBootstrapGate><div>Форма входа</div></SystemBootstrapGate>);

    expect(await screen.findByText('Обслуживание')).toBeInTheDocument();
    expect(screen.queryByText('Форма входа')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Применить миграции' })).not.toBeInTheDocument();
  });

  test('applies pending migrations before login and checks readiness again', async () => {
    const check = vi.fn().mockResolvedValueOnce({
      state: 'maintenance', system: { schema: { currentVersion: 2, requiredVersion: 3, dirty: false } },
    }).mockResolvedValueOnce({ state: 'ready' });
    const apply = vi.fn().mockRejectedValueOnce({ code: 'INVALID_CREDENTIALS' }).mockResolvedValueOnce(undefined);
    installWailsMock({ SystemService: { GetBootstrapStatus: check }, SettingsService: { ApplyMigrations: apply } });
    const user = userEvent.setup();
    renderWithApp(<SystemBootstrapGate><div>Форма входа</div></SystemBootstrapGate>);

    await user.type(await screen.findByLabelText('Логин администратора'), 'operator');
    const password = screen.getByLabelText('Пароль администратора');
    await user.type(password, 'wrong');
    await user.click(screen.getByRole('button', { name: 'Применить миграции' }));
    expect(await screen.findByText(/Неверный логин или пароль/)).toBeInTheDocument();
    expect(screen.queryByText('Форма входа')).not.toBeInTheDocument();
    await user.clear(password);
    await user.type(password, 'correct');
    await user.click(screen.getByRole('button', { name: 'Применить миграции' }));
    expect(apply).toHaveBeenLastCalledWith('operator', 'correct');
    expect(await screen.findByText('Форма входа')).toBeInTheDocument();
  });

  test('blocks an incompatible client and supports retry', async () => {
    const check = vi.fn()
      .mockResolvedValueOnce({ state: 'client_too_old', code: 'client_too_old', message: 'Обновите приложение' })
      .mockResolvedValueOnce({ state: 'ready', code: 'ready', message: 'Готов' });
    installWailsMock({ SystemService: { GetBootstrapStatus: check } });
    const user = userEvent.setup();

    renderWithApp(<SystemBootstrapGate><div>Форма входа</div></SystemBootstrapGate>);

    expect(await screen.findByText('Обновите приложение')).toBeInTheDocument();
    expect(screen.queryByText('Форма входа')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Повторить проверку' }));
    expect(await screen.findByText('Форма входа')).toBeInTheDocument();
    expect(check).toHaveBeenCalledTimes(2);
  });
});

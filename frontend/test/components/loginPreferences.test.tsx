import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, test, vi } from 'vitest';
import LoginPage from '../../src/pages/LoginPage';
import { useAuthStore } from '../../src/store/useAuthStore';
import { deferred, installWailsMock, renderWithApp } from '../componentTestUtils';

test('restores a saved login, focuses the password, and forgets the OS credential on request', async () => {
    localStorage.setItem('docflow.lastLogin', 'ivan');
    const forget = vi.fn().mockResolvedValue(undefined);
    const save = vi.fn();
    const login = vi.fn().mockResolvedValue(true);
    useAuthStore.setState({ login });
    installWailsMock({
        AuthService: { NeedsInitialSetup: vi.fn().mockResolvedValue(false) },
        CredentialService: { Read: vi.fn().mockResolvedValue('saved-secret'), Forget: forget, Save: save },
    });
    const user = userEvent.setup();
    renderWithApp(<LoginPage />);
    expect(await screen.findByDisplayValue('ivan')).toBeInTheDocument();
    const password = await screen.findByDisplayValue('saved-secret');
    expect(password).toHaveFocus();
    const remember = screen.getByRole('checkbox', { name: 'Запомнить пароль' });
    expect(remember).toBeChecked();
    await user.click(remember);
    expect(forget).toHaveBeenCalledWith('ivan');
    await user.click(screen.getByRole('button', { name: 'Войти' }));
    await waitFor(() => expect(login).toHaveBeenCalledWith('ivan', 'saved-secret'));
    expect(save).not.toHaveBeenCalled();
    localStorage.removeItem('docflow.lastLogin');
});

test('saves the password only after successful login and keeps only the login in local storage', async () => {
    localStorage.removeItem('docflow.lastLogin');
    const pending = deferred<boolean>();
    const login = vi.fn().mockReturnValue(pending.promise);
    const save = vi.fn().mockResolvedValue(undefined);
    useAuthStore.setState({ login });
    installWailsMock({
        AuthService: { NeedsInitialSetup: vi.fn().mockResolvedValue(false) },
        CredentialService: { Save: save },
    });
    const user = userEvent.setup();
    renderWithApp(<LoginPage />);
    const name = await screen.findByPlaceholderText('Логин');
    expect(name).toHaveFocus();
    await user.type(name, 'anna');
    await user.type(screen.getByPlaceholderText('Пароль'), 'test-secret');
    await user.click(screen.getByRole('checkbox', { name: 'Запомнить пароль' }));
    await user.click(screen.getByRole('button', { name: 'Войти' }));
    await waitFor(() => expect(login).toHaveBeenCalledWith('anna', 'test-secret'));
    expect(save).not.toHaveBeenCalled();
    pending.resolve(true);
    await waitFor(() => expect(save).toHaveBeenCalledWith('anna', 'test-secret'));
    expect(localStorage.getItem('docflow.lastLogin')).toBe('anna');
    expect(Object.values(localStorage)).not.toContain('test-secret');
    localStorage.removeItem('docflow.lastLogin');
});

test('replaces a remembered temporary password after a required password change', async () => {
    localStorage.setItem('docflow.lastLogin', 'ivan');
    const login = vi.fn().mockRejectedValueOnce(JSON.stringify({ code: 'PASSWORD_CHANGE_REQUIRED', status: 403 }))
        .mockResolvedValueOnce(true);
    const changeRequiredPassword = vi.fn().mockResolvedValue(undefined);
    useAuthStore.setState({ login, changeRequiredPassword });
    const save = vi.fn().mockResolvedValue(undefined);
    installWailsMock({
        AuthService: { NeedsInitialSetup: vi.fn().mockResolvedValue(false) },
        CredentialService: { Read: vi.fn().mockResolvedValue('Temporary123!'), Save: save },
    });
    const user = userEvent.setup();
    renderWithApp(<LoginPage />);
    await screen.findByDisplayValue('Temporary123!');
    await user.click(screen.getByRole('button', { name: 'Войти' }));
    await user.type(await screen.findByLabelText('Новый пароль'), 'Replacement123!');
    expect(save).not.toHaveBeenCalled();
    await user.type(screen.getByLabelText('Подтверждение пароля'), 'Replacement123!');
    await user.click(screen.getByRole('button', { name: 'Сменить пароль' }));
    await waitFor(() => expect(save).toHaveBeenCalledWith('ivan', 'Replacement123!'));
    expect(changeRequiredPassword).toHaveBeenCalledWith('ivan', 'Temporary123!', 'Replacement123!');
    expect(login).toHaveBeenLastCalledWith('ivan', 'Replacement123!');
    expect(save).toHaveBeenCalledTimes(1);
    localStorage.removeItem('docflow.lastLogin');
});

test('a rejected login leaves the stored password intact', async () => {
    localStorage.setItem('docflow.lastLogin', 'ivan');
    useAuthStore.setState(useAuthStore.getInitialState(), true);
    const save = vi.fn();
    const login = vi.fn().mockRejectedValue(JSON.stringify({ code: 'INVALID_CREDENTIALS', status: 401 }));
    installWailsMock({
        AuthService: { NeedsInitialSetup: vi.fn().mockResolvedValue(false), Login: login },
        CredentialService: { Read: vi.fn().mockResolvedValue('saved-secret'), Save: save },
    });
    const user = userEvent.setup();
    renderWithApp(<LoginPage />);
    const password = await screen.findByDisplayValue('saved-secret');
    await user.clear(password);
    await user.type(password, 'typo');
    await user.click(screen.getByRole('button', { name: 'Войти' }));
    expect(await screen.findByText(/Неверный логин или пароль/)).toBeInTheDocument();
    expect(login).toHaveBeenCalledWith('ivan', 'typo');
    expect(save).not.toHaveBeenCalled();
    localStorage.removeItem('docflow.lastLogin');
});

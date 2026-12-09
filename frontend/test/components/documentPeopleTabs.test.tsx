import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, test, vi } from 'vitest';
import ReferencesPage from '../../src/pages/ReferencesPage';
import { installWailsMock, renderWithApp } from '../componentTestUtils';

test.each([
    ['Авторы резолюций', 'authors'],
    ['Внешние подписанты и адресаты', 'contacts'],
])('opens and edits a record through the %s tab', async (title, directory) => {
    const person = { id: 'person-1', name: 'Иванов', organization: 'Организация' };
    const list = vi.fn().mockImplementation(async () => [{ ...person }]);
    const save = vi.fn().mockImplementation(async (_, __, name: string) => { person.name = name; });
    installWailsMock({
        ReferenceService: { GetOrganizations: vi.fn().mockResolvedValue([]) },
        DocumentPeopleService: { List: list, Save: save },
    });
    const user = userEvent.setup();
    renderWithApp(<ReferencesPage />);
    await user.click(screen.getByRole('tab', { name: title }));
    expect(await screen.findByText('Иванов')).toBeInTheDocument();
    expect(list).toHaveBeenCalledWith(directory, '');
    await user.click(screen.getByRole('button', { name: 'Изменить имя' }));
    const dialog = within(screen.getByRole('dialog'));
    const input = dialog.getByLabelText('ФИО');
    await user.clear(input);
    await user.type(input, 'Петров');
    await user.click(dialog.getByRole('button', { name: /ok|ок/i }));
    expect(await screen.findByText('Петров')).toBeInTheDocument();
    expect(save).toHaveBeenCalledWith(directory, person.id, 'Петров');
});

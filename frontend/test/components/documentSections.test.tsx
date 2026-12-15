import { expect, test, vi } from 'vitest';
import { fireEvent, screen, waitFor } from '@testing-library/react';
import DocumentSectionsTab from '../../src/features/settings/DocumentSectionsTab';
import { installWailsMock, renderWithApp } from '../componentTestUtils';

test('section rebuild preserves explicit selection and displays server progress', async () => {
    const job = { id: 'my-job', total: 1, done: 0, failed: 0 };
    const rebuild = vi.fn().mockResolvedValue(job);
    const list = vi.fn().mockImplementation(async () => ({
        items: [{ userId: 'reader', name: 'Иванов', counts: { incoming_letter: 34 }, direct: ['outgoing_letter'], lastFull: '2026-01-01' }],
        total: 1, jobs: rebuild.mock.calls.length ? [job] : [],
    }));
    installWailsMock({
        DocumentKindService: { ListDocumentSections: list, RebuildDocumentSections: rebuild },
        DepartmentService: { GetAllDepartments: async () => [] },
    });
    renderWithApp(<DocumentSectionsTab />);
    expect(await screen.findByText('Иванов')).toBeInTheDocument();
    expect(screen.getByText('34')).toBeInTheDocument();
    expect(screen.getByText('Право')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Пересчитать выбранных/ })).toBeDisabled();
    fireEvent.click(screen.getAllByRole('checkbox')[1]);
    fireEvent.click(screen.getByRole('button', { name: /Пересчитать выбранных/ }));
    await waitFor(() => expect(rebuild).toHaveBeenCalledWith(expect.objectContaining({ userIds: ['reader'] })));
    expect(await screen.findByText(/готово 0 из 1/)).toBeInTheDocument();
});

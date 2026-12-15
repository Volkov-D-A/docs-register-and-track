import { expect, test, vi } from 'vitest';
import { act, fireEvent, screen, waitFor } from '@testing-library/react';
import DocumentSectionsTab from '../../src/features/settings/DocumentSectionsTab';
import { installWailsMock, renderWithApp } from '../componentTestUtils';

test('section rebuild preserves explicit selection and displays server progress', async () => {
    const job = { id: 'my-job', total: 2, done: 0, failed: 0 };
    const rebuild = vi.fn().mockResolvedValue(job);
    const list = vi.fn().mockImplementation(async (_search, _department, page) => ({
        items: page === 2 ? [{ userId: 'other', name: 'Петров', counts: {}, direct: [] }] : [{ userId: 'reader', name: 'Иванов', counts: { incoming_letter: 34 }, direct: ['outgoing_letter'], lastFull: '2026-01-01' }],
        total: 26, jobs: rebuild.mock.calls.length ? [job] : [],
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
    fireEvent.click(screen.getByText('2'));
    expect(await screen.findByText('Петров')).toBeInTheDocument();
    fireEvent.click(screen.getAllByRole('checkbox')[1]);
    fireEvent.click(screen.getByRole('button', { name: /Пересчитать выбранных/ }));
    await waitFor(() => expect(rebuild).toHaveBeenCalledWith(expect.objectContaining({ userIds: ['reader', 'other'] })));
    expect(await screen.findByText(/готово 0 из 2/)).toBeInTheDocument();
});

test('section polling recovers from a transient failure and stops on unmount', async () => {
    vi.useFakeTimers();
    try {
        const list = vi.fn().mockRejectedValueOnce(new Error('offline'))
            .mockResolvedValue({ items: [], jobs: [], total: 0 });
        installWailsMock({
            DocumentKindService: { ListDocumentSections: list },
            DepartmentService: { GetAllDepartments: async () => [] },
        });
        const view = renderWithApp(<DocumentSectionsTab />);
        await act(async () => { await vi.advanceTimersByTimeAsync(0); });
        expect(screen.getByRole('alert')).toBeInTheDocument();
        await act(async () => { await vi.advanceTimersByTimeAsync(2500); });
        expect(list).toHaveBeenCalledTimes(2);
        expect(screen.queryByRole('alert')).toBeNull();
        view.unmount();
        await vi.advanceTimersByTimeAsync(30000);
        expect(list).toHaveBeenCalledTimes(2);
    } finally {
        vi.useRealTimers();
    }
});

test('search clears selection and rebuilding everyone confirms the unfiltered total', async () => {
    const rebuild = vi.fn().mockResolvedValue({ total: 14 });
    const list = vi.fn(async (search: string) => ({
        items: [{ userId: 'reader', name: 'Иванов', counts: {}, direct: [] }],
        total: search ? 1 : 14, jobs: [],
    }));
    installWailsMock({
        DocumentKindService: { ListDocumentSections: list, RebuildDocumentSections: rebuild },
        DepartmentService: { GetAllDepartments: async () => [] },
    });
    renderWithApp(<DocumentSectionsTab />);
    await screen.findByText('Иванов');
    fireEvent.click(screen.getAllByRole('checkbox')[1]);
    const selected = screen.getByRole('button', { name: /Пересчитать выбранных/ });
    expect(selected).toBeEnabled();
    const search = screen.getByPlaceholderText('Поиск по ФИО');
    fireEvent.change(search, { target: { value: 'Иванов' } });
    fireEvent.keyDown(search, { key: 'Enter', keyCode: 13 });
    await waitFor(() => expect(selected).toBeDisabled());
    expect(list).toHaveBeenLastCalledWith('Иванов', '', 1);
    fireEvent.click(screen.getByRole('button', { name: 'Пересчитать всех' }));
    expect(await screen.findByText(/на момент запроса — 14/)).toBeInTheDocument();
    expect(rebuild).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Пересчитать' }));
    await waitFor(() => expect(rebuild).toHaveBeenCalledWith(expect.objectContaining({ all: true })));
});

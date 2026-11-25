import { act, screen } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import JournalList from '../../src/components/JournalList';
import { deferred, installWailsMock, renderWithApp } from '../componentTestUtils';

const events = vi.hoisted(() => ({ refresh: () => {} }));
vi.mock('../../src/events/serverEvents', () => ({
    onServerEvent: (listener: (event: { topic: string }) => void) => {
        events.refresh = () => listener({ topic: 'resync' });
        return () => { events.refresh = () => {}; };
    },
}));

const entries = (details: string) => [{ id: details, action: 'UPDATE', details, createdAt: '2026-11-20' }];

test('only the newest journal request updates the entries and loading indicator', async () => {
    const first = deferred<ReturnType<typeof entries>>();
    const second = deferred<ReturnType<typeof entries>>();
    const third = deferred<ReturnType<typeof entries>>();
    const fourth = deferred<ReturnType<typeof entries>>();
    const load = vi.fn().mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise)
        .mockReturnValueOnce(third.promise).mockReturnValueOnce(fourth.promise);
    installWailsMock({ JournalService: { GetByDocumentID: load } });

    vi.useFakeTimers();
    try {
        await act(async () => { renderWithApp(<JournalList documentId="doc" />); });
        const refresh = async () => {
            await act(async () => {
                events.refresh();
                await vi.advanceTimersByTimeAsync(100);
                await vi.dynamicImportSettled();
            });
        };

        await refresh();
        expect(load).toHaveBeenCalledTimes(2);
        await act(async () => second.resolve(entries('Новейшая запись')));
        await act(async () => first.resolve(entries('Запоздалая запись')));
        expect(screen.getByText('Новейшая запись')).toBeInTheDocument();
        expect(screen.queryByText('Запоздалая запись')).not.toBeInTheDocument();

        await refresh();
        await refresh();
        expect(load).toHaveBeenCalledTimes(4);
        await act(async () => third.resolve(entries('Устаревшая запись')));
        expect(screen.getByLabelText('Загрузка журнала')).toBeInTheDocument();
        await act(async () => fourth.reject(new Error('reload failed')));
        expect(screen.queryByLabelText('Загрузка журнала')).not.toBeInTheDocument();
        expect(screen.queryByText('Новейшая запись')).not.toBeInTheDocument();
        expect(screen.queryByText('Устаревшая запись')).not.toBeInTheDocument();
    } finally {
        vi.useRealTimers();
    }
});

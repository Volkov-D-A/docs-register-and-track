import { act, renderHook, screen } from '@testing-library/react';
import { afterEach, expect, test, vi } from 'vitest';
import { useOrganizationDay } from '../../src/hooks/useOrganizationDay';
import { useNomenclaturesForKind } from '../../src/hooks/useNomenclaturesForKind';
import NomenclatureTab from '../../src/features/settings/NomenclatureTab';
import { deferred, installWailsMock, renderWithApp } from '../componentTestUtils';

afterEach(() => vi.useRealTimers());
test('organization day changes at midnight in Yekaterinburg, without a minute interval', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-10-19T18:58:00Z'));
    const { result, unmount } = renderHook(() => useOrganizationDay());
    expect(result.current).toBe('2026-10-19');
    expect(vi.getTimerCount()).toBe(1);
    act(() => vi.advanceTimersByTime(60_000));
    expect(result.current).toBe('2026-10-19');
    act(() => vi.advanceTimersByTime(60_000));
    expect(result.current).toBe('2026-10-20');
    expect(vi.getTimerCount()).toBe(1);
    unmount();
    expect(vi.getTimerCount()).toBe(0);
});
test('resume catches up after sleep and reschedules the next midnight', () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-12-31T12:00:00Z'));
    const { result, unmount } = renderHook(() => useOrganizationDay());
    vi.setSystemTime(new Date('2027-01-02T05:00:00Z'));
    act(() => window.dispatchEvent(new Event('focus')));
    expect(result.current).toBe('2027-01-02');
    expect(vi.getTimerCount()).toBe(1);
    act(() => vi.advanceTimersByTime(14 * 60 * 60 * 1000));
    expect(result.current).toBe('2027-01-03');
    unmount();
});

test('settings and registration refresh nomenclature at the organization New Year', async () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date('2026-12-31T18:59:59Z'));
    const previousYear = deferred<{ id: string; name: string }[]>();
    const getAll = vi.fn().mockReturnValueOnce(previousYear.promise).mockResolvedValue([{ id: 'new', name: 'Дело нового года', kindCodes: ['incoming_letter'] }]);
    const getActive = vi.fn().mockResolvedValue([]);
    installWailsMock({ NomenclatureService: { GetAll: getAll, GetActiveForKind: getActive } });
    const settings = renderWithApp(<NomenclatureTab />);
    const registration = renderHook(() => useNomenclaturesForKind('incoming_letter'));
    try {
        await act(async () => { await vi.dynamicImportSettled(); });
        expect(getAll).toHaveBeenLastCalledWith(2026, '');
        expect(getActive).toHaveBeenCalledExactlyOnceWith('incoming_letter');

        await act(async () => { await vi.advanceTimersByTimeAsync(1000); });
        await act(async () => { await vi.dynamicImportSettled(); });
        expect(getAll).toHaveBeenLastCalledWith(2027, '');
        expect(getActive).toHaveBeenCalledTimes(2);
        expect(screen.getByText('Дело нового года')).toBeInTheDocument();
        await act(async () => previousYear.resolve([{ id: 'old', name: 'Прошлогоднее дело' }]));
        expect(screen.queryByText('Прошлогоднее дело')).not.toBeInTheDocument();
    } finally {
        registration.unmount();
        settings.unmount();
    }
});

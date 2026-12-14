import { act, renderHook } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { useSeason } from '../../src/hooks/useSeason';

afterEach(() => {
    vi.useRealTimers();
});

it.each([
    [2, 'winter', 'spring'],
    [5, 'spring', 'summer'],
    [8, 'summer', 'autumn'],
    [11, 'autumn', 'winter'],
] as const)('changes season at local midnight entering month index %i', (month, before, after) => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date(2028, month, 0, 23, 59, 59));
    const { result, unmount } = renderHook(useSeason);
    expect(result.current).toBe(before);
    act(() => vi.advanceTimersByTime(1000));
    expect(result.current).toBe(after);
    unmount();
});

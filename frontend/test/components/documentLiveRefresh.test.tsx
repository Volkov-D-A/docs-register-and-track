import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { act, fireEvent, waitFor, renderHook } from '@testing-library/react';
import { useDocumentListPage } from '../../src/hooks/useDocumentListPage';
import { useAuthStore } from '../../src/store/useAuthStore';
import { deferred, installWailsMock } from '../componentTestUtils';

const api = { documents: vi.fn() };
let previousSession: ReturnType<typeof useAuthStore.getState>;

beforeEach(() => {
    previousSession = useAuthStore.getState();
    useAuthStore.setState({ isAuthenticated: true, sessionRevision: 5 });
    api.documents.mockResolvedValue({ items: [], hasMore: false });
    installWailsMock({
        DocumentQueryService: { GetList: api.documents },
    });
});
afterEach(() => {
    useAuthStore.setState(previousSession);
    for (const mock of Object.values(api)) mock.mockReset();
});

test('register refreshes only its document kind and keeps the opened document', async () => {
    vi.useFakeTimers();
    try {
        const { result } = renderHook(() => useDocumentListPage({
            kindCode: 'incoming_letter', filters: {}, deps: [], buildFilter: () => ({}),
        }));
        await act(async () => {});
        expect(api.documents).toHaveBeenCalledTimes(1);
        act(() => result.current.openViewModal('doc-1'));
        act(() => fireEvent(window, new CustomEvent('server:event', { detail: {
            topic: 'document-changed', documentId: 'doc-2', documentKind: 'outgoing_letter', resource: 'document', revision: 5,
        } })));
        act(() => fireEvent(window, new CustomEvent('server:event', { detail: { topic: 'documents', revision: 5 } })));
        await act(async () => { vi.advanceTimersByTime(100); });
        expect(api.documents).toHaveBeenCalledTimes(1);
        act(() => fireEvent(window, new CustomEvent('server:event', { detail: {
            topic: 'document-changed', documentId: 'doc-3', documentKind: 'incoming_letter', resource: 'document', revision: 5,
        } })));
        await act(async () => { vi.advanceTimersByTime(100); });
        expect(api.documents).toHaveBeenCalledTimes(2);
        expect(result.current.viewModalOpen).toBe(true);
        expect(result.current.viewDocId).toBe('doc-1');
    } finally {
        vi.useRealTimers();
    }
});

test('register follows cursor history and resets it when page size changes', async () => {
    api.documents.mockResolvedValue({ items: [], hasMore: true, nextCursor: 'cursor-2' });
    const { result } = renderHook(() => useDocumentListPage({
        kindCode: 'incoming_letter', filters: {}, deps: [],
        buildFilter: ({ pageSize, search }) => ({ pageSize, search }),
    }));
    await waitFor(() => expect(result.current.hasMore).toBe(true));
    expect(api.documents.mock.calls[0]).toEqual(['incoming_letter', { pageSize: 10, search: '', cursor: '' }]);
    act(() => result.current.goToNextPage());
    await waitFor(() => expect(api.documents).toHaveBeenCalledTimes(2));
    expect(api.documents.mock.calls[1][1].cursor).toBe('cursor-2');
    expect(result.current.page).toBe(2);
    act(() => result.current.goToPreviousPage());
    await waitFor(() => expect(api.documents).toHaveBeenCalledTimes(3));
    expect(api.documents.mock.calls[2][1].cursor).toBe('');
    act(() => result.current.goToNextPage());
    await waitFor(() => expect(api.documents).toHaveBeenCalledTimes(4));
    act(() => result.current.setPageSize(20));
    await waitFor(() => expect(api.documents).toHaveBeenCalledTimes(5));
    expect(api.documents.mock.calls[4][1]).toEqual({ pageSize: 20, search: '', cursor: '' });
    expect(result.current.page).toBe(1);
    expect(result.current.canGoBack).toBe(false);
});

test('search from page two loads the first page of the new results', async () => {
    api.documents.mockResolvedValue({ items: [{ id: 'old' }], hasMore: true, nextCursor: 'old-cursor' });
    const { result } = renderHook(() => useDocumentListPage({
        kindCode: 'incoming_letter', filters: {}, deps: [], buildFilter: ({ search }) => ({ search }),
    }));
    await waitFor(() => expect(result.current.hasMore).toBe(true));
    act(() => result.current.goToNextPage());
    await waitFor(() => expect(api.documents).toHaveBeenLastCalledWith('incoming_letter', { search: '', cursor: 'old-cursor' }));
    api.documents.mockResolvedValue({ items: [{ id: 'matching' }], hasMore: false });
    act(() => result.current.setSearch('ответ'));
    await waitFor(() => expect(result.current.data).toEqual([{ id: 'matching' }]));
    expect(api.documents).toHaveBeenLastCalledWith('incoming_letter', { search: 'ответ', cursor: '' });
    expect(result.current.canGoBack).toBe(false);
    expect(result.current.page).toBe(1);
});

test('access invalidation clears the register and discards an old response', async () => {
    vi.useFakeTimers();
    try {
        api.documents.mockResolvedValue({ items: [{ id: 'previous' }], hasMore: false });
        const { result } = renderHook(() => useDocumentListPage({
            kindCode: 'incoming_letter', filters: {}, deps: [], buildFilter: () => ({}),
        }));
        await act(async () => {});
        expect(result.current.data).toEqual([{ id: 'previous' }]);
        const pending = deferred<{ items: { id: string }[] }>();
        api.documents.mockReturnValueOnce(pending.promise).mockRejectedValue(new Error('reload failed'));
        act(() => { void result.current.load(); });
        act(() => fireEvent(window, new CustomEvent('server:event', { detail: { topic: 'access-changed', revision: 5 } })));
        expect(result.current.data).toEqual([]);
        await act(async () => pending.resolve({ items: [{ id: 'stale' }] }));
        expect(result.current.data).toEqual([]);
        await act(async () => { vi.advanceTimersByTime(100); });
        expect(api.documents).toHaveBeenCalledTimes(3);
        expect(result.current.data).toEqual([]);
    } finally {
        vi.useRealTimers();
    }
});

test('disabling a register discards its pending response and closes its document', async () => {
    api.documents.mockResolvedValueOnce({ items: [{ id: 'previous' }] });
    const { result, rerender } = renderHook(({ enabled }) => useDocumentListPage({
        kindCode: 'incoming_letter', filters: {}, deps: [], buildFilter: () => ({}), enabled,
    }), { initialProps: { enabled: true } });
    await waitFor(() => expect(result.current.data).toEqual([{ id: 'previous' }]));

    const pending = deferred<{ items: { id: string }[] }>();
    api.documents.mockReturnValueOnce(pending.promise);
    act(() => {
        result.current.openViewModal('previous');
        void result.current.load();
    });

    rerender({ enabled: false });
    expect(result.current.data).toEqual([]);
    await act(async () => pending.resolve({ items: [{ id: 'stale' }] }));
    expect(result.current.data).toEqual([]);
    expect(result.current.viewModalOpen).toBe(false);
    expect(result.current.loading).toBe(false);
});

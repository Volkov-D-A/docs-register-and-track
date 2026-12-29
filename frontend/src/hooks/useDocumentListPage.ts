import { useEditNotices } from './useDocumentEdits';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { GetList } from '../../wailsjs/go/services/DocumentQueryService';
import { useAuthStore } from '../store/useAuthStore';
import { useLatestRequest } from './useLatestRequest';
import { useDocumentListRefresh } from './useDocumentRefresh';

type BuildFilter<TFilter> = (params: {
    search: string;
    pageSize: number;
    filters: TFilter;
}) => Record<string, unknown>;

type UseDocumentListPageOptions<TFilter> = {
    kindCode: string;
    filters: TFilter;
    buildFilter: BuildFilter<TFilter>;
    deps: readonly unknown[];
    enabled?: boolean;
    onError?: (error: unknown) => void;
};

export const useDocumentListPage = <TFilter,>({
    kindCode,
    filters,
    buildFilter,
    deps,
    enabled = true,
    onError,
}: UseDocumentListPageOptions<TFilter>) => {
    const isAuthenticated = useAuthStore((state) => state.isAuthenticated);
    const userId = useAuthStore((state) => state.user?.id ?? null);
    const [data, setData] = useState<any[]>([]);
    const [loading, setLoading] = useState(false);
    const [cursorHistory, setCursorHistory] = useState<string[]>(['']);
    const [cursorIndex, setCursorIndex] = useState(0);
    const [nextCursor, setNextCursor] = useState('');
    const [hasMore, setHasMore] = useState(false);
    const [pageSize, setPageSize] = useState(10);
    const [search, setSearch] = useState('');
    const [viewDocId, setViewDocId] = useState('');
    const [viewModalOpen, setViewModalOpen] = useState(false);
    const filtersRef = useRef(filters);
    const buildFilterRef = useRef(buildFilter);
    const onErrorRef = useRef(onError);
    const { run: runLatestRequest, invalidate: invalidateLatestRequest } = useLatestRequest();
    const depsKey = useMemo(() => JSON.stringify(deps), [deps]);
    const page = cursorIndex + 1;
    const cursor = cursorHistory[cursorIndex] || '';

    filtersRef.current = filters;
    buildFilterRef.current = buildFilter;
    onErrorRef.current = onError;

    const openViewModal = useCallback((documentId: string) => {
        setViewDocId(documentId);
        setViewModalOpen(true);
    }, []);

    const closeViewModal = useCallback(() => {
        setViewModalOpen(false);
    }, []);

    const invalidateAccess = useCallback(() => {
        invalidateLatestRequest();
        setData([]);
        setHasMore(false);
        setNextCursor('');
        setViewDocId('');
        setViewModalOpen(false);
    }, [invalidateLatestRequest]);

    const load = useCallback(async () => {
        if (!isAuthenticated || !enabled) {
            invalidateAccess();
            setLoading(false);
            return;
        }

        setLoading(true);
        await runLatestRequest(async () => GetList(kindCode, {
                ...buildFilterRef.current({
                    search,
                    pageSize,
                    filters: filtersRef.current,
                }),
                cursor,
            } as any), {
            onSuccess: (result) => {
                setData(result?.items || []);
                setHasMore(Boolean(result?.hasMore));
                setNextCursor(result?.nextCursor || '');
            },
            onError: (error) => onErrorRef.current?.(error),
            onSettled: () => setLoading(false),
        });
    }, [cursor, enabled, invalidateAccess, isAuthenticated, kindCode, pageSize, runLatestRequest, search]);

    useEffect(() => {
        void load();
    }, [depsKey, load, userId]);

    useEffect(() => {
        if (!isAuthenticated) {
            invalidateLatestRequest();
            setData([]);
            setCursorHistory(['']);
            setCursorIndex(0);
            setHasMore(false);
            setNextCursor('');
            setViewDocId('');
            setViewModalOpen(false);
            setSearch('');
            setLoading(false);
        }
    }, [invalidateLatestRequest, isAuthenticated]);

    useDocumentListRefresh(kindCode, load, enabled && isAuthenticated, invalidateAccess);

    const setPage = useCallback((nextPage: number) => {
        if (nextPage === 1) {
            setCursorHistory(['']);
            setCursorIndex(0);
            setHasMore(false);
            setNextCursor('');
        }
    }, []);

    const setDocumentPageSize = useCallback((nextPageSize: number) => {
        setPageSize(nextPageSize);
        setPage(1);
    }, [setPage]);

    const setDocumentSearch = useCallback((nextSearch: string) => {
        if (nextSearch === search) return;
        invalidateLatestRequest();
        setSearch(nextSearch);
        setPage(1);
    }, [invalidateLatestRequest, search, setPage]);

    const goToNextPage = useCallback(() => {
        if (!hasMore || !nextCursor) return;
        setCursorHistory((history) => [...history.slice(0, cursorIndex + 1), nextCursor]);
        setCursorIndex((index) => index + 1);
    }, [cursorIndex, hasMore, nextCursor]);

    const goToPreviousPage = useCallback(() => {
        if (cursorIndex > 0) setCursorIndex((index) => index - 1);
    }, [cursorIndex]);

    const ids = useMemo(() => data.map(item => item.id), [data]);
    const notices = useEditNotices(ids);
    const rows = useMemo(() => data.map(item => notices[item.id]
        ? { ...item, editNotice: notices[item.id] } : item), [data, notices]);
    return {
        data: rows,
        loading,
        page,
        pageSize,
        search,
        setPage,
        setPageSize: setDocumentPageSize,
        setSearch: setDocumentSearch,
        hasMore,
        canGoBack: cursorIndex > 0,
        goToNextPage,
        goToPreviousPage,
        load,
        viewDocId,
        viewModalOpen,
        openViewModal,
        closeViewModal,
    };
};

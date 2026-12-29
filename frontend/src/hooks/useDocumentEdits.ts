import { useCallback, useEffect, useRef, useState } from 'react';
import { App } from 'antd';
import { DocumentEdit } from '../../wailsjs/go/services/DocumentRegistrationService';
import { GetByID } from '../../wailsjs/go/services/DocumentQueryService';
import { onServerEvent } from '../events/serverEvents';
import { isDocumentResyncEvent } from '../events/documentEvents';
import { formatAppError, normalizeAppError } from '../utils/appError';

export function useEditNotices(ids: string[]) {
    const key = ids.join(',');
    const [notices, setNotices] = useState<Record<string, string>>({});
    useEffect(() => {
        if (!key) return;
        const documents = key.split(',');
        let request = 0;
        let retry = 1000;
        let last: Record<string, string> = {};
        let pending: ReturnType<typeof setTimeout> | undefined;
        let timer: ReturnType<typeof setTimeout>;
        const refresh = async () => {
            const current = ++request;
            clearTimeout(timer);
            try {
                const { locks } = await DocumentEdit({ action: 'status', ids: documents, token: '' });
                if (current !== request) return;
                const next: Record<string, string> = {};
                for (const lock of locks) {
                    const time = new Date(lock.startedAt).toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' });
                    next[lock.id] = `Документ редактирует ${lock.owner} с ${time}. Реквизиты доступны только для просмотра.`;
                }
                last = next;
                retry = 1000;
                setNotices(next);
                // Only occupied rows need a wake-up when a client disappears without releasing.
                if (locks.length) timer = setTimeout(refresh, Math.min(...locks.map(lock => lock.remainingMs)) + 100);
            } catch {
                if (current !== request) return;
                setNotices(Object.fromEntries(Object.entries(last).map(([id, notice]) =>
                    [id, notice + ' Статус может быть устаревшим.'])));
                timer = setTimeout(refresh, retry);
                retry = Math.min(retry * 2, 30_000);
            }
        };
        const stop = onServerEvent(event => {
            if (isDocumentResyncEvent(event) || (event.topic === 'document-changed' &&
                (event.resource === 'edit' || event.resource === 'document') && documents.includes(event.documentId || ''))) {
                if (isDocumentResyncEvent(event)) {
                    last = {};
                    setNotices({});
                }
                request++;
                clearTimeout(timer);
                pending ??= setTimeout(() => {
                    pending = undefined;
                    void refresh();
                }, 100);
            }
        });
        void refresh();
        return () => { request++; clearTimeout(timer); clearTimeout(pending); stop(); };
    }, [key]);
    return notices;
}

type Lease = { id: string; token: string; version: number };
const command = (lease: Lease, action: string) => DocumentEdit({ action, ids: [lease.id], token: lease.token });
const release = (lease: Lease) => { void command(lease, 'release').catch(() => undefined); };
const idleTime = 15 * 60_000;
const grace = 60_000;

export function useDocumentEditor(kindCode: string, prepare: (record: any) => void) {
    const { message } = App.useApp();
    const active = useRef<Lease | null>(null);
    const [editDoc, setEditDoc] = useState<any>(null);
    const [warning, setWarning] = useState('');
    const [lost, setLost] = useState(false);

    const closeEditModal = useCallback((saved = false) => {
        if (!saved && active.current) release(active.current);
        active.current = null;
        setEditDoc(null);
    }, []);

    useEffect(() => () => {
        if (active.current) release(active.current);
        active.current = null;
    }, []);

    const openEditModal = async ({ id }: { id: string }) => {
        if (active.current || editDoc) return;
        const lease = { id, token: crypto.randomUUID(), version: 0 };
        active.current = lease;
        try {
            lease.version = (await command(lease, 'acquire')).version;
            if (active.current !== lease) return release(lease);
            const card = await GetByID(id);
            if (active.current !== lease) return;
            const record = card.incomingLetter || card.outgoingLetter || card.citizenAppeal || card.administrativeOrder;
            if (!record || card.kindCode !== kindCode) throw new Error('Не удалось загрузить документ');
            prepare(record);
            setWarning('');
            setLost(false);
            setEditDoc({ ...record, id, editToken: lease.token, editVersion: lease.version });
        } catch (error) {
            if (active.current !== lease) return;
            active.current = null;
            if (lease.version) release(lease);
            message.error(formatAppError(error));
        }
    };

    useEffect(() => {
        const lease = active.current;
        if (!lease || !editDoc) return;
        let lastActivity = Date.now();
        let renewing = false;
        let idleWarning: ReturnType<typeof setTimeout>;
        let idleRelease: ReturnType<typeof setTimeout>;
        let stopped = false;
        const stop = () => {
            stopped = true;
            clearInterval(timer);
            clearTimeout(idleWarning);
            clearTimeout(idleRelease);
            document.removeEventListener('keydown', activity, true);
            document.removeEventListener('pointerdown', activity, true);
            document.removeEventListener('input', activity, true);
        };
        const expire = () => {
            stop();
            if (active.current !== lease) return;
            release(lease);
            active.current = null;
            setLost(true);
            setWarning('Блокировка снята. Скопируйте введённые данные и откройте документ заново.');
        };
        const activity = () => {
            if (Date.now() - lastActivity >= idleTime + grace) return expire();
            if (Date.now() - lastActivity >= idleTime) setWarning('');
            lastActivity = Date.now();
            clearTimeout(idleWarning);
            clearTimeout(idleRelease);
            idleWarning = setTimeout(() => {
                setWarning('Через минуту бездействия блокировка будет снята. Нажмите в форме, чтобы продолжить.');
            }, idleTime);
            idleRelease = setTimeout(expire, idleTime + grace);
        };
        const tick = async () => {
            const idle = Date.now() - lastActivity;
            if (idle >= idleTime + grace) return expire();
            if (renewing) return;
            renewing = true;
            try {
                await command(lease, 'renew');
                if (!stopped && Date.now() - lastActivity < idleTime) setWarning('');
            } catch (error) {
                if (stopped) return;
                if (['CONFLICT', 'FORBIDDEN', 'NOT_FOUND'].includes(normalizeAppError(error).code)) return expire();
                setWarning('Не удалось продлить блокировку. Проверяем соединение. Введённые данные остаются в форме.');
            } finally {
                renewing = false;
            }
        };
        document.addEventListener('keydown', activity, true);
        document.addEventListener('pointerdown', activity, true);
        document.addEventListener('input', activity, true);
        const timer = setInterval(tick, 20_000);
        activity();
        return stop;
    }, [editDoc]);

    return { editDoc, editModalOpen: !!editDoc, openEditModal, closeEditModal, warning, lost };
}

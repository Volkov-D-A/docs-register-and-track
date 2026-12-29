import { isDocumentResyncEvent } from './documentEvents';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import { models } from '../../wailsjs/go/models';
import { useAuthStore } from '../store/useAuthStore';
import { invalidateCurrentAccessSummary } from '../store/accessSummaryCache';

export type DocumentResource = 'document' | 'controls' | 'links' | 'edit';

export type ServerEvent = {
    topic: string;
    revision: number;
    documentId?: string;
    documentKind?: string;
    resource?: DocumentResource;
    operation?: models.BackupOperation;
};

let accessConsumers = 0;
const listeners = new Set<(event: ServerEvent) => void>();
let stopTransport: (() => void) | undefined;

const ensureTransport = () => {
    if (!stopTransport) {
        stopTransport = EventsOn('server:event', (event: ServerEvent) => {
            // Restore capabilities deliberately survive invalidation of the login session.
            if (event.topic !== 'operation') {
                const session = useAuthStore.getState();
                if (!session.isAuthenticated || event.revision !== session.sessionRevision) return;
            }
            if (isDocumentResyncEvent(event)) invalidateCurrentAccessSummary();
            for (const subscriber of [...listeners]) subscriber(event);
        });
    }
};

const releaseTransport = () => {
    if (!accessConsumers && !listeners.size) {
        stopTransport?.();
        stopTransport = undefined;
    }
};

export const subscribeAccessEvents = () => {
    accessConsumers++;
    ensureTransport();
    return () => {
        accessConsumers--;
        releaseTransport();
    };
};

export const onServerEvent = (listener: (event: ServerEvent) => void) => {
    listeners.add(listener);
    ensureTransport();
    return () => {
        listeners.delete(listener);
        releaseTransport();
    };
};

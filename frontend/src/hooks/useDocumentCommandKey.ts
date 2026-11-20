import { useCallback, useRef } from 'react';

export const useDocumentCommandKey = () => {
    const pending = useRef<{ signature: string; key: string } | null>(null);

    const getKey = useCallback((kindCode: string, payload: Record<string, unknown>) => {
        const signature = JSON.stringify([kindCode, payload]);
        if (pending.current?.signature !== signature) {
            pending.current = { signature, key: crypto.randomUUID() };
        }
        return pending.current.key;
    }, []);

    const reset = useCallback(() => { pending.current = null; }, []);

    return { getKey, reset };
};

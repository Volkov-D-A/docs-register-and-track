import { useCallback, useEffect, useEffectEvent, useState } from 'react';
import { isDocumentUpdateEvent } from '../../events/documentEvents';
import { onServerEvent } from '../../events/serverEvents';
import { useLatestRequest } from '../../hooks/useLatestRequest';
import { formatAppError } from '../../utils/appError';

// The overview and the filtered report have independent refresh lifetimes.
export function useStatisticsRefresh(load: () => Promise<void>, invalidate: () => void) {
  const reset = useEffectEvent(invalidate);
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const stop = onServerEvent(event => {
      if (!isDocumentUpdateEvent(event)) return;
      reset();
      clearTimeout(timer);
      timer = setTimeout(() => { void load(); }, 100);
    });
    void load();
    return () => { stop(); clearTimeout(timer); };
  }, [load]);
}

type Result<T> = { request: () => Promise<T> } & ({ data: T } | { error: string });

export function useStatisticsReport<T>(request: () => Promise<T>) {
  const [result, setResult] = useState<Result<T> | null>(null);
  const { run, invalidate } = useLatestRequest();
  const loadReport = useCallback(async () => {
    setResult(null);
    await run(request, {
      onSuccess: data => setResult({ request, data }),
      onError: reason => setResult({ request, error: formatAppError(reason) }),
    });
  }, [request, run]);

  useStatisticsRefresh(loadReport, () => {
    invalidate();
    setResult(null);
  });

  // A new filter must hide the previous result even before its effect runs.
  const current = result?.request === request ? result : null;
  return {
    loadReport,
    report: current && 'data' in current ? current.data : null,
    reportError: current && 'error' in current ? current.error : null,
  };
}

import React from 'react';
import { act, fireEvent, waitFor } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import { useUserEventsSync } from '../../src/hooks/useUserEventsSync';
import { useAuthStore } from '../../src/store/useAuthStore';
import { installWailsMock, renderWithApp } from '../componentTestUtils';
const SyncEvents = ({ enabled = true }) => { useUserEventsSync(enabled); return null; };

test('notifications refresh on live events and reject an old session revision', async () => {
  const previous = useAuthStore.getState();
  useAuthStore.setState({ isAuthenticated: true, sessionRevision: 5 });
  const events = vi.fn().mockResolvedValue({ items: [] });
  installWailsMock({ UserEventService: {
    GetCurrentUserEvents: events, GetUnreadCount: vi.fn().mockResolvedValue(0),
  } });
  const view = renderWithApp(<SyncEvents enabled={false} />);
  try {
    expect(events).not.toHaveBeenCalled();
    view.rerender(<SyncEvents />);
    await waitFor(() => expect(events).toHaveBeenCalledTimes(1));
    vi.useFakeTimers();
    await act(async () => {
      fireEvent(window, new CustomEvent('server:event', { detail: { topic: 'user-events', revision: 4 } }));
      await vi.advanceTimersByTimeAsync(1000);
    });
    vi.useRealTimers();
    expect(events).toHaveBeenCalledTimes(1);
    fireEvent(window, new CustomEvent('server:event', { detail: { topic: 'user-events', revision: 5 } }));
    await waitFor(() => expect(events).toHaveBeenCalledTimes(2));
    fireEvent(window, new CustomEvent('server:event', { detail: { topic: 'resync', revision: 5 } }));
    await waitFor(() => expect(events).toHaveBeenCalledTimes(3));
    view.rerender(<SyncEvents enabled={false} />);
    fireEvent(window, new CustomEvent('server:event', { detail: { topic: 'user-events', revision: 5 } }));
    expect(events).toHaveBeenCalledTimes(3);
  } finally { vi.useRealTimers(); view.unmount(); useAuthStore.setState(previous); }
});

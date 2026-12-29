import React from 'react';
import { App } from 'antd';
import { act, render, renderHook } from '@testing-library/react';
import { expect, test, vi } from 'vitest';
import { useDocumentEditor, useEditNotices } from '../../src/hooks/useDocumentEdits';
import { DocumentEditButton } from '../../src/components/DocumentEditButton';
import { useAuthStore } from '../../src/store/useAuthStore';
import { installWailsMock } from '../componentTestUtils';

const wrapper = ({ children }: { children: React.ReactNode }) => <App>{children}</App>;

function editor() {
    vi.useFakeTimers();
    const edit = vi.fn().mockResolvedValue({ version: 5 });
    const read = vi.fn().mockResolvedValue({ kindCode: 'incoming_letter', incomingLetter: { content: 'fresh' } });
    installWailsMock({ DocumentRegistrationService: { DocumentEdit: edit }, DocumentQueryService: { GetByID: read } });
    const prepare = vi.fn();
    const hook = renderHook(() => useDocumentEditor('incoming_letter', prepare), { wrapper });
    return { ...hook, edit, read, prepare };
}

test('loads the latest card only after acquiring and releases the same lease on cancel', async () => {
    const { result, edit, read, prepare } = editor();
    await act(() => result.current.openEditModal({ id: 'one' }));
    expect(edit).toHaveBeenCalledBefore(read);
    expect(prepare).toHaveBeenCalledWith({ content: 'fresh' });
    const token = edit.mock.calls[0][0].token;
    expect(result.current.editDoc).toMatchObject({ editToken: token, editVersion: 5 });
    await act(() => vi.advanceTimersByTimeAsync(20_000));
    expect(edit).toHaveBeenLastCalledWith({ action: 'renew', ids: ['one'], token });
    act(() => result.current.closeEditModal());
    expect(edit).toHaveBeenLastCalledWith({ action: 'release', ids: ['one'], token });
    await act(() => vi.advanceTimersByTimeAsync(60_000));
    expect(edit).toHaveBeenCalledTimes(3);
});

test('refuses to open a busy document', async () => {
    const { result, edit, read } = editor();
    edit.mockRejectedValueOnce({ code: 'CONFLICT' });
    await act(() => result.current.openEditModal({ id: 'busy' }));
    expect(read).not.toHaveBeenCalled();
    expect(result.current.editModalOpen).toBe(false);
});

test('idle timeout warns before releasing and keeps the editor mounted for copying', async () => {
    const { result, edit } = editor();
    await act(() => result.current.openEditModal({ id: 'one' }));
    await act(() => vi.advanceTimersByTimeAsync(900_000));
    expect(result.current.warning).toContain('минут');
    expect(result.current.lost).toBe(false);
    await act(() => vi.advanceTimersByTimeAsync(60_000));
    expect(result.current.lost).toBe(true);
    expect(result.current.editModalOpen).toBe(true);
    expect(edit.mock.calls.at(-1)?.[0].action).toBe('release');
});

test('shows the owner on SSE, then rechecks expiration without a release notification', async () => {
    vi.useFakeTimers();
    useAuthStore.setState({ isAuthenticated: true, sessionRevision: 7 });
    const edit = vi.fn().mockResolvedValueOnce({ locks: [] }).mockResolvedValueOnce({
        locks: [{ id: 'one', owner: 'Иванов', startedAt: new Date().toISOString(), remainingMs: 3000 }],
    }).mockResolvedValue({ locks: [] });
    installWailsMock({ DocumentRegistrationService: { DocumentEdit: edit } });
    const { result } = renderHook(() => useEditNotices(['one']));
    await act(async () => {
        for (let i = 0; i < 3; i++) window.dispatchEvent(new CustomEvent('server:event', { detail: {
            topic: 'document-changed', revision: 7, documentId: 'one', resource: 'edit',
        } }));
    });
    await act(() => vi.advanceTimersByTimeAsync(100));
    expect(edit).toHaveBeenCalledTimes(2);
    expect(result.current.one).toContain('Иванов');
    await act(() => vi.advanceTimersByTimeAsync(3200));
    expect(result.current.one).toBeUndefined();
});

test('keeps unsaved fields accessible after the server rejects renewal', async () => {
    const { result, edit, prepare } = editor();
    await act(() => result.current.openEditModal({ id: 'one' }));
    edit.mockRejectedValueOnce({ code: 'CONFLICT' });
    await act(() => vi.advanceTimersByTimeAsync(20_000));
    expect(result.current.lost).toBe(true);
    expect(result.current.editModalOpen).toBe(true);
    expect(prepare).toHaveBeenCalledTimes(1);
    expect(result.current.warning).toContain('Скопируйте');
});

test('disables the edit button while another editor is present', () => {
    const onEdit = vi.fn();
    const view = render(<DocumentEditButton notice="Редактирует Иванов" onEdit={onEdit} />);
    const button = view.getByRole('button', { name: /Иванов/ });
    expect(button).toBeDisabled();
    button.click();
    expect(onEdit).not.toHaveBeenCalled();
    view.rerender(<DocumentEditButton onEdit={onEdit} />);
    view.getByRole('button', { name: 'Редактировать документ' }).click();
    expect(onEdit).toHaveBeenCalledOnce();
});

test('retains the last owner during an outage and retries without SSE', async () => {
    vi.useFakeTimers();
    const edit = vi.fn().mockResolvedValueOnce({
        locks: [{ id: 'one', owner: 'Иванов', startedAt: new Date().toISOString(), remainingMs: 900 }],
    }).mockRejectedValueOnce(new Error('offline')).mockResolvedValue({ locks: [] });
    installWailsMock({ DocumentRegistrationService: { DocumentEdit: edit } });
    const { result } = renderHook(() => useEditNotices(['one']));
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(result.current.one).toMatch(/Иванов.*устаревшим/);
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(result.current.one).toBeUndefined();
    expect(edit).toHaveBeenCalledTimes(3);
});

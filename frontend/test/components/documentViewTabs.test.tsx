import { beforeEach, expect, test, vi } from 'vitest';
import { fireEvent, screen, waitFor } from '@testing-library/react';
import DocumentViewModal from '../../src/components/DocumentViewModal';
import { installWailsMock, renderWithApp } from '../componentTestUtils';

const state = vi.hoisted(() => ({ ready: true, register: false, kind: 'incoming_letter' }));

vi.mock('../../src/hooks/useDocumentKindAccess', () => ({
    useDocumentKindAccess: () => ({ hasAction: (kind: string, action: string) => state.register && kind === state.kind && action === 'register', kinds: [], loading: false, ready: state.ready }),
}));
vi.mock('../../src/hooks/useDocumentDetails', () => ({
    useDocumentDetails: ({ documentId }: { documentId: string }) => ({
        data: { id: documentId, kindCode: state.kind, registrationNumber: '1', incomingLetter: {}, outgoingLetter: {}, citizenAppeal: {}, administrativeOrder: {} },
        loading: false,
        reload: vi.fn(),
    }),
}));
vi.mock('../../src/features/deadlines/DeadlineControls', () => ({ default: () => null }));
vi.mock('../../src/components/DocumentLinks/LinksTab', () => ({ LinksTab: () => null }));
vi.mock('../../src/components/JournalList', () => ({ default: () => null }));
vi.mock('../../src/components/RelatedDocumentModal', () => ({ default: () => null }));
vi.mock('../../src/components/documentDetails/IncomingDocumentDetails', () => ({ default: () => null }));
vi.mock('../../src/components/documentDetails/OutgoingDocumentDetails', () => ({ default: () => null }));
vi.mock('../../src/components/documentDetails/CitizenAppealDetails', () => ({ default: () => null }));
vi.mock('../../src/components/documentDetails/AdministrativeOrderDetails', () => ({ default: () => null }));

beforeEach(() => {
    state.ready = true;
    state.register = false;
    installWailsMock({ UserEventService: { MarkDocumentRead: vi.fn().mockResolvedValue(undefined) } });
});

test.each(['incoming_letter', 'outgoing_letter', 'citizen_appeal', 'administrative_order'])(
    '%s card retains the common tabs', async (kind) => {
        state.kind = kind;
        renderWithApp(<DocumentViewModal open documentId="document-1" documentKind={kind} onCancel={() => {}} />);

        expect((await screen.findAllByRole('tab')).map((tab) => tab.textContent)).toEqual([
            'Информация', 'Контроль сроков', 'Связи', 'Комментарии', 'Журнал',
        ]);
    },
);

test('card waits for access readiness before rendering tabs', () => {
    state.ready = false;
    state.kind = 'incoming_letter';
    renderWithApp(<DocumentViewModal open documentId="document-1" documentKind={state.kind} onCancel={() => {}} />);

    expect(screen.queryByRole('tab')).not.toBeInTheDocument();
    expect(document.querySelector('[aria-busy="true"]')).toBeInTheDocument();
});

test.each([false, true])('comments respect registration permission %s', async (register) => {
    state.register = register;
    state.kind = 'incoming_letter';
    const comment = { id: '1', author: 'Иванов', text: 'Принято', createdAt: '2026-01-01T10:00:00Z' };
    const added = { ...comment, id: '2', text: 'Проверено' };
    const add = vi.fn().mockResolvedValue(added);
    const list = vi.fn().mockResolvedValueOnce({ items: [comment], nextCursor: '' })
        .mockResolvedValue({ items: [added, comment], nextCursor: '' });
    installWailsMock({
        UserEventService: { MarkDocumentRead: vi.fn().mockResolvedValue(undefined) },
        CommentService: { List: list, Add: add },
    });
    renderWithApp(<DocumentViewModal open documentId="document-1" documentKind={state.kind} onCancel={() => {}} />);
    fireEvent.click(await screen.findByRole('tab', { name: 'Комментарии' }));
    expect(await screen.findByText('Принято')).toBeInTheDocument();
    const input = screen.queryByRole('textbox', { name: 'Комментарий' });
    if (!register) {
        expect(input).not.toBeInTheDocument();
        return;
    }
    const button = screen.getByRole('button', { name: 'Добавить комментарий' });
    expect(button).toBeDisabled();
    fireEvent.change(input!, { target: { value: ' Проверено ' } });
    fireEvent.click(button);
    expect(await screen.findByText('Проверено')).toBeInTheDocument();
    expect(add).toHaveBeenCalledWith('document-1', 'Проверено', expect.any(String));
    expect(input).toHaveValue('');
});

test('comments retry the failed page without losing earlier entries', async () => {
    const list = vi.fn()
        .mockResolvedValueOnce({ items: [{ id: '2', text: 'Новый' }], nextCursor: 'older' })
        .mockRejectedValueOnce(new Error('offline'))
        .mockResolvedValueOnce({ items: [{ id: '1', text: 'Старый' }], nextCursor: '' });
    installWailsMock({
        UserEventService: { MarkDocumentRead: vi.fn().mockResolvedValue(undefined) },
        CommentService: { List: list },
    });
    renderWithApp(<DocumentViewModal open documentId="doc" documentKind={state.kind} onCancel={() => {}} />);
    fireEvent.click(await screen.findByRole('tab', { name: 'Комментарии' }));
    fireEvent.click(await screen.findByText('Загрузить ещё'));
    fireEvent.click(await screen.findByText('Повторить'));
    expect(await screen.findByText('Старый')).toBeInTheDocument();
    expect(screen.getAllByText('Новый')).toHaveLength(1);
    expect(screen.queryByText('Загрузить ещё')).toBeNull();
    expect(list.mock.calls).toEqual([['doc', ''], ['doc', 'older'], ['doc', 'older']]);
});

test('comment draft survives tab changes and retries, keys reset after success', async () => {
    state.register = true;
    const add = vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValue({ id: 'saved' });
    installWailsMock({
        UserEventService: { MarkDocumentRead: vi.fn().mockResolvedValue(undefined) },
        CommentService: { List: vi.fn().mockResolvedValue({ items: [], nextCursor: '' }), Add: add },
    });
    const modal = (id: string) => <DocumentViewModal open documentId={id} documentKind={state.kind} onCancel={() => {}} />;
    const view = renderWithApp(modal('first'));
    const open = async () => fireEvent.click(await screen.findByRole('tab', { name: 'Комментарии' }));
    const input = () => screen.getByRole('textbox', { name: 'Комментарий' });
    const submit = async () => {
        const button = screen.getByRole('button', { name: /Добавить комментарий/ });
        await waitFor(() => expect(button).not.toHaveClass('ant-btn-loading'));
        fireEvent.click(button);
    };
    await open();
    const text = '😀'.repeat(4000);
    fireEvent.change(input(), { target: { value: text + 'я' } });
    expect(input()).toHaveValue(text);
    fireEvent.click(screen.getByRole('tab', { name: 'Информация' }));
    await open();
    expect(input()).toHaveValue(text);
    await submit();
    await waitFor(() => expect(add).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(input()).toBeEnabled());
    expect(input()).toHaveValue(text);
    await submit();
    await waitFor(() => expect(input()).toHaveValue(''));
    fireEvent.change(input(), { target: { value: text } });
    await submit();
    await waitFor(() => expect(input()).toHaveValue(''));
    expect(add.mock.calls[0]).toEqual(['first', text, expect.any(String)]);
    expect(add.mock.calls[1]).toEqual(add.mock.calls[0]);
    expect(add.mock.calls[2][2]).not.toBe(add.mock.calls[0][2]);
    fireEvent.change(input(), { target: { value: 'Черновик' } });
    view.rerender(modal('second'));
    await open();
    expect(input()).toHaveValue('');
});

import { beforeEach, expect, test, vi } from 'vitest';
import { fireEvent, screen } from '@testing-library/react';
import DocumentViewModal from '../../src/components/DocumentViewModal';
import { installWailsMock, renderWithApp } from '../componentTestUtils';

const state = vi.hoisted(() => ({ ready: true, register: false, kind: 'incoming_letter' }));

vi.mock('../../src/hooks/useDocumentKindAccess', () => ({
    useDocumentKindAccess: () => ({ hasAction: (kind: string, action: string) => state.register && kind === state.kind && action === 'register', kinds: [], loading: false, ready: state.ready }),
}));
vi.mock('../../src/hooks/useDocumentDetails', () => ({
    useDocumentDetails: () => ({
        data: { id: 'document-1', kindCode: state.kind, registrationNumber: '1', incomingLetter: {}, outgoingLetter: {}, citizenAppeal: {}, administrativeOrder: {} },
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
    const add = vi.fn().mockResolvedValue({ ...comment, id: '2', text: 'Проверено' });
    installWailsMock({
        UserEventService: { MarkDocumentRead: vi.fn().mockResolvedValue(undefined) },
        CommentService: { List: vi.fn().mockResolvedValue([comment]), Add: add },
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
    expect(add).toHaveBeenCalledWith('document-1', 'Проверено');
    expect(input).toHaveValue('');
});

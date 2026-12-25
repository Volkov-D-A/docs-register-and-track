import React from 'react';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, test, vi } from 'vitest';
import OrdersPage from '../../src/pages/OrdersPage';
import IncomingPage from '../../src/pages/IncomingPage';
import CitizenAppealsPage from '../../src/pages/CitizenAppealsPage';
import OutgoingPage from '../../src/pages/OutgoingPage';
import { renderWithApp } from '../componentTestUtils';

vi.mock('../../src/components/DocumentKindPage', () => ({
  default: (props: any) => <div>
    <button disabled={!props.canRegister} onClick={props.onOpenRegister}>open registration</button>
    <button disabled={props.filterDisabled}>filter</button>
    {props.registerModal.open && <div>
      {props.registerModal.content}
      <button onClick={props.registerModal.onCancel}>close registration</button>
    </div>}
  </div>,
}));
vi.mock('../../src/components/LinkedDocumentBadge', () => ({ default: () => null }));
const access = vi.hoisted(() => ({ ready: true, actions: ['register'] }));
vi.mock('../../src/hooks/useCurrentAccessSummary', () => ({
  useCurrentAccessSummary: () => ({
    ready: access.ready,
    getKindAccess: () => ({ availableActions: access.actions }),
  }),
}));
vi.mock('../../src/hooks/useDocumentListPage', () => ({
  useDocumentListPage: () => ({
    data: [], loading: false, page: 1, pageSize: 10, setPage: vi.fn(), setPageSize: vi.fn(), setSearch: vi.fn(),
    hasMore: false, canGoBack: false, goToNextPage: vi.fn(), goToPreviousPage: vi.fn(), load: vi.fn(),
    viewDocId: '', viewModalOpen: false, openViewModal: vi.fn(), closeViewModal: vi.fn(),
  }),
}));
vi.mock('../../src/hooks/useNomenclaturesForKind', () => ({ useNomenclaturesForKind: () => [] }));
vi.mock('../../wailsjs/go/services/DocumentPeopleService', () => ({ List: vi.fn().mockResolvedValue([]) }));
vi.mock('../../src/hooks/useReferenceSearch', () => ({ useResolutionExecutorSearch: () => ({ options: [], search: vi.fn() }), useOrganizationSearch: () => ({ options: [], search: vi.fn() }) }));
vi.mock('../../src/hooks/useDocumentRegistrationActions', () => ({
  useDocumentRegistrationActions: () => ({ registerSubmitting: false, editSubmitting: false, registerDocument: vi.fn(), updateDocument: vi.fn(), resetUpdateCommand: vi.fn() }),
}));
vi.mock('../../src/store/useDraftLinkStore', () => ({
  useDraftLinkStore: () => ({ sourceId: '', sourceKind: '', sourceNumber: '', targetKind: '', clearDraftLink: vi.fn() }),
}));

const pages = [
  { Page: OutgoingPage, field: 'Содержание' },
  { Page: IncomingPage, field: 'Резолюция' },
  { Page: CitizenAppealsPage, field: 'Содержание' },
  { Page: OrdersPage, field: 'Заголовок' },
];

test.each(pages)('registration and filtering follow access changes in $Page.name', ({ Page }) => {
  access.ready = false;
  try {
    const view = renderWithApp(<Page />);
    const register = screen.getByRole('button', { name: 'open registration' });
    const filter = screen.getByRole('button', { name: 'filter' });
    expect(register).toBeDisabled();
    expect(filter).toBeDisabled();
    access.ready = true;
    access.actions = [];
    view.rerender(<Page />);
    expect(screen.getByRole('button', { name: 'open registration' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'filter' })).toBeDisabled();
    access.actions = ['register'];
    view.rerender(<Page />);
    expect(screen.getByRole('button', { name: 'open registration' })).toBeEnabled();
    expect(screen.getByRole('button', { name: 'filter' })).toBeEnabled();
  } finally {
    access.ready = true;
    access.actions = ['register'];
  }
});

test.each(pages)('registration protects unsaved changes in $Page.name', async ({ Page, field }) => {
  const user = userEvent.setup();
  renderWithApp(<Page />);
  await user.click(screen.getByRole('button', { name: 'open registration' }));
  await user.type(screen.getByLabelText(field), 'Черновик');
  await user.click(screen.getByRole('button', { name: 'close registration' }));
  expect((await screen.findAllByText('Закрыть без сохранения?')).length).toBeGreaterThan(0);
  expect(screen.getByLabelText(field)).toHaveValue('Черновик');
  await user.click(screen.getByRole('button', { name: 'Закрыть' }));
  expect(screen.queryByLabelText(field)).not.toBeInTheDocument();
});

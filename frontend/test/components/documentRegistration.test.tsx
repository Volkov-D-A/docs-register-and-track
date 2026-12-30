import React from 'react';
import { App, Button, Form } from 'antd';
import { act, renderHook, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, test, vi } from 'vitest';
import { useDocumentRegistrationActions } from '../../src/hooks/useDocumentRegistrationActions';
import { organizationToday } from '../../src/features/deadlines/deadlineEvents';
import DepartmentsTab from '../../src/features/settings/DepartmentsTab';
import NomenclatureTab from '../../src/features/settings/NomenclatureTab';
import OutgoingLetterDocumentForm from '../../src/components/documentForms/OutgoingLetterDocumentForm';
import { deferred, installWailsMock, renderWithApp } from '../componentTestUtils';

const currentYear = Number(organizationToday().slice(0, 4));

const HookWrapper = ({ children }: { children: React.ReactNode }) => <App>{children}</App>;

beforeEach(() => {
  vi.spyOn(globalThis.crypto, 'randomUUID')
    .mockReturnValueOnce('11111111-1111-4111-8111-111111111111')
    .mockReturnValueOnce('22222222-2222-4222-8222-222222222222')
    .mockReturnValueOnce('33333333-3333-4333-8333-333333333333')
    .mockReturnValueOnce('44444444-4444-4444-8444-444444444444')
    .mockReturnValueOnce('55555555-5555-4555-8555-555555555555')
    .mockReturnValue('66666666-6666-4666-8666-666666666666');
});

describe('document registration frontend flow', () => {
  test('keeps the idempotency key after failure and rotates it after success', async () => {
    const register = vi.fn()
      .mockRejectedValueOnce(new Error('temporary failure'))
      .mockResolvedValue({ id: 'document-1' });
    installWailsMock({ DocumentRegistrationService: { Register: register, Update: vi.fn() } });
    const onSuccess = vi.fn();
    const { result } = renderHook(() => useDocumentRegistrationActions({
      kindCode: 'outgoing_letter',
      clearDraftLink: vi.fn(),
    }), { wrapper: HookWrapper });

    await act(async () => {
      await result.current.registerDocument({ payload: { content: 'first' }, successMessage: 'saved', onSuccess });
    });
    await act(async () => {
      await result.current.registerDocument({ payload: { content: 'first' }, successMessage: 'saved', onSuccess });
    });

    expect(register).toHaveBeenNthCalledWith(1, 'outgoing_letter', expect.objectContaining({ idempotencyKey: '11111111-1111-4111-8111-111111111111' }));
    expect(register).toHaveBeenNthCalledWith(2, 'outgoing_letter', expect.objectContaining({ idempotencyKey: '11111111-1111-4111-8111-111111111111' }));
    expect(onSuccess).toHaveBeenCalledTimes(1);

    await act(async () => {
      await result.current.registerDocument({ payload: { content: 'third' }, successMessage: 'saved', onSuccess });
    });
    expect(register).toHaveBeenNthCalledWith(3, 'outgoing_letter', expect.objectContaining({ idempotencyKey: '22222222-2222-4222-8222-222222222222' }));
  });

  test.each<[string, string, string | undefined, string]>([
    ['outgoing_letter', 'incoming_letter', undefined, 'reply'],
    ['administrative_order', 'administrative_order', 'order_cancels', 'order_cancels'],
  ])('registers %s and its link as one retryable command', async (kindCode, sourceKind, draftLinkType, expectedType) => {
    const register = vi.fn().mockRejectedValueOnce(new Error('response lost')).mockResolvedValue({ id: 'new-document' });
    const linkDocuments = vi.fn();
    installWailsMock({
      DocumentRegistrationService: { Register: register, Update: vi.fn() },
      LinkService: { LinkDocuments: linkDocuments },
    });
    const clearDraftLink = vi.fn();
    const onSuccess = vi.fn();
    const { result } = renderHook(() => useDocumentRegistrationActions({
      kindCode, sourceKind, sourceId: 'existing-document', targetKind: kindCode,
      draftLinkType, clearDraftLink,
    }), { wrapper: HookWrapper });
    const options = { payload: { content: 'same' }, successMessage: 'saved', onSuccess };

    await act(async () => { await result.current.registerDocument(options); });
    expect(clearDraftLink).not.toHaveBeenCalled();
    expect(onSuccess).not.toHaveBeenCalled();
    await act(async () => { await result.current.registerDocument(options); });

    expect(register).toHaveBeenCalledTimes(2);
    expect(register.mock.calls[0]).toEqual(register.mock.calls[1]);
    expect(register).toHaveBeenCalledWith(kindCode, expect.objectContaining({
      link: { documentId: 'existing-document', linkType: expectedType },
    }));
    expect(linkDocuments).not.toHaveBeenCalled();
    expect(clearDraftLink).toHaveBeenCalledTimes(1);
    expect(onSuccess).toHaveBeenCalledTimes(1);
  });

  test('suppresses a second registration while the first is pending', async () => {
    const pending = deferred<any>();
    const register = vi.fn().mockReturnValue(pending.promise);
    installWailsMock({ DocumentRegistrationService: { Register: register, Update: vi.fn() } });
    const { result } = renderHook(() => useDocumentRegistrationActions({
      kindCode: 'outgoing_letter',
      clearDraftLink: vi.fn(),
    }), { wrapper: HookWrapper });
    const options = { payload: { content: 'same' }, successMessage: 'saved', onSuccess: vi.fn() };

    let first!: Promise<void>;
    let second!: Promise<void>;
    act(() => {
      first = result.current.registerDocument(options);
      second = result.current.registerDocument(options);
    });
    await waitFor(() => expect(register).toHaveBeenCalledTimes(1));
    await act(async () => pending.resolve({ id: 'document-1' }));
    await Promise.all([first, second]);
  });

  test('retries an edit with the same key and rotates it for new submissions', async () => {
    const update = vi.fn().mockRejectedValueOnce(new Error('response lost')).mockResolvedValue({ id: 'document-1' });
    installWailsMock({ DocumentRegistrationService: { Update: update } });
    const { result } = renderHook(() => useDocumentRegistrationActions({
      kindCode: 'outgoing_letter',
      clearDraftLink: vi.fn(),
    }), { wrapper: HookWrapper });

    const onSuccess = vi.fn();
    const updateDocument = async (content: string) => {
      await act(async () => {
        await result.current.updateDocument({ payload: { id: 'document-1', content }, successMessage: 'saved', onSuccess });
      });
    };
    await updateDocument('first edit');
    expect(onSuccess).not.toHaveBeenCalled();
    await updateDocument('first edit');
    expect(update.mock.calls[0]).toEqual(update.mock.calls[1]);
    expect(onSuccess).toHaveBeenCalledTimes(1);

    update.mockRejectedValueOnce(new Error('response lost'));
    await updateDocument('first edit');
    expect(update.mock.calls[2][1].idempotencyKey).not.toBe(update.mock.calls[1][1].idempotencyKey);
    await updateDocument('changed edit');
    expect(update.mock.calls[3][1].idempotencyKey).not.toBe(update.mock.calls[2][1].idempotencyKey);

    update.mockRejectedValueOnce(new Error('response lost'));
    await updateDocument('new editor');
    act(() => result.current.resetUpdateCommand());
    await updateDocument('new editor');
    expect(update.mock.calls[5][1].idempotencyKey).not.toBe(update.mock.calls[4][1].idempotencyKey);
  });

  test('lists only existing years and keeps the selected year after creating a future case', async () => {
    const past = currentYear - 10;
    const future = currentYear + 10;
    const base = { index: '01', kindCodes: ['incoming_letter'], year: past };
    const cases = [{ ...base, id: 'a', name: 'Архив' }, { ...base, id: 'b', name: 'Корреспонденция' }];
    const create = vi.fn().mockResolvedValue({});
    const getAll = vi.fn().mockResolvedValueOnce(cases).mockResolvedValue([
      ...cases, { ...base, id: 'c', year: future, name: 'Будущее дело' },
    ]);
    installWailsMock({ NomenclatureService: { Create: create, GetAll: getAll } });
    const user = userEvent.setup();
    renderWithApp(<NomenclatureTab />);
    const filter = screen.getByRole('combobox', { name: 'Год дела' });
    expect(screen.getByText(String(currentYear))).toBeInTheDocument();
    await user.click(filter);
    const option = { selector: '.ant-select-item-option-content' };
    const years = await screen.findAllByText(/.+/, option);
    expect(years.map(item => item.textContent)).toEqual([String(past)]);
    expect(screen.queryByText('Архив')).not.toBeInTheDocument();
    await user.click(years[0]);
    expect(await screen.findByText('Архив')).toBeInTheDocument();
    await user.click(screen.getByText('Добавить'));
    await user.type(await screen.findByLabelText('Индекс'), '02');
    await user.type(screen.getByLabelText('Наименование'), 'Будущее дело');
    const year = screen.getByLabelText('Год');
    await user.clear(year);
    await user.type(year, String(future));
    await user.click(screen.getByRole('button', { name: /^(OK|ОК)$/i }));
    await waitFor(() => expect(create).toHaveBeenCalledWith(
      'Будущее дело', '02', future, ['incoming_letter'], '/', 'index_and_number', 1,
    ));
    await waitFor(() => expect(getAll).toHaveBeenCalledTimes(2));
    expect(screen.getByText('Архив')).toBeInTheDocument();
    await user.click(filter);
    await user.click(await screen.findByText(String(future), option));
    expect(await screen.findByText('Будущее дело')).toBeInTheDocument();
    expect(screen.queryByText('Архив')).not.toBeInTheDocument();
  });

  test('adds a second kind to a case without sending a new start number', async () => {
    const update = vi.fn().mockResolvedValue({});
    installWailsMock({
      NomenclatureService: { Update: update, GetAll: vi.fn().mockResolvedValue([
        { id: 'shared', name: 'Переписка', index: '01', year: currentYear, separator: '/', numberingMode: 'index_and_number',
          kindCodes: ['incoming_letter'], nextNumber: 8, isActive: true },
      ]) },
    });
    const user = userEvent.setup();
    renderWithApp(<NomenclatureTab />);
    await user.click(await screen.findByTitle('Редактировать правило нумерации'));
    await user.click(await screen.findByRole('combobox', { name: 'Виды документов' }));
    await user.click(await screen.findByText('Исходящее письмо', { selector: '.ant-select-item-option-content' }));
    await user.keyboard('{Escape}');
    await user.click(screen.getByRole('button', { name: /^(OK|ОК)$/i }));
    await waitFor(() => expect(update).toHaveBeenCalledWith(
      'shared', 'Переписка', '01', currentYear, ['incoming_letter', 'outgoing_letter'], '/', 'index_and_number', true,
    ));
  });

  test('distinguishes department access options by year and all document kinds', async () => {
    installWailsMock({
      DepartmentService: { GetAllDepartments: vi.fn().mockResolvedValue([]) },
      NomenclatureService: { GetAll: vi.fn().mockResolvedValue([
        { id: 'a', name: 'Письма', index: '01', year: 2026, kindCodes: ['incoming_letter', 'outgoing_letter'] },
        { id: 'b', name: 'Письма', index: '01', year: 2025, kindCodes: ['incoming_letter'] },
      ]) },
    });
    const user = userEvent.setup();
    renderWithApp(<DepartmentsTab />);
    await user.click(screen.getByText('Добавить подразделение'));
    await user.click(await screen.findByRole('combobox', { name: 'Видимые дела' }));
    expect(await screen.findByText('01 — Письма — 2026 — Входящее письмо, Исходящее письмо')).toBeInTheDocument();
    expect(screen.getByText('01 — Письма — 2025 — Входящее письмо')).toBeInTheDocument();
  });

  test('only offers a literal draft for manual numbering', async () => {
    installWailsMock({
      NomenclatureService: { GetAll: vi.fn().mockResolvedValue([
        { id: 'manual', name: 'Письма', year: currentYear, numberingMode: 'manual_only', kindCodes: ['incoming_letter', 'outgoing_letter'], isActive: true },
      ]) },
    });
    const user = userEvent.setup();
    renderWithApp(<NomenclatureTab />);
    await user.click(await screen.findByTitle('Создать документ с особым номером'));
    expect(await screen.findByLabelText('Литера')).toBeInTheDocument();
    await user.click(screen.getByRole('combobox', { name: 'Сценарий' }));
    expect(await screen.findByText('Литерный номер без сдвига', { selector: '.ant-select-item-option-content' })).toBeInTheDocument();
    expect(screen.queryByText('Встраивание со сдвигом')).not.toBeInTheDocument();
  });

  test('requires a kind for an administrative draft in a shared case', async () => {
    const createDraft = vi.fn().mockResolvedValue({ id: 'draft-1' });
    installWailsMock({
      NomenclatureService: { GetAll: vi.fn().mockResolvedValue([
        { id: 'shared', name: 'Переписка', index: '01', year: currentYear, kindCodes: ['incoming_letter', 'outgoing_letter'], nextNumber: 8, isActive: true },
      ]) },
      DocumentRegistrationService: { CreateAdminDraft: createDraft },
    });
    const user = userEvent.setup();
    renderWithApp(<NomenclatureTab />);
    await user.click(await screen.findByTitle('Создать документ с особым номером'));
    const submit = await screen.findByRole('button', { name: 'Создать черновик' });
    await user.click(submit);
    expect(await screen.findByText('Выберите вид документа')).toBeInTheDocument();
    expect(createDraft).not.toHaveBeenCalled();
    await user.click(screen.getByRole('combobox', { name: 'Вид документа' }));
    await user.click(await screen.findByText('Исходящее письмо', { selector: '.ant-select-item-option-content' }));
    await user.click(submit);
    await waitFor(() => expect(createDraft).toHaveBeenCalledWith('outgoing_letter', expect.objectContaining({
      nomenclatureId: 'shared', adminNumberOverride: expect.objectContaining({ number: 8 }),
    })));
  });

  test('reuses a draft key after a lost response and creates a new key when reopened', async () => {
    const createDraft = vi.fn().mockRejectedValueOnce(new Error('response lost')).mockResolvedValue({ id: 'draft-1' });
    installWailsMock({
      NomenclatureService: { GetAll: vi.fn().mockResolvedValue([
        { id: 'case-1', name: 'Incoming', index: '01', year: currentYear, kindCodes: ['incoming_letter'], nextNumber: 7, isActive: true },
      ]) },
      DocumentRegistrationService: { CreateAdminDraft: createDraft },
    });
    const user = userEvent.setup();
    renderWithApp(<NomenclatureTab />);
    const open = await screen.findByTitle('Создать документ с особым номером');
    await user.click(open);
    const submit = await screen.findByRole('button', { name: 'Создать черновик' });
    await user.click(submit);
    await waitFor(() => expect(createDraft).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(submit).not.toHaveClass('ant-btn-loading'));
    await user.click(submit);
    await waitFor(() => expect(createDraft).toHaveBeenCalledTimes(2));
    expect(createDraft.mock.calls[0]).toEqual(createDraft.mock.calls[1]);
    expect(createDraft).toHaveBeenCalledWith('incoming_letter', expect.objectContaining({
      nomenclatureId: 'case-1',
      idempotencyKey: '11111111-1111-4111-8111-111111111111',
      adminNumberOverride: expect.objectContaining({ mode: 'insert_shift', number: 7 }),
    }));

    expect(await screen.findByText('Черновик документа создан')).toBeInTheDocument();
    await user.click(open);
    await user.click(await screen.findByRole('button', { name: 'Создать черновик' }));
    await waitFor(() => expect(createDraft).toHaveBeenCalledTimes(3));
    expect(createDraft.mock.calls[2][1].idempotencyKey).not.toBe(createDraft.mock.calls[1][1].idempotencyKey);
  });

  test('outgoing form enforces required fields and manual numbering', async () => {
    installWailsMock({ DocumentPeopleService: { List: vi.fn().mockResolvedValue([]) } });
    const onFinish = vi.fn();
    const Harness = () => {
      const [form] = Form.useForm();
      return <>
        <OutgoingLetterDocumentForm
          form={form}
          isEdit={false}
          onFinish={onFinish}
          nomenclatures={[]}
          docTypes={[]}
          orgOptionsRecipient={[]}
          selectedRegisterNomenclature={{ numberingMode: 'manual_only' }}
          onRecipientOrgSearch={vi.fn()}
        />
        <Button onClick={() => form.submit()}>submit document</Button>
      </>;
    };
    const user = userEvent.setup();
    renderWithApp(<Harness />);

    expect(screen.getByLabelText(/Регистрационный номер/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'submit document' }));
    expect(await screen.findByText('Выберите дело')).toBeInTheDocument();
    expect(onFinish).not.toHaveBeenCalled();
  });
});

test('incoming letter offers contacts only for the selected correspondent organization', async () => {
    const { default: IncomingLetterDocumentForm } = await import('../../src/components/documentForms/IncomingLetterDocumentForm');
    const list = vi.fn().mockResolvedValue([]);
    installWailsMock({ DocumentPeopleService: { List: list } });
    const Harness = () => {
        const [form] = Form.useForm();
        return <>
            <IncomingLetterDocumentForm form={form} isEdit onFinish={vi.fn()} nomenclatures={[]} docTypes={[]}
                executorOptions={[]} orgOptionsSender={[]} onSenderOrgSearch={vi.fn()} onExecutorSearch={vi.fn()} />
            <Button onClick={() => form.setFieldsValue({ correspondents: [{ correspondentName: 'Первая' }] })}>Одна организация</Button>
            <Button onClick={() => form.setFieldsValue({ correspondents: [{ correspondentName: 'Первая' }, { correspondentName: 'Вторая' }] })}>Две организации</Button>
        </>;
    };
    const user = userEvent.setup();
    renderWithApp(<Harness />);
    await user.click(screen.getByText('Одна организация'));
    await waitFor(() => expect(list).toHaveBeenCalledWith('contacts', 'Первая'));
    await user.click(screen.getByText('Две организации'));
    expect(screen.getByLabelText('Подписант')).toBeDisabled();
    await user.click(screen.getByLabelText('Организация подписанта'));
    await user.click(await screen.findByText('Вторая', { selector: '.ant-select-item-option-content' }));
    await waitFor(() => expect(list).toHaveBeenCalledWith('contacts', 'Вторая'));
    expect(screen.getByLabelText('Подписант')).toBeEnabled();
});

test('a case without an index shows its complete name and permits wrapping in the dropdown', async () => {
    const { NomenclatureField } = await import('../../src/components/documentForms/formBlocks');
    const name = 'Обращения граждан по вопросам предоставления мер социальной поддержки';
    renderWithApp(<Form><NomenclatureField items={[{ id: 'case-1', index: '', name }]} /></Form>);
    const user = userEvent.setup();
    await user.click(screen.getByRole('combobox', { name: 'Дело' }));
    const optionText = await screen.findByText(name);
    expect(optionText).toHaveStyle({ whiteSpace: 'normal', overflowWrap: 'anywhere' });
    await user.click(optionText);
    expect(screen.getByRole('combobox', { name: 'Дело' }).closest('[title]')).toHaveAttribute('title', name);
});

test('outgoing letter accepts an executor absent from the directory', async () => {
    const search = vi.fn().mockResolvedValue([]);
    installWailsMock({
        DocumentPeopleService: { List: vi.fn().mockResolvedValue([]) },
        ReferenceService: { SearchResolutionExecutors: search },
    });
    const Harness = () => {
        const [form] = Form.useForm();
        const value = Form.useWatch('senderExecutor', form);
        return <>
            <OutgoingLetterDocumentForm form={form} isEdit onFinish={vi.fn()} nomenclatures={[]}
                docTypes={[]} orgOptionsRecipient={[]} onRecipientOrgSearch={vi.fn()} />
            <output>{value}</output>
        </>;
    };
    const user = userEvent.setup();
    renderWithApp(<Harness />);
    await user.type(screen.getByLabelText('Исполнитель письма'), 'Иванов');
    await user.tab();
    await waitFor(() => expect(search).toHaveBeenCalledWith('Иванов'));
    expect(screen.getByRole('status')).toHaveTextContent('Иванов');
});

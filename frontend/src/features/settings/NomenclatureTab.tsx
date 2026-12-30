import React, { useEffect, useMemo, useRef, useState } from 'react';
import { App, Button, DatePicker, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Switch, Table, Tag } from 'antd';
import { DeleteOutlined, EditOutlined, FileAddOutlined, PlusOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import locale from 'antd/es/date-picker/locale/ru_RU';
import { DOCUMENT_KIND_INCOMING_LETTER, getDocumentKindLabel, getDocumentKindMeta } from '../../constants/documentKinds';
import { useCurrentAccessSummary } from '../../hooks/useCurrentAccessSummary';
import { useLatestRequest } from '../../hooks/useLatestRequest';
import { useOrganizationDay } from '../../hooks/useOrganizationDay';
import { useDocumentCommandKey } from '../../hooks/useDocumentCommandKey';
import { formatAppError } from '../../utils/appError';
import { confirmDiscardFormChanges } from '../../utils/dirtyForm';
import { dto } from '../../../wailsjs/go/models';

const NomenclatureTab: React.FC = () => {
  const { message, modal } = App.useApp();
  const [listRevision, setListRevision] = useState(0);
  const [data, setData] = useState<dto.Nomenclature[]>([]);
  const [loading, setLoading] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [editItem, setEditItem] = useState<dto.Nomenclature | null>(null);
  const [adminCreateModalOpen, setAdminCreateModalOpen] = useState(false);
  const [adminCreateItem, setAdminCreateItem] = useState<dto.Nomenclature | null>(null);
  const [adminCreateLoading, setAdminCreateLoading] = useState(false);
  const adminCreateSubmitting = useRef(false);
  const { getKey: getAdminCreateKey, reset: resetAdminCreateCommand } = useDocumentCommandKey();
  const [form] = Form.useForm();
  const numberingMode = Form.useWatch('numberingMode', form);
  const indexed = numberingMode === 'index_and_number';
  const [adminCreateForm] = Form.useForm();
  const organizationDay = useOrganizationDay();
  const currentYear = Number(organizationDay.slice(0, 4));
  const [selectedYear, setSelectedYear] = useState<number>();
  const filterYear = selectedYear ?? currentYear;
  const years = useMemo(() => [...new Set(data.map(item => item.year))].sort((a, b) => a - b), [data]);
  const visibleCases = useMemo(() => data.filter(item => item.year === filterYear), [data, filterYear]);
  const { kinds: allDocumentKinds } = useCurrentAccessSummary();

  const { run: runLatestList } = useLatestRequest();
  useEffect(() => {
    setLoading(true);
    void runLatestList(async () => {
      const { GetAll } = await import('../../../wailsjs/go/services/NomenclatureService');
      return GetAll(0, '');
    }, {
      onSuccess: (items) => {
        const cases = items || [];
        setData(cases);
        setSelectedYear(year => cases.some(item => item.year === year) ? year : undefined);
      },
      onError: (error) => message.error(formatAppError(error)),
      onSettled: () => setLoading(false),
    });
  }, [currentYear, listRevision, message, runLatestList]);

  const onSave = async (values: any) => {
    if (loading) {
      return;
    }
    setLoading(true);
    try {
      if (editItem) {
        const { Update } = await import('../../../wailsjs/go/services/NomenclatureService');
        await Update(editItem.id, values.name, values.index || '', values.year, values.kindCodes, indexed ? values.separator : '', values.numberingMode, values.isActive);
      } else {
        const { Create } = await import('../../../wailsjs/go/services/NomenclatureService');
        const startNumber = typeof values.nextNumber === 'number' ? values.nextNumber : 1;
        await Create(values.name, values.index || '', values.year, values.kindCodes, indexed ? values.separator : '', values.numberingMode, startNumber);
      }
      message.success(editItem ? 'Правило нумерации обновлено' : 'Правило нумерации создано');
      setModalOpen(false);
      form.resetFields();
      setEditItem(null);
      setListRevision((revision) => revision + 1);
    } catch (error: unknown) {
      message.error(formatAppError(error));
    } finally {
      setLoading(false);
    }
  };

  const onDelete = async (id: string) => {
    if (loading) {
      return;
    }
    setLoading(true);
    try {
      const { Delete } = await import('../../../wailsjs/go/services/NomenclatureService');
      await Delete(id);
      message.success('Правило нумерации удалено');
      setListRevision((revision) => revision + 1);
    } catch (error: unknown) {
      message.error(formatAppError(error));
    } finally {
      setLoading(false);
    }
  };

  const openAdminCreate = (record: dto.Nomenclature) => {
    resetAdminCreateCommand();
    setAdminCreateItem(record);
    adminCreateForm.resetFields();
    adminCreateForm.setFieldsValue({
      kindCode: record.kindCodes.length === 1 ? record.kindCodes[0] : undefined,
      mode: record.numberingMode === 'manual_only' ? 'literal' : 'insert_shift',
      number: record.nextNumber || 1,
      suffix: '',
      registrationDate: dayjs(organizationDay),
    });
    setAdminCreateModalOpen(true);
  };

  const onAdminCreate = async (values: any) => {
    if (!adminCreateItem || adminCreateSubmitting.current) {
      return;
    }
    adminCreateSubmitting.current = true;
    setAdminCreateLoading(true);
    try {
      const { CreateAdminDraft } = await import('../../../wailsjs/go/services/DocumentRegistrationService');
      const payload = {
        nomenclatureId: adminCreateItem.id,
        registrationDate: values.registrationDate?.format('YYYY-MM-DD') || '',
        adminNumberOverride: {
          mode: values.mode,
          number: values.number,
          suffix: values.mode === 'literal' ? values.suffix || '' : '',
        },
      };
      await CreateAdminDraft(values.kindCode, dto.AdminDraftCreateRequest.createFrom({
        ...payload,
        idempotencyKey: getAdminCreateKey(values.kindCode, payload),
      }));
      resetAdminCreateCommand();
      message.success('Черновик документа создан');
      setAdminCreateModalOpen(false);
      setAdminCreateItem(null);
      adminCreateForm.resetFields();
      setListRevision((revision) => revision + 1);
    } catch (error: unknown) {
      message.error(formatAppError(error));
    } finally {
      adminCreateSubmitting.current = false;
      setAdminCreateLoading(false);
    }
  };

  const columns = [
    { title: 'Индекс', dataIndex: 'index', key: 'index', width: 100 },
    { title: 'Наименование', dataIndex: 'name', key: 'name' },
    { title: 'Год', dataIndex: 'year', key: 'year', width: 80 },
    {
      title: 'Виды документов', dataIndex: 'kindCodes', key: 'kindCodes', width: 180,
      render: (codes: string[]) => (
        <Space size={4} wrap>
          {codes.map(code => (
            <Tag key={code} color={getDocumentKindMeta(code)?.color || 'blue'}>{getDocumentKindLabel(code)}</Tag>
          ))}
        </Space>
      ),
    },
    { title: 'Разделитель', dataIndex: 'separator', key: 'separator', width: 110 },
    {
      title: 'Нумерация', dataIndex: 'numberingMode', key: 'numberingMode', width: 160,
      render: (value: string) => (
        <Tag>
          {value === 'manual_only' ? 'Вручную' : value === 'number_only' ? 'Только номер' : 'Индекс + номер'}
        </Tag>
      ),
    },
    { title: 'След. номер', dataIndex: 'nextNumber', key: 'nextNumber', width: 100, render: (value: number, item: { numberingMode: string }) => item.numberingMode === 'manual_only' ? '—' : value },
    {
      title: 'Активно', dataIndex: 'isActive', key: 'isActive', width: 80,
      render: (value: boolean) => value ? <Tag color="green">Да</Tag> : <Tag color="red">Нет</Tag>,
    },
    {
      title: 'Действия', key: 'actions', width: 100,
      render: (_: any, record: dto.Nomenclature) => (
        <Space>
          <Button size="small" title="Редактировать правило нумерации" icon={<EditOutlined />} onClick={() => {
            setEditItem(record);
            form.setFieldsValue(record);
            setModalOpen(true);
          }} />
          <Button
            size="small"
            title={record.isActive ? 'Создать документ с особым номером' : 'Дело не активно'}
            icon={<FileAddOutlined />}
            disabled={!record.isActive}
            onClick={() => openAdminCreate(record)}
          />
          <Popconfirm
            title={`Удалить дело «${record.name}» за ${record.year} год?`}
            description="Это действие нельзя отменить. Новые документы больше не будут использовать это правило."
            okText="Удалить"
            cancelText="Отмена"
            okButtonProps={{ danger: true, loading }}
            onConfirm={() => onDelete(record.id)}
          >
            <Button size="small" title="Удалить правило нумерации" icon={<DeleteOutlined />} danger loading={loading} />
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <div>
      <Space style={{ marginBottom: 16 }}>
        <Select aria-label="Год дела" value={filterYear} onChange={(year) => setSelectedYear(year === currentYear ? undefined : year)} style={{ width: 100 }}>
          {years.map((year) => (
            <Select.Option key={year} value={year}>{year}</Select.Option>
          ))}
        </Select>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => {
          setEditItem(null);
          form.resetFields();
          form.setFieldsValue({ year: currentYear, kindCodes: [DOCUMENT_KIND_INCOMING_LETTER], separator: '/', numberingMode: 'index_and_number', nextNumber: 1 });
          setModalOpen(true);
        }}>Добавить</Button>
      </Space>

      <Table columns={columns} dataSource={visibleCases} rowKey="id" loading={loading} size="small" pagination={false} />

      <Modal
        title={editItem ? 'Редактировать дело' : 'Новое дело'}
        open={modalOpen}
        onCancel={() => confirmDiscardFormChanges(modal, form, () => {
          setModalOpen(false);
          setEditItem(null);
          form.resetFields();
        })}
        onOk={() => form.submit()}
        confirmLoading={loading}
      >
        <Form form={form} layout="vertical" onFinish={onSave}>
          <Form.Item name="numberingMode" label="Режим нумерации" rules={[{ required: true }]}>
            <Select>
              <Select.Option value="index_and_number">Индекс + номер</Select.Option>
              <Select.Option value="number_only">Только номер</Select.Option>
              <Select.Option value="manual_only">Номер вводится вручную</Select.Option>
            </Select>
          </Form.Item>
          <Form.Item name="index" label="Индекс" rules={[{ required: indexed, whitespace: true }]}>
            <Input placeholder="01-01" />
          </Form.Item>
          <Form.Item name="name" label="Наименование" rules={[{ required: true }]}>
            <Input placeholder="Входящая корреспонденция" />
          </Form.Item>
          <Form.Item name="year" label="Год" rules={[{ required: true }]}>
            <InputNumber min={1} precision={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item
            name="kindCodes"
            label="Виды документов"
            rules={[{ required: true, type: 'array', min: 1, message: 'Выберите хотя бы один вид документа' }]}
            extra="Нумерация общая для всех выбранных видов. Подразделения с доступом к делу смогут читать документы всех этих видов."
          >
            <Select mode="multiple" optionFilterProp="children">
              {allDocumentKinds.map((kind) => (
                <Select.Option key={kind.code} value={kind.code}>{kind.label}</Select.Option>
              ))}
            </Select>
          </Form.Item>
          <Form.Item hidden={!indexed} name="separator" label="Разделитель" rules={[{ required: indexed, whitespace: true }]}>
            <Input maxLength={10} placeholder="/" />
          </Form.Item>

          {!editItem && numberingMode !== 'manual_only' && (
            <Form.Item name="nextNumber" label="Начать нумерацию с номера" rules={[{ required: true }]}>
              <InputNumber min={1} precision={0} style={{ width: '100%' }} />
            </Form.Item>
          )}
          {editItem && (
            <Form.Item name="isActive" label="Активно" valuePropName="checked">
              <Switch />
            </Form.Item>
          )}
        </Form>
      </Modal>

      <Modal
        title={adminCreateItem ? `Создать документ: ${adminCreateItem.index || adminCreateItem.name}` : 'Создать документ'}
        open={adminCreateModalOpen}
        onCancel={() => {
          if (adminCreateSubmitting.current) return;
          setAdminCreateModalOpen(false);
          setAdminCreateItem(null);
          adminCreateForm.resetFields();
        }}
        onOk={() => adminCreateForm.submit()}
        okText="Создать черновик"
        confirmLoading={adminCreateLoading}
      >
        <Form form={adminCreateForm} layout="vertical" onFinish={onAdminCreate}>
          <Form.Item name="kindCode" label="Вид документа" rules={[{ required: true, message: 'Выберите вид документа' }]}>
            <Select
              disabled={adminCreateItem?.kindCodes.length === 1}
              options={adminCreateItem?.kindCodes.map(code => ({ value: code, label: getDocumentKindLabel(code) }))}
            />
          </Form.Item>
          <Form.Item name="mode" label="Сценарий" rules={[{ required: true }]}
            extra={adminCreateItem && adminCreateItem.numberingMode !== 'manual_only' && adminCreateItem.kindCodes.length > 1 ? 'При встраивании сдвигаются номера всех видов документов этого дела.' : undefined}
          >
            <Select>
              {adminCreateItem?.numberingMode !== 'manual_only' && (
                <Select.Option value="insert_shift">Встраивание со сдвигом</Select.Option>
              )}
              <Select.Option value="literal">Литерный номер без сдвига</Select.Option>
            </Select>
          </Form.Item>
          <Form.Item name="number" label="Номер" rules={[{ required: true }]}>
            <InputNumber min={1} precision={0} style={{ width: '100%' }} />
          </Form.Item>
          <Form.Item name="registrationDate" label="Дата регистрации" rules={[{ required: true }]}>
            <DatePicker style={{ width: '100%' }} format="DD.MM.YYYY" locale={locale} />
          </Form.Item>
          <Form.Item noStyle shouldUpdate={(prev, next) => prev.mode !== next.mode}>
            {({ getFieldValue }) => (
              getFieldValue('mode') === 'literal' ? (
                <Form.Item name="suffix" label="Литера" rules={[{ required: true, message: 'Укажите литеру' }]}>
                  <Input maxLength={10} placeholder="А" />
                </Form.Item>
              ) : null
            )}
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
};

export default NomenclatureTab;

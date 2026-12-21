import dayjs, { type Dayjs } from 'dayjs';
import React, { useCallback, useEffect, useState } from 'react';
import { App, Button, Checkbox, DatePicker, Collapse, Form, Input, Modal, Row, Col, Select, Space, Switch, Table, Tag, Typography } from 'antd';
import { EditOutlined, KeyOutlined, PlusOutlined } from '@ant-design/icons';
import { UserNameFields, type UserNameValues } from '../../components/UserNameFields';
import { dto, models } from '../../../wailsjs/go/models';
import { useCurrentAccessSummary } from '../../hooks/useCurrentAccessSummary';
import { formatAppError } from '../../utils/appError';
import { confirmDiscardFormChanges } from '../../utils/dirtyForm';

type UserFormValues = UserNameValues & {
  birthDate?: Dayjs | null;
  login: string;
  password?: string;
  departmentId: string;
  isActive: boolean;
  isDocumentParticipant: boolean;
  systemPermissions?: string[];

  documentAccess?: Record<string, { actions: string[] }>;
};

const UsersTab: React.FC = () => {
  const { message, modal } = App.useApp();
  const [data, setData] = useState<dto.User[]>([]);
  const [departments, setDepartments] = useState<any[]>([]);
  const [loading, setLoading] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [passwordModalOpen, setPasswordModalOpen] = useState(false);
  const [editItem, setEditItem] = useState<dto.User | null>(null);
  const [documentAccessCollapseKeys, setDocumentAccessCollapseKeys] = useState<string[]>([]);
  const [form] = Form.useForm<UserFormValues>();
  const { kinds: allDocumentKinds } = useCurrentAccessSummary();

  const documentActionOptions = [
    { value: 'register', label: 'Регистрация и редактирование' },
    { value: 'control_deadlines', label: 'Контроль сроков' },
  ];

  const buildEmptyDocumentAccess = () => (
    allDocumentKinds.reduce((acc: Record<string, { actions: string[] }>, kind) => {
      acc[kind.code] = { actions: [] };
      return acc;
    }, {})
  );

  const buildDocumentAccessFormValue = (profile?: any) => {
    const result = buildEmptyDocumentAccess();

    for (const permission of profile?.permissions || []) {
      if (!permission?.isAllowed || !result[permission.kindCode]) {
        continue;
      }
      result[permission.kindCode].actions.push(permission.action);
    }
    return result;
  };

  const buildSystemPermissionsFormValue = (profile?: any) => (
    (profile?.systemPermissions || [])
      .filter((permission: any) => permission?.isAllowed)
      .filter((permission: any) => ['admin','references','full_statistics','full_reports'].includes(permission.permission))
      .map((permission: any) => permission.permission)
  );

  const buildAccessRequest = (userId: string, values: any) => {
    const documentAccess = values.documentAccess || {};
    const systemPermissions = (values.systemPermissions || [])
      .map((permission: string) => ({ permission, isAllowed: true }));
    const permissions: any[] = [];

    Object.entries(documentAccess).forEach(([kindCode, config]: [string, any]) => {
      for (const action of config?.actions || []) {
        permissions.push({ kindCode, action, isAllowed: true });
      }
    });

    return models.UpdateUserDocumentAccessRequest.createFrom({
      userId,
      systemPermissions,
      permissions,
    });
  };

  const openCreateModal = () => {
    setEditItem(null);
    setDocumentAccessCollapseKeys([]);
    form.resetFields();
    form.setFieldsValue({ documentAccess: buildEmptyDocumentAccess(), systemPermissions: [], noPatronymic: false, patronymic: '', isActive: true, isDocumentParticipant: false });
    setModalOpen(true);
  };

  const openEditModal = async (record: dto.User) => {
    setEditItem(record);
    setDocumentAccessCollapseKeys([]);
    form.resetFields();
    form.setFieldsValue({ login: record.login, birthDate: record.birthDate ? dayjs(record.birthDate) : null, position: record.position, lastName: record.lastName, firstName: record.firstName, patronymic: record.patronymic, noPatronymic: record.noPatronymic, isActive: record.isActive, departmentId: record.department?.id, documentAccess: buildEmptyDocumentAccess(), systemPermissions: [], isDocumentParticipant: record.isDocumentParticipant });
    setModalOpen(true);

    try {
      const { GetUserAccessProfile } = await import('../../../wailsjs/go/services/DocumentAccessAdminService');
      const profile = await GetUserAccessProfile(record.id);
      form.setFieldsValue({
        systemPermissions: buildSystemPermissionsFormValue(profile),
        documentAccess: buildDocumentAccessFormValue(profile),

      });
    } catch (error: unknown) {
      message.error(formatAppError(error));
    }
  };

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const { GetAllUsers } = await import('../../../wailsjs/go/services/UserService');
      const { GetAllDepartments } = await import('../../../wailsjs/go/services/DepartmentService');

      const [users, deps] = await Promise.all([GetAllUsers(), GetAllDepartments()]);
      setData(users || []);
      setDepartments(deps || []);
    } catch (error: unknown) {
      message.error(formatAppError(error));
    } finally {
      setLoading(false);
    }
  }, [message]);

  useEffect(() => { void load(); }, [load]);

  const onSave = async (values: UserFormValues) => {
    if (loading) {
      return;
    }
    setLoading(true);
    try {
      const { UpdateUserAccessProfile } = await import('../../../wailsjs/go/services/DocumentAccessAdminService');
      let generatedTemporaryPassword = '';

      if (editItem) {
        const { UpdateUser } = await import('../../../wailsjs/go/services/UserService');
        await UpdateUser({
          id: editItem.id,
          login: values.login,
          position: values.position || '',
          birthDate: values.birthDate?.format('YYYY-MM-DD') ?? '',
          lastName: values.lastName,
          firstName: values.firstName,
          patronymic: values.noPatronymic ? '' : (values.patronymic || ''),
          noPatronymic: !!values.noPatronymic,
          isActive: values.isActive,
          departmentId: values.departmentId,
          isDocumentParticipant: !!values.isDocumentParticipant,
        });
        await UpdateUserAccessProfile(buildAccessRequest(editItem.id, values));
      } else {
        const { CreateUser } = await import('../../../wailsjs/go/services/UserService');
        const createdUser = await CreateUser({
          login: values.login,
          position: values.position || '',
          password: values.password || '',
          birthDate: values.birthDate?.format('YYYY-MM-DD') ?? '',
          lastName: values.lastName,
          firstName: values.firstName,
          patronymic: values.noPatronymic ? '' : (values.patronymic || ''),
          noPatronymic: !!values.noPatronymic,
          departmentId: values.departmentId,
          isDocumentParticipant: !!values.isDocumentParticipant,
        });
        await UpdateUserAccessProfile(buildAccessRequest(createdUser.id, values));
        generatedTemporaryPassword = createdUser.temporaryPassword || '';
      }
      message.success(editItem ? 'Пользователь обновлён' : 'Пользователь создан');
      if (!editItem && generatedTemporaryPassword) {
        modal.info({
          title: 'Временный пароль',
          content: (
            <Space orientation="vertical" size="small">
              <Typography.Text>
                Передайте пользователю временный пароль. При первом входе система потребует его сменить.
              </Typography.Text>
              <Typography.Text copyable code>
                {generatedTemporaryPassword}
              </Typography.Text>
            </Space>
          ),
          okText: 'Готово',
        });
      }
      setModalOpen(false);
      form.resetFields();
      setEditItem(null);
      await load();
    } catch (error: unknown) {
      message.error(formatAppError(error));
    } finally {
      setLoading(false);
    }
  };

  const onPasswordReset = async () => {
    if (loading) {
      return;
    }
    setLoading(true);
    try {
      const { ResetPassword } = await import('../../../wailsjs/go/services/UserService');
      if (!editItem) return;
      const temporaryPassword = await ResetPassword(editItem.id);
      setPasswordModalOpen(false);
      setEditItem(null);
      modal.info({
        title: 'Временный пароль',
        content: (
          <Space orientation="vertical" size="small">
            <Typography.Text>
              Передайте пользователю временный пароль. При следующем входе система потребует его сменить.
            </Typography.Text>
            <Typography.Text copyable code>{temporaryPassword}</Typography.Text>
          </Space>
        ),
        okText: 'Готово',
      });
    } catch (error: unknown) {
      message.error(formatAppError(error));
    } finally {
      setLoading(false);
    }
  };

  const systemPermissionLabels: Record<string, string> = {
    admin: 'Администратор',
    references: 'Справочники',
    full_reports: 'Полные отчёты',
    full_statistics: 'Полная статистика',
  };

  const isBruteforceLocked = (user: any) => !user?.isActive && (user?.failedLoginAttempts || 0) >= 5;

  const compactUserFormItemStyle = { marginBottom: 12 };

  const columns = [
    { title: 'Логин', dataIndex: 'login', key: 'login', width: 150 },
    { title: 'ФИО', dataIndex: 'fullName', key: 'fullName' },
    {
      title: 'Подразделение', dataIndex: 'department', key: 'department',
      render: (dep: any) => dep?.name || '-',
    },
    {
      title: 'Системные права', dataIndex: 'systemPermissions', key: 'systemPermissions',
      render: (permissions: string[]) => (permissions || []).map((permission) => (
        <Tag key={permission} color={permission === 'admin' ? 'red' : 'blue'}>
          {systemPermissionLabels[permission] || permission}
        </Tag>
      )),
    },
    {
      title: 'Статус', key: 'status', width: 220,
      render: (_: any, record: any) => {
        if (isBruteforceLocked(record)) {
          return (
            <Space orientation="vertical" size={4}>
              <Tag color="volcano">Заблокирован</Tag>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                5 ошибок входа подряд
              </Typography.Text>
            </Space>
          );
        }

        return record.isActive
          ? <Tag color="green">Активен</Tag>
          : <Tag color="red">Отключен вручную</Tag>;
      },
    },
    {
      title: 'Действия', key: 'actions', width: 120,
      render: (_: any, record: any) => (
        <Space>
          <Button size="small" title="Редактировать пользователя" icon={<EditOutlined />} onClick={() => { void openEditModal(record); }} />
          <Button size="small" title="Сбросить пароль пользователя" icon={<KeyOutlined />} onClick={() => {
            setEditItem(record);
            setPasswordModalOpen(true);
          }} />
        </Space>
      ),
    },
  ];

  return (
    <div>
      <Button type="primary" icon={<PlusOutlined />} onClick={openCreateModal} style={{ marginBottom: 16 }}>Новый пользователь</Button>

      <Table columns={columns} dataSource={data} rowKey="id" loading={loading} size="small" pagination={false} />

      <Typography.Text type="secondary" style={{ marginTop: 8, display: 'block' }}>
        Пользователь со статусом «Заблокирован» был деактивирован автоматически после 5 неверных попыток входа.
        Для восстановления откройте его карточку и снова включите флаг «Активен».
      </Typography.Text>

      <Modal
        title={editItem ? 'Редактировать пользователя' : 'Новый пользователь'}
        open={modalOpen}
        onCancel={() => confirmDiscardFormChanges(modal, form, () => {
          setModalOpen(false);
          setEditItem(null);
          setDocumentAccessCollapseKeys([]);
          form.resetFields();
        })}
        onOk={() => form.submit()}
        width={1100}
        confirmLoading={loading}
        styles={{ body: { maxHeight: '70vh', overflowY: 'auto', overflowX: 'hidden' } }}
      >
        <Form form={form} layout="vertical" onFinish={onSave} style={{ overflowX: 'hidden' }}>
          <Row gutter={24} align="top" wrap style={{ marginInline: 0 }}>
            <Col xs={24} lg={10}>
              <Typography.Title level={5} style={{ marginBottom: 12 }}>Сведения о пользователе</Typography.Title>
              <Form.Item name="login" label="Логин" rules={[{ required: true }]} style={compactUserFormItemStyle}>
                <Input />
              </Form.Item>
              {!editItem && (
                <Form.Item
                  name="password"
                  label="Временный пароль"
                  rules={[{ min: 8, message: 'Минимум 8 символов' }]}
                  style={compactUserFormItemStyle}
                >
                  <Input.Password placeholder="Сгенерировать автоматически" />
                </Form.Item>
              )}
              <UserNameFields itemStyle={compactUserFormItemStyle} />
              <Form.Item name="birthDate" label="Дата рождения" style={compactUserFormItemStyle}>
                <DatePicker format="DD.MM.YYYY" style={{ width: '100%' }} placeholder="ДД.ММ.ГГГГ" />
              </Form.Item>
              <Form.Item name="departmentId" label="Подразделение" rules={[{ required: true }]} style={compactUserFormItemStyle}>
                <Select
                  showSearch
                  optionFilterProp="children"
                >
                  {departments.map((department) => (
                    <Select.Option key={department.id} value={department.id}>{department.name}</Select.Option>
                  ))}
                </Select>
              </Form.Item>
              <Form.Item name="isDocumentParticipant" label="Можно назначать исполнителем" valuePropName="checked" style={compactUserFormItemStyle}>
                <Switch />
              </Form.Item>
              {editItem && (
                <>
                  {isBruteforceLocked(editItem) && (
                    <Typography.Text type="warning" style={{ display: 'block', marginBottom: 12 }}>
                      Пользователь автоматически заблокирован после 5 неверных попыток входа. Включение флага «Активен» разблокирует его и сбросит счетчик ошибок.
                    </Typography.Text>
                  )}
                  <Form.Item name="isActive" label="Активен" valuePropName="checked" style={compactUserFormItemStyle}>
                    <Switch />
                  </Form.Item>
                </>
              )}
            </Col>
            <Col xs={24} lg={14}>
              <Typography.Title level={5} style={{ marginBottom: 8 }}>Права доступа</Typography.Title>
              <Form.Item name="systemPermissions" label="Системные права" style={{ marginBottom: 8 }}>
                <Checkbox.Group options={[
                  { label: 'Администратор', value: 'admin' },
                  { label: 'Справочники', value: 'references' },
                  { label: 'Полные отчёты', value: 'full_reports' },
                  { label: 'Полная статистика', value: 'full_statistics' },
                ]} />
              </Form.Item>
              <Typography.Title level={5} style={{ marginTop: 0, marginBottom: 6 }}>Права на документы</Typography.Title>
              <Collapse
                ghost
                size="small"
                activeKey={documentAccessCollapseKeys}
                onChange={(keys) => setDocumentAccessCollapseKeys(Array.isArray(keys) ? keys.map(String) : [String(keys)])}
                style={{ marginTop: 0 }}
                items={allDocumentKinds.map((kind) => ({
                  key: kind.code,
                  label: kind.label,
                  forceRender: true,
                  children: (
                    <Form.Item
                      name={['documentAccess', kind.code, 'actions']}
                      style={{ marginBottom: 0 }}
                    >
                      <Checkbox.Group options={documentActionOptions} />
                    </Form.Item>
                  ),
                }))}
              />
            </Col>
          </Row>
        </Form>
      </Modal>

      <Modal
        title={`Сброс пароля пользователя ${editItem?.login}`}
        open={passwordModalOpen}
        onCancel={() => {
          setPasswordModalOpen(false);
          setEditItem(null);
        }}
        onOk={() => { void onPasswordReset(); }}
        width={400}
        confirmLoading={loading}
        okText="Сбросить пароль"
        cancelText="Отмена"
      >
        <Typography.Text>
          Текущий пароль и все активные сессии пользователя будут отозваны.
          Система сгенерирует временный пароль, который потребуется сменить при следующем входе.
        </Typography.Text>
      </Modal>
    </div>
  );
};

export default UsersTab;

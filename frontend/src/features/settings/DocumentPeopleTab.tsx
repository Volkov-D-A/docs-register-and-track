import { useState } from 'react';
import { App, Button, Form, Input, Modal, Popconfirm, Space, Table } from 'antd';
import { DeleteOutlined, EditOutlined } from '@ant-design/icons';
import { Delete, List, Save } from '../../../wailsjs/go/services/DocumentPeopleService';
import { useDirectoryCrud } from '../../hooks/useDirectoryCrud';
import { formatAppError } from '../../utils/appError';
import { dto } from '../../../wailsjs/go/models';

export function DocumentPeopleTab({ directory }: { directory: 'authors' | 'contacts' }) {
    const { message } = App.useApp();
    const [form] = Form.useForm();
    const [editing, setEditing] = useState<string | null>(null);
    const { data, execute, loading } = useDirectoryCrud({
        load: () => List(directory, ''),
        onError: error => message.error(formatAppError(error)),
    });
    function open(person?: dto.DocumentPerson) {
        setEditing(person?.id || '');
        form.setFieldsValue({ name: person?.name || '' });
    }
    return <>
        {directory === 'authors' && (
            <Space style={{ marginBottom: 16 }}>
                <Button type="primary" onClick={() => open()}>Добавить автора</Button>
            </Space>
        )}
        <Table rowKey="id" dataSource={data} loading={loading} columns={[
            ...(directory === 'contacts' ? [{ title: 'Организация', dataIndex: 'organization' }] : []),
            { title: 'ФИО', dataIndex: 'name' },
            { title: 'Действия', render: (_, person) =>
                <Space><Button aria-label="Изменить имя" icon={<EditOutlined />} onClick={() => open(person)} />
                    <Popconfirm title={`Удалить запись «${person.name}»?`} onConfirm={() => execute(() => Delete(directory, person.id))}>
                        <Button danger aria-label="Удалить запись" icon={<DeleteOutlined />} />
                    </Popconfirm>
                </Space> },
        ]} />
        <Modal open={editing !== null} title={editing ? 'Изменить имя' : 'Добавить автора'} forceRender
            onCancel={() => setEditing(null)} onOk={() => form.submit()} confirmLoading={loading}>
            <Form form={form} onFinish={async ({ name }) => {
                if (editing !== null && await execute(() => Save(directory, editing, name))) setEditing(null);
            }}>
                <Form.Item name="name" label="ФИО" rules={[{ required: true, whitespace: true }]}>
                    <Input maxLength={255} />
                </Form.Item>
            </Form>
        </Modal>
    </>;
}

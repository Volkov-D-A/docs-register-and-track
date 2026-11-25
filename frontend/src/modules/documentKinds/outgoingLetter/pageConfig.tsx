import { Button, Space, Tag, Tooltip } from 'antd';
import { EyeOutlined, EditOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import { isAdminDraft } from '../../../constants/adminDraft';
import { DOCUMENT_KIND_OUTGOING_LETTER } from '../../../constants/documentKinds';

type ColumnFactoryParams = {
    isExecutorOnly: boolean;
    openViewModal: (documentId: string) => void;
    onEdit: (record: any) => void;
};

export const outgoingLetterPageConfig = {
    kindCode: DOCUMENT_KIND_OUTGOING_LETTER,
    title: 'Исходящие документы',
    tableClassName: 'outgoing-documents-table',
    registerModalTitle: 'Регистрация исходящего документа',
    getEditModalTitle: () => 'Редактирование документа',
    registerInitialValues: { outgoingDate: dayjs(), pagesCount: 1, attachmentPagesCount: 0 },
    buildColumns: ({ isExecutorOnly, openViewModal, onEdit }: ColumnFactoryParams) => [
        {
            title: 'Номер / Дата',
            key: 'number',
            width: 140,
            render: (_: any, record: any) => (
                <div>
                    <div style={{ fontWeight: 600 }}>{record.outgoingNumber}</div>
                    <div style={{ fontSize: 12, color: 'var(--app-text-muted)' }}>
                        от {dayjs(record.outgoingDate).format('DD.MM.YYYY')}
                    </div>
                    {isAdminDraft(record) && <Tag color="gold" style={{ marginTop: 4 }}>Черновик</Tag>}
                </div>
            ),
        },
        {
            title: 'Получатель',
            key: 'recipient',
            width: '26%',
            render: (_: any, record: any) => (
                <div>
                    <div style={{ fontWeight: 600 }}>{record.recipientOrgName}</div>
                    <div style={{ fontSize: 13 }}>Адресат: {record.addressee}</div>
                </div>
            ),
        },
        {
            title: 'Содержание',
            key: 'content',
            width: '26%',
            render: (_: any, record: any) => (
                <div>
                    <div style={{ fontWeight: 500, whiteSpace: 'pre-wrap' }}>{record.content}</div>
                    <div style={{ fontSize: 13, color: 'var(--app-text-muted)' }}>{record.documentTypeId}</div>
                    <div style={{ fontSize: 12, color: 'var(--app-text-muted)' }}>
                        Листов: {record.pagesCount ?? 0}, приложение: {record.attachmentPagesCount ?? 0}
                    </div>
                </div>
            ),
        },
        {
            title: 'Исполнитель письма / Подписант',
            key: 'executor',
            width: '26%',
            render: (_: any, record: any) => (
                <div style={{ fontSize: 13 }}>
                    <div>Исполнитель письма: {record.senderExecutor}</div>
                    <div>Подписант: {record.senderSignatory}</div>
                </div>
            ),
        },
        {
            title: 'Действия',
            key: 'actions',
            width: 120,
            render: (_: any, record: any) => (
                <Space>
                    <Tooltip title="Просмотреть карточку документа">
                        <Button size="small" aria-label="Открыть документ" icon={<EyeOutlined />} onClick={() => openViewModal(record.id)} />
                    </Tooltip>
                    {!isExecutorOnly && (
                        <Tooltip title="Редактировать документ">
                            <Button size="small" aria-label="Редактировать документ" icon={<EditOutlined />} onClick={() => onEdit(record)} />
                        </Tooltip>
                    )}
                </Space>
            ),
        },
    ],
};

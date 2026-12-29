import { useEditNotices } from '../hooks/useDocumentEdits';
import React, { useCallback, useEffect, useState } from 'react';
import { Alert, App, Button, Modal, Spin, Tabs } from 'antd';
import DeadlineControls from '../features/deadlines/DeadlineControls';

import { LinksTab } from './DocumentLinks/LinksTab';
import DocumentComments from './DocumentComments';
import JournalList from './JournalList';
import RelatedDocumentModal from './RelatedDocumentModal';
import IncomingDocumentDetails from './documentDetails/IncomingDocumentDetails';
import OutgoingDocumentDetails from './documentDetails/OutgoingDocumentDetails';
import CitizenAppealDetails from './documentDetails/CitizenAppealDetails';
import AdministrativeOrderDetails from './documentDetails/AdministrativeOrderDetails';
import { useDraftLinkStore } from '../store/useDraftLinkStore';
import { getDocumentKindLabel, isAdministrativeOrderKind, isCitizenAppealKind, isIncomingKind } from '../constants/documentKinds';
import { useDocumentKindAccess } from '../hooks/useDocumentKindAccess';
import { useDocumentDetails } from '../hooks/useDocumentDetails';
import { formatAppError, normalizeAppError } from '../utils/appError';
import { emitUserEventsDocumentRead, onUserEventsReceived } from '../events/userEvents';
import { MarkDocumentRead } from '../../wailsjs/go/services/UserEventService';

interface DocumentViewModalProps {
    open: boolean;
    onCancel: () => void;
    documentId: string;
    documentKind: string;
}

const DocumentViewModal: React.FC<DocumentViewModalProps> = ({
    open,
    onCancel,
    documentId,
    documentKind,
}) => {
    const { message } = App.useApp();
    const { hasAction, kinds, loading: kindsLoading, ready: accessReady } = useDocumentKindAccess();
    const editNotice = useEditNotices(open && documentId ? [documentId] : [])[documentId];
    const [activeTab, setActiveTab] = useState('info');
    const [createRelatedModalOpen, setCreateRelatedModalOpen] = useState(false);

    const handleLoadError = useCallback((error: unknown) => {
        message.error(formatAppError(error, 'Ошибка загрузки документа'));
        const code = normalizeAppError(error).code;
        if (code === 'FORBIDDEN' || code === 'NOT_FOUND') onCancel();
    }, [message, onCancel]);

    const { data, loading, reload } = useDocumentDetails({
        open,
        documentId,
        onError: handleLoadError,
    });

    const markDocumentEventsRead = useCallback(async () => {
        if (!documentId) {
            return;
        }

        try {
            await MarkDocumentRead(documentId);
            emitUserEventsDocumentRead(documentId);
        } catch (error) {
            console.error('MarkDocumentRead error:', error);
        }
    }, [documentId]);

    useEffect(() => {
        if (open && documentId) {
            setActiveTab('info');
        }
    }, [documentId, documentKind, open]);

    useEffect(() => {
        if (!open || !documentId) {
            return;
        }

        void markDocumentEventsRead();
    }, [documentId, markDocumentEventsRead, open]);

    useEffect(() => {
        if (!open || !documentId) {
            return undefined;
        }

        return onUserEventsReceived((events) => {
            if (events.some((event) => !event.readAt && event.documentId === documentId)) {
                void markDocumentEventsRead();
            }
        });
    }, [documentId, markDocumentEventsRead, open]);

    const resolvedKindCode = data?.kindCode || documentKind;
    const isIncomingDocument = isIncomingKind(resolvedKindCode);
    const isCitizenAppealDocument = isCitizenAppealKind(resolvedKindCode);
    const isAdministrativeOrderDocument = isAdministrativeOrderKind(resolvedKindCode);
    const details = isIncomingDocument
        ? data?.incomingLetter
        : isCitizenAppealDocument
            ? data?.citizenAppeal
            : isAdministrativeOrderDocument
                ? data?.administrativeOrder
                : data?.outgoingLetter;

    const accessPending = !accessReady;

    const canManageLinks = accessReady && kinds.some((kind) => hasAction(kind.code, 'register'));
    const canRegister = accessReady && hasAction(resolvedKindCode, 'register');
    const creatableKinds = accessReady ? kinds.filter((kind) => hasAction(kind.code, 'register')) : [];

    const getNumber = () => data?.registrationNumber || '';

    const markOrderAcknowledged = async (personId: string) => {
        try {
            const { MarkAcknowledged } = await import('../../wailsjs/go/services/AdministrativeOrderService');
            await MarkAcknowledged(personId);
            await reload();
            message.success('Отметка ознакомления проставлена');
        } catch (err: unknown) {
            message.error(formatAppError(err));
        }
    };

    const createRelatedDocument = (targetKindCode: string, linkType = '') => {
        useDraftLinkStore.getState().setDraftLink(
            data.id,
            data.kindCode,
            getNumber(),
            targetKindCode,
            linkType,
        );
        setCreateRelatedModalOpen(false);
        onCancel();
    };

    const infoContent = () => {
        let content: React.ReactNode;
        if (isIncomingDocument) {
            content = <IncomingDocumentDetails doc={details} />;
        } else if (isCitizenAppealDocument) {
            content = <CitizenAppealDetails doc={details} />;
        } else if (isAdministrativeOrderDocument) {
            content = (
                <AdministrativeOrderDetails
                    doc={details}
                    canUpdateDocument={canRegister}
                    onMarkAcknowledged={markOrderAcknowledged}
                />
            );
        } else {
            content = <OutgoingDocumentDetails doc={details} />;
        }

        return (
            <>
                {content}


            </>
        );
    };

    const getTabs = () => {
        return [
            {
                key: 'info',
                destroyOnHidden: true,
                label: 'Информация',
                children: infoContent(),
            },
            {
                key: 'controls',
                destroyOnHidden: true,
                label: 'Контроль сроков',
                children: (
                    <DeadlineControls
                        documentId={data.id}
                        documentKind={resolvedKindCode}
                    />
                ),
            },

            {
                key: 'links',
                destroyOnHidden: true,
                label: 'Связи',
                children: <LinksTab documentId={data.id} documentKind={resolvedKindCode} />,
            },
            {
                key: 'comments',
                label: 'Комментарии',
                children: <DocumentComments key={data.id} documentId={data.id} canAdd={canRegister} active={open && activeTab === 'comments'} />,
            },
            {
                key: 'journal',
                destroyOnHidden: true,
                label: 'Журнал',
                children: <JournalList documentId={data.id} />,
            },
        ];
    };

    return (
        <>
            <Modal
                title={`${data?.kindName || getDocumentKindLabel(documentKind)} №${getNumber()}`}
                open={open}
                onCancel={onCancel}
                width={1200}
                style={{ maxWidth: 'calc(100vw - 32px)' }}
                footer={
                    <div style={{ display: 'flex', justifyContent: 'space-between', width: '100%' }}>
                        <div>
                            {canManageLinks && data && creatableKinds.length > 0 && (
                                <Button onClick={() => setCreateRelatedModalOpen(true)}>
                                    Создать связанный документ
                                </Button>
                            )}
                        </div>
                        <Button onClick={onCancel}>Закрыть</Button>
                    </div>
                }
            >
                {open && editNotice && <Alert type="info" showIcon title={editNotice} />}
                {((loading && !data) || accessPending) && <Spin />}
                {!accessPending && data && details && (
                    <Tabs
                        items={getTabs()}
                        activeKey={activeTab}
                        onChange={setActiveTab}
                    />
                )}
            </Modal>

            <RelatedDocumentModal
                open={createRelatedModalOpen}
                loading={kindsLoading}
                creatableKinds={creatableKinds}
                sourceIsAdministrativeOrder={isAdministrativeOrderDocument}
                onCancel={() => setCreateRelatedModalOpen(false)}
                onCreate={createRelatedDocument}
            />
        </>
    );
};

export default React.memo(DocumentViewModal);

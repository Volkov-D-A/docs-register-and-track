import { DocumentPersonInput } from './DocumentPersonInput';
import React from 'react';
import { AutoComplete, Col, DatePicker, Form, Input, Row, Select } from 'antd';
import locale from 'antd/es/date-picker/locale/ru_RU';
import { NomenclatureField, DocumentContentField, ManualRegistrationNumberField, PagesCountField } from './formBlocks';

import { useResolutionExecutorSearch } from '../../hooks/useReferenceSearch';

type Option = {
    value: string;
    label: string;
};

type OutgoingLetterDocumentFormProps = {
    form: any;
    isEdit: boolean;
    onFinish: (values: any) => void;
    nomenclatures: any[];
    docTypes: any[];
    orgOptionsRecipient: Option[];
    selectedRegisterNomenclature?: any;
    onRecipientOrgSearch: (query: string) => void;
};

const OutgoingLetterDocumentForm: React.FC<OutgoingLetterDocumentFormProps> = ({
    form,
    isEdit,
    onFinish,
    nomenclatures,
    docTypes,
    orgOptionsRecipient,
    selectedRegisterNomenclature,
    onRecipientOrgSearch,
}) => {
    const organization = Form.useWatch('recipientOrgName', form);
    const executors = useResolutionExecutorSearch();
    return (
    <Form form={form} layout="vertical" onFinish={onFinish} onValuesChange={changed => {
        if ('recipientOrgName' in changed) form.setFieldValue('addressee', undefined);
    }}>
        {!isEdit && (
            <>
                <Row gutter={16}>
                    <Col span={16}>
                        <NomenclatureField items={nomenclatures} />
                    </Col>
                    <Col span={8}>
                        <Form.Item name="outgoingDate" label="Исходящая дата" rules={[{ required: true }]}>
                            <DatePicker style={{ width: '100%' }} format="DD.MM.YYYY" locale={locale} />
                        </Form.Item>
                    </Col>
                </Row>
                <Row gutter={16}>
                    <Col span={8}>
                        <Form.Item name="documentTypeId" label="Тип документа" rules={[{ required: true }]}>
                            <Select options={docTypes.map((t: any) => ({ value: t.id, label: t.name }))} />
                        </Form.Item>
                    </Col>
                    <Col span={8}>
                        <PagesCountField label="Количество листов" required />
                    </Col>
                    <Col span={8}>
                        <PagesCountField name="attachmentPagesCount" label="Листов приложения" required min={0} />
                    </Col>
                </Row>
                {selectedRegisterNomenclature?.numberingMode === 'manual_only' && (
                    <ManualRegistrationNumberField />
                )}
            </>
        )}
        {isEdit && (
            <>
                <Row gutter={16}>
                    <Col span={8}>
                        <Form.Item name="outgoingDate" label="Исходящая дата" rules={[{ required: true }]}>
                            <DatePicker style={{ width: '100%' }} format="DD.MM.YYYY" locale={locale} />
                        </Form.Item>
                    </Col>
                    <Col span={8}>
                        <PagesCountField label="Количество листов" required />
                    </Col>
                    <Col span={8}>
                        <PagesCountField name="attachmentPagesCount" label="Листов приложения" required min={0} />
                    </Col>
                </Row>
                <Row gutter={16}>
                    <Col span={12}>
                        <Form.Item name="documentTypeId" label="Тип документа" rules={[{ required: true }]}>
                            <Select options={docTypes.map((t: any) => ({ value: t.id, label: t.name }))} />
                        </Form.Item>
                    </Col>
                </Row>
            </>
        )}

        <Row gutter={16}>
            <Col span={12}>
                <Form.Item name="recipientOrgName" label="Получатель (Организация)" rules={[{ required: true }]}>
                    <Select
                        showSearch
                        onSearch={onRecipientOrgSearch}
                        options={orgOptionsRecipient}
                        notFoundContent={null}
                        onInputKeyDown={(e) => { if (e.key === ' ' && !e.isDefaultPrevented()) e.stopPropagation(); }}
                    />
                </Form.Item>
            </Col>
            <Col span={12}>
                <Form.Item name="addressee" label="Адресат (ФИО)" rules={[{ required: true }]}>
                    <DocumentPersonInput directory="contacts" organization={organization} />
                </Form.Item>
            </Col>
        </Row>

        <Row gutter={16}>
            <Col span={12}>
                <Form.Item name="senderSignatory" label="Кто подписывает" rules={[{ required: true }]}>
                    <DocumentPersonInput directory="authors" />
                </Form.Item>
            </Col>
            <Col span={12}>
                <Form.Item name="senderExecutor" label="Исполнитель письма" rules={[{ required: true, whitespace: true }]}>
                    <AutoComplete onSearch={executors.search} options={executors.options} placeholder="Введите имя или выберите из списка" />
                </Form.Item>
            </Col>
        </Row>

        <DocumentContentField rows={4} />
    </Form>
    );
};

export default OutgoingLetterDocumentForm;

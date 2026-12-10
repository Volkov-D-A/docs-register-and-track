import { useEffect, useState } from 'react';
import { Button, Card, Checkbox, Input, Space, Table, Typography } from 'antd';
import dayjs from 'dayjs';
import { models } from '../../wailsjs/go/models';
import { Registrations } from '../../wailsjs/go/services/WorkspaceService';
import { getDocumentKindLabel } from '../constants/documentKinds';
import { formatAppError } from '../utils/appError';

const pageSize = 5;
// Сервер проверяет номер страницы через models.ValidatePageNumber.
const maxPage = 10_000;

type Props = {
  pending?: boolean;
  refreshVersion: number;
  today: string;
  onOpen: (id: string, kind: string) => void;
};

export default function RegistrationDeskTable({ pending = false, refreshVersion, today, onOpen }: Props) {
  const [page, setPage] = useState(1);
  const [mineOnly, setMineOnly] = useState(false);
  const [search, setSearch] = useState('');
  const [retry, setRetry] = useState(0);
  const [result, setResult] = useState<models.RegistrationDeskPage>();
  const [paginationTotal, setPaginationTotal] = useState(0);
  const [error, setError] = useState('');
  useEffect(() => {
    let active = true;
    setResult(undefined);
    setError('');
    Registrations(models.RegistrationDeskFilter.createFrom({ page, pending, mineOnly, search })).then(data => {
      if (!active) return;
      const total = Math.min(data.total, maxPage * pageSize);
      setPaginationTotal(total);
      const last = Math.max(1, Math.ceil(total / pageSize));
      if (page > last) setPage(last);
      else setResult(data);
    }).catch(reason => { if (active) setError(formatAppError(reason)); });
    return () => { active = false; };
  }, [page, pending, mineOnly, search, refreshVersion, today, retry]);

  return <>
    {pending && <Typography.Text>Вы зарегистрировали сегодня · {result?.today ?? '—'}</Typography.Text>}
    <Card title={pending ? 'Зарегистрированы без резолюции' : 'Мои последние регистрации'}>
      <Space wrap style={{ marginBottom: 8 }}>
        {pending ? <Checkbox checked={mineOnly} onChange={event => { setMineOnly(event.target.checked); setPage(1); }}>Только мои</Checkbox>
          : <Input.Search allowClear aria-label="Поиск по номеру или содержанию" placeholder="Номер или содержание" onSearch={value => { setSearch(value.trim()); setPage(1); }} />}
        {pending && result && <Typography.Text type="secondary">Всего · {result.total}</Typography.Text>}
        {error && <><Typography.Text type="danger">{error}</Typography.Text><Button onClick={() => setRetry(value => value + 1)}>Повторить</Button></>}
      </Space>
      <Table<models.RegistrationDeskRow> size="small" rowKey="id" loading={!result && !error}
        dataSource={result?.items ?? []} scroll={{ x: 540 }} locale={{ emptyText: error ? 'Данные недоступны' : 'Документов нет' }}
        pagination={{ current: page, pageSize, total: paginationTotal, onChange: setPage, hideOnSinglePage: true, showSizeChanger: false }}
        columns={[
          { title: 'Дата регистрации', dataIndex: 'date', render: (date: string) => dayjs(date).format('DD.MM.YYYY') },
          { title: 'Рег. номер', dataIndex: 'number', render: (number: string, row) => <Button type="link" size="small" onClick={() => onOpen(row.id, row.kind)}>{number}</Button> },
          { title: 'Журнал', dataIndex: 'kind', render: getDocumentKindLabel },
          { title: 'Краткое содержание', dataIndex: 'content' },
        ]} />
    </Card>
  </>;
}

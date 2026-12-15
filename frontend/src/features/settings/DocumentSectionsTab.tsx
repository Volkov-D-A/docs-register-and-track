import { useEffect, useState } from 'react';
import { Alert, App, Button, Flex, Input, Select, Table, Tag, Typography } from 'antd';
import { ReloadOutlined } from '@ant-design/icons';
import { dto } from '../../../wailsjs/go/models';
import { GetAllDepartments } from '../../../wailsjs/go/services/DepartmentService';
import { ListDocumentSections, RebuildDocumentSections } from '../../../wailsjs/go/services/DocumentKindService';
import { documentKinds } from '../../constants/documentKinds';
import { formatAppError } from '../../utils/appError';

export default function DocumentSectionsTab() {
    const { message, modal } = App.useApp();
    const [departments, setDepartments] = useState<dto.Department[]>([]);
    const [search, setSearch] = useState('');
    const [department, setDepartment] = useState('');
    const [page, setPage] = useState(1);
    const [selected, setSelected] = useState<string[]>([]);
    const [data, setData] = useState<dto.SectionPage>();
    const [revision, setRevision] = useState(0);
    const [error, setError] = useState('');
    const [sending, setSending] = useState(false);
    const reload = () => setRevision(n => n + 1);

    useEffect(() => {
        void GetAllDepartments().then(setDepartments).catch(e => message.error(formatAppError(e)));
    }, [message]);

    useEffect(() => {
        let active = true;
        let retryDelay = 2500;
        let timer: ReturnType<typeof setTimeout>;
        const load = async () => {
            try {
                const result = await ListDocumentSections(search, department, page);
                if (!active) return;
                setData(result);
                setError('');
                retryDelay = 2500;
                const busy = result.documentsPending || result.items.some(u => u.pending) || result.jobs.some(j => j.done < j.total);
                timer = setTimeout(load, busy ? 2500 : 30000);
            } catch (e) {
                if (!active) return;
                setError(formatAppError(e));
                timer = setTimeout(load, retryDelay);
                retryDelay = Math.min(30000, retryDelay * 2);
            }
        };
        void load();
        return () => { active = false; clearTimeout(timer); };
    }, [department, page, revision, search]);

    const rebuild = async (target: Partial<dto.SectionRebuild>) => {
        setSending(true);
        try {
            const job = await RebuildDocumentSections(dto.SectionRebuild.createFrom(target));
            message.success('Начат пересчёт для ' + job.total + ' пользователей');
            setSelected([]);
            reload();
        } catch (e) {
            message.error(formatAppError(e));
        } finally {
            setSending(false);
        }
    };

    const confirm = async (all: boolean) => {
        try {
            const scope = all ? '' : department;
            const { total } = await ListDocumentSections('', scope, 1);
            const label = all ? 'Все пользователи' : 'Отдел «' + departments.find(d => d.id === scope)?.name + '»';
            modal.confirm({
                title: 'Пересчитать доступность разделов?',
                content: label + '. Пользователей на момент запроса — ' + total + '. Фильтр по ФИО не учитывается.',
                okText: 'Пересчитать', cancelText: 'Отмена',
                onOk: () => rebuild(all ? { all: true } : { departmentId: scope }),
            });
        } catch (e) {
            message.error(formatAppError(e));
        }
    };

    return <Flex vertical gap="middle">
        <Typography.Text type="secondary">
            Числа показывают количество доступных документов. Метка «Право» означает, что раздел виден даже без документов благодаря праву регистрации или контроля.
        </Typography.Text>
        <Flex gap="small" wrap>
            <Input.Search allowClear placeholder="Поиск по ФИО" style={{ width: 250 }}
                onSearch={value => { setSearch(value); setPage(1); setSelected([]); }} />
            <Select allowClear placeholder="Все отделы" style={{ width: 220 }} value={department || undefined}
                options={departments.map(d => ({ value: d.id, label: d.name }))}
                onChange={value => { setDepartment(value || ''); setPage(1); setSelected([]); }} />
            <Button icon={<ReloadOutlined />} onClick={reload}>Обновить</Button>
        </Flex>
        <Flex gap="small" wrap>
            <Button type="primary" disabled={!selected.length || sending} onClick={() => rebuild({ userIds: selected })}>
                Пересчитать выбранных ({selected.length})
            </Button>
            <Button disabled={!department || sending} onClick={() => confirm(false)}>Пересчитать отдел</Button>
            <Button disabled={sending} onClick={() => confirm(true)}>Пересчитать всех</Button>
        </Flex>
        {error && <Alert type="error" title={error} />}
        {data?.documentsPending && <Alert type={data.documentsFailed ? 'warning' : 'info'}
            title={data.documentsFailed ? 'Обновление документов задерживается. Сервер повторит попытку.' : 'Обновляются данные по документам'} />}
        {data?.jobs.map(job => <Flex key={job.id} gap="small" align="center">
            <Tag color={job.failed ? 'orange' : job.total === job.done ? 'green' : 'blue'}>
                {job.total === job.done ? 'Завершено' : 'В работе'}
            </Tag>
            <span>Задание {job.id.slice(0, 8)} · готово {job.done} из {job.total} · ожидают {job.total - job.done - job.failed} · ошибок {job.failed}</span>
        </Flex>)}
        <Table<dto.SectionRow> size="small" rowKey="userId" loading={!data && !error}
            dataSource={data?.items} scroll={{ x: 1100 }}
            rowSelection={{ preserveSelectedRowKeys: true, selectedRowKeys: selected, onChange: keys => setSelected(keys.map(String)) }}
            pagination={{ current: page, pageSize: 25, showSizeChanger: false, total: data?.total, onChange: setPage }}
            columns={[
                { title: 'Пользователь', dataIndex: 'name' },
                { title: 'Отдел', dataIndex: 'department' },
                ...documentKinds.map(kind => ({
                    title: kind.label, key: kind.code,
                    render: (_: unknown, row: dto.SectionRow) => <Flex gap="small">
                        {row.lastFull ? row.counts[kind.code] ?? 0 : '—'}
                        {row.direct.includes(kind.code) && <Tag color="blue">Право</Tag>}
                    </Flex>,
                })),
                { title: 'Полный пересчёт', render: (_, row) => row.lastFull ? new Date(row.lastFull).toLocaleString('ru-RU') : '—' },
                { title: 'Состояние', render: (_, row) => row.failed
                    ? <Button size="small" disabled={sending} onClick={() => rebuild({ userIds: [row.userId] })}>Ошибка · Повторить</Button>
                    : row.pending ? 'В очереди' : 'Готово' },
            ]} />
    </Flex>;
}

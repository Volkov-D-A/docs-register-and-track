import { useEffect, useState } from 'react';
import { Alert, App, Button, DatePicker, Form, Input, Select, Space, Switch, Table, Tag, Typography } from 'antd';
import { DownloadOutlined, ReloadOutlined } from '@ant-design/icons';
import type { Dayjs } from 'dayjs';
import { ExportLogs, QueryLogs } from '../../../wailsjs/go/services/SettingsService';
import type { dto } from '../../../wailsjs/go/models';
import { formatAppError } from '../../utils/appError';

type Filters = { range?: [Dayjs, Dayjs], source?: string, level?: string, userId?: string, text?: string };
const colors: Record<string, string> = { ERROR: 'red', FATAL: 'purple', WARN: 'orange', INFO: 'blue' };

export default function TechnicalLogsTab() {
  const { message } = App.useApp();
  const [filters, setFilters] = useState<Filters>({});
  const [rows, setRows] = useState<dto.LogEntry[]>([]);
  const [updated, setUpdated] = useState('');
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [auto, setAuto] = useState(false);

  useEffect(() => {
    let disposed = false;
    async function refresh() {
      const now = Date.now();
      setLoading(true);
      try {
        const result = await QueryLogs({
          from: filters.range?.[0].toISOString() ?? new Date(now - 3600000).toISOString(),
          to: filters.range?.[1].toISOString() ?? new Date(now).toISOString(),
          level: filters.level ?? '', source: filters.source ?? '',
          text: filters.text?.trim() ?? '', userId: filters.userId?.trim() ?? '',
        });
        if (disposed) return;
        setRows(result);
        setUpdated(new Date().toLocaleTimeString());
        setError('');
      } catch (reason) {
        if (disposed) return;
        setRows([]);
        setUpdated('');
        setError(formatAppError(reason));
        setAuto(false);
      } finally {
        if (!disposed) {
          setLoading(false);
        }
      }
    }
    void refresh();
    return () => { disposed = true; };
  }, [filters]);

  useEffect(() => {
    if (!auto || loading) return;
    const timer = setTimeout(() => setFilters(current => ({ ...current })), 15000);
    return () => clearTimeout(timer);
  }, [auto, loading]);

  async function save() {
    try {
      const path = await ExportLogs(rows);
      message.success('Сохранено в ' + path);
    } catch (reason) {
      message.error(formatAppError(reason, 'Не удалось сохранить логи'));
    }
  }

  return <Space direction="vertical" size="middle" style={{ width: '100%' }}>
    <Form<Filters> layout="inline" style={{ rowGap: 10 }} onFinish={values => setFilters({ ...values })}>
      <Form.Item name="range" rules={[{ validator: (_, range) => !range || (range[1].diff(range[0]) > 0 && range[1].diff(range[0]) <= 604800000)
        ? Promise.resolve() : Promise.reject(new Error('Выберите период до 7 дней')) }]}>
        <DatePicker.RangePicker showTime format="DD.MM.YYYY HH:mm:ss" placeholder={['Последний час', 'Сейчас']} />
      </Form.Item>
      <Form.Item name="source">
        <Select allowClear placeholder="Все источники" style={{ width: 155 }}
          options={[{ value: 'desktop', label: 'Клиент' }, { value: 'server', label: 'Сервер' }]} />
      </Form.Item>
      <Form.Item name="level">
        <Select allowClear placeholder="Все уровни" style={{ width: 140 }}
          options={['DEBUG', 'INFO', 'WARN', 'ERROR', 'FATAL', 'VERBOSE'].map(value => ({ value }))} />
      </Form.Item>
      <Form.Item name="userId" rules={[{ pattern: /^[a-f\d]{8}-(?:[a-f\d]{4}-){3}[a-f\d]{12}$/i, message: 'Укажите UUID' }]}>
        <Input allowClear placeholder="UUID пользователя" maxLength={36} />
      </Form.Item>
      <Form.Item name="text"><Input allowClear maxLength={200} placeholder="Текст сообщения" /></Form.Item>
      <Button type="primary" icon={<ReloadOutlined />} htmlType="submit" loading={loading}>Обновить</Button>
    </Form>
    <Space wrap>
      <Switch checked={auto} onChange={setAuto} aria-label="Автообновление" /> Каждые 15 секунд
      <Button icon={<DownloadOutlined />} disabled={loading || !rows.length} onClick={save}>Скачать JSON</Button>
      {updated && <Tag color="green">Seq доступен · {updated}</Tag>}
      <Typography.Text type="secondary">Последние 50 событий · Получено {rows.length}</Typography.Text>
    </Space>
    {error && <Alert type="error" showIcon message={error} />}
    <Table<dto.LogEntry> size="small" rowKey="id" dataSource={rows} loading={loading}
      pagination={false} scroll={{ x: 800, y: '55vh' }}
      expandable={{ expandedRowRender: row => <pre style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>
        {[row.message, row.exception, JSON.stringify(row.properties, null, 2)].filter(Boolean).join('\n\n')}
      </pre> }}
      columns={[
        { title: 'Время', dataIndex: 'timestamp', width: 180, render: value => new Date(value).toLocaleString('ru-RU') },
        { title: 'Уровень', dataIndex: 'level', width: 100, render: value => <Tag color={colors[value]}>{value}</Tag> },
        { title: 'Источник', dataIndex: 'source', width: 100, render: value => value === 'desktop' ? 'Клиент' : 'Сервер' },
        { title: 'Пользователь', dataIndex: 'userId', width: 155, ellipsis: true, render: value => value || '—' },
        { title: 'Сообщение', dataIndex: 'message', ellipsis: true },
      ]} />
  </Space>;
}

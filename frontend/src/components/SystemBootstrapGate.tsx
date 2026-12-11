import { useCallback, useEffect, useState, type ReactNode } from 'react';
import { Alert, Button, Card, Form, Input, Space, Spin, Typography } from 'antd';
import { GetBootstrapStatus } from '../../wailsjs/go/services/SystemService';
import { ApplyMigrations } from '../../wailsjs/go/services/SettingsService';
import { formatAppError } from '../utils/appError';
import { dto } from '../../wailsjs/go/models';

interface SystemBootstrapGateProps {
    children: ReactNode;
}

export default function SystemBootstrapGate({ children }: SystemBootstrapGateProps) {
    const [status, setStatus] = useState<dto.BootstrapStatus | null>(null);
    const [loading, setLoading] = useState(true);

    const [running, setRunning] = useState(false);
    const [error, setError] = useState('');
    const [form] = Form.useForm();

    const check = useCallback(() => {
        setLoading(true);
        return GetBootstrapStatus()
            .then(setStatus)
            .catch(() => setStatus(dto.BootstrapStatus.createFrom({
                state: 'protocol_error',
                code: 'protocol_error',
                message: 'Не удалось проверить состояние сервера. Повторите попытку.',
            })))
            .finally(() => setLoading(false));
    }, []);

    useEffect(() => {
        check();
    }, [check]);

    if (loading && status === null) {
        return (
            <div style={{ minHeight: '100vh', display: 'grid', placeItems: 'center' }}>
                <Spin size="large" description="Проверка сервера…" />
            </div>
        );
    }

    if (status?.state === 'ready') {
        return children;
    }

    const schema = status?.system?.schema;
    const pending = (status?.state === 'maintenance' || status?.code === 'schema_not_ready')
        && schema && !schema.dirty && schema.currentVersion < schema.requiredVersion;

    const apply = async ({ login, password }: { login: string; password: string }) => {
        setRunning(true);
        setError('');
        try {
            await ApplyMigrations(login, password);
            form.resetFields();
            await check();
        } catch (failure) {
            setError(formatAppError(failure));
        } finally {
            setRunning(false);
        }
    };

    const serverVersion = status?.compatibility?.serverVersion;
    return (
        <div style={{ minHeight: '100vh', display: 'grid', placeItems: 'center', padding: 24 }}>
            <Card style={{ width: 'min(100%, 520px)' }}>
                <Space orientation="vertical" size="large" style={{ width: '100%' }}>
                    <Typography.Title level={3} style={{ margin: 0 }}>
                        {pending ? 'Обновление базы данных' : 'Подключение к серверу'}
                    </Typography.Title>
                    <Alert
                        showIcon
                        type={pending ? "warning" : "error"}
                        title={pending
                            ? `Требуется обновить схему с версии ${schema.currentVersion} до ${schema.requiredVersion}. Перед применением убедитесь, что пользователи завершили работу.`
                            : status?.message ?? 'Не удалось проверить состояние сервера.'}
                    />
                    {pending && (
                        <Form form={form} layout="vertical" onFinish={apply} disabled={running || loading}>
                            <Form.Item name="login" label="Логин администратора" rules={[{ required: true }]}>
                                <Input autoComplete="username" />
                            </Form.Item>
                            <Form.Item name="password" label="Пароль администратора" rules={[{ required: true }]}>
                                <Input.Password autoComplete="current-password" />
                            </Form.Item>
                            {error && <Alert type="error" showIcon title={error} />}
                            <Button type="primary" htmlType="submit" loading={running}>Применить миграции</Button>
                        </Form>
                    )}
                    {serverVersion && (
                        <Typography.Text type="secondary">
                            Версия сервера: {serverVersion}
                        </Typography.Text>
                    )}
                    <Button type={pending ? "default" : "primary"} disabled={running} loading={loading} onClick={check}>
                        Повторить проверку
                    </Button>
                </Space>
            </Card>
        </div>
    );
}

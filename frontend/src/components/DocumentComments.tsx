import { useEffect, useState } from 'react';
import { Alert, App, Button, Flex, Input, List, Spin, Typography } from 'antd';
import dayjs from 'dayjs';
import type { dto } from '../../wailsjs/go/models';
import { Add, List as listComments } from '../../wailsjs/go/services/CommentService';
import { formatAppError } from '../utils/appError';

interface Props {
    documentId: string;
    canAdd: boolean;
}

export default function DocumentComments({ documentId, canAdd }: Props) {
    const { message } = App.useApp();
    const [comments, setComments] = useState<dto.DocumentComment[]>([]);
    const [draft, setDraft] = useState('');
    const [loading, setLoading] = useState(true);
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');
    const [reload, setReload] = useState(0);

    useEffect(() => {
        let active = true;
        setLoading(true);
        setError('');
        listComments(documentId).then(result => {
            if (active) setComments(result);
        }).catch(reason => {
            if (active) setError(formatAppError(reason, 'Не удалось загрузить комментарии'));
        }).finally(() => {
            if (active) setLoading(false);
        });
        return () => { active = false; };
    }, [documentId, reload]);

    const submit = async () => {
        if (!draft.trim() || saving) return;
        setSaving(true);
        try {
            const added = await Add(documentId, draft.trim());
            setComments(previous => [added, ...previous]);
            setDraft('');
        } catch (reason) {
            message.error(formatAppError(reason, 'Не удалось добавить комментарий'));
        } finally {
            setSaving(false);
        }
    };

    if (loading) return <Spin />;
    if (error) return (
        <Alert type="error" message={error}
            action={<Button onClick={() => setReload(value => value + 1)}>Повторить</Button>} />
    );

    return (
        <Flex vertical gap="middle">
            {canAdd && (
                <Flex vertical gap="small">
                    <Input.TextArea value={draft} onChange={event => setDraft(event.target.value)}
                        placeholder="Напишите комментарий" aria-label="Комментарий"
                        autoSize={{ minRows: 2, maxRows: 6 }} maxLength={4000} showCount disabled={saving} />
                    <Button type="primary" style={{ alignSelf: 'flex-start' }}
                        disabled={!draft.trim()} loading={saving} onClick={submit}>
                        Добавить комментарий
                    </Button>
                </Flex>
            )}
            <List dataSource={comments} rowKey="id" locale={{ emptyText: 'Комментариев пока нет' }}
                renderItem={comment => (
                    <List.Item>
                        <div style={{ minWidth: 0, overflowWrap: 'anywhere' }}>
                            <Typography.Text strong>{comment.author}</Typography.Text>{' '}
                            <Typography.Text type="secondary">
                                {dayjs(comment.createdAt).format('DD.MM.YYYY HH:mm')}
                            </Typography.Text>
                            <div style={{ whiteSpace: 'pre-wrap' }}>{comment.text}</div>
                        </div>
                    </List.Item>
                )} />
        </Flex>
    );
}

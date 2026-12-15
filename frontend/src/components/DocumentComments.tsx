import { useEffect, useState } from 'react';
import { Alert, App, Button, Flex, Input, Spin, Typography } from 'antd';
import dayjs from 'dayjs';
import type { dto } from '../../wailsjs/go/models';
import { Add, List as listComments } from '../../wailsjs/go/services/CommentService';
import { useDocumentCommandKey } from '../hooks/useDocumentCommandKey';
import { formatAppError } from '../utils/appError';

interface Props {
    documentId: string;
    canAdd: boolean;
    active: boolean;
}

export default function DocumentComments({ documentId, canAdd, active }: Props) {
    const { message } = App.useApp();
    const [draft, setDraft] = useState('');
    const [saving, setSaving] = useState(false);
    const [revision, setRevision] = useState(0);
    const { getKey, reset } = useDocumentCommandKey();

    const submit = async () => {
        if (!draft.trim() || saving) return;
        setSaving(true);
        try {
            const text = draft.trim();
            await Add(documentId, text, getKey(documentId, { text }));
            reset();
            setRevision(value => value + 1);
            setDraft('');
        } catch (reason) {
            message.error(formatAppError(reason, 'Не удалось добавить комментарий'));
        } finally {
            setSaving(false);
        }
    };

    return (
        <Flex vertical gap="middle">
            {canAdd && (
                <Flex vertical gap="small">
                    <Input.TextArea value={draft} onChange={event => setDraft(event.target.value)}
                        placeholder="Напишите комментарий" aria-label="Комментарий"
                        autoSize={{ minRows: 2, maxRows: 6 }} count={{
                            max: 4000, show: true,
                            strategy: value => Array.from(value).length,
                            exceedFormatter: (value, { max }) => Array.from(value).slice(0, max).join(''),
                        }} disabled={saving} />
                    <Button type="primary" style={{ alignSelf: 'flex-start' }}
                        disabled={!draft.trim()} loading={saving} onClick={submit}>
                        Добавить комментарий
                    </Button>
                </Flex>
            )}
            {active && <CommentHistory key={revision} documentId={documentId} />}
        </Flex>
    );
}

function CommentHistory({ documentId }: { documentId: string }) {
    const [comments, setComments] = useState<dto.DocumentComment[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [request, setRequest] = useState({ cursor: '' });
    const [nextCursor, setNextCursor] = useState('');

    useEffect(() => {
        let current = true;
        setLoading(true);
        setError('');
        listComments(documentId, request.cursor).then(result => {
            if (!current) return;
            setComments(previous => request.cursor ? [...previous, ...result.items] : result.items);
            setNextCursor(result.nextCursor);
        }).catch(reason => {
            if (current) setError(formatAppError(reason, 'Не удалось загрузить комментарии'));
        }).finally(() => {
            if (current) setLoading(false);
        });
        return () => { current = false; };
    }, [documentId, request]);

    return (
        <Flex vertical gap="middle">
            {comments.length > 0 ? (
                <ol style={{ margin: 0, padding: 0, listStyle: 'none' }}>
                    {comments.map(comment => (
                        <li key={comment.id} style={{ paddingBlock: 8, overflowWrap: 'anywhere' }}>
                            <Typography.Text strong>{comment.author}</Typography.Text>{' '}
                            <Typography.Text type="secondary">
                                {dayjs(comment.createdAt).format('DD.MM.YYYY HH:mm')}
                            </Typography.Text>
                            <div style={{ whiteSpace: 'pre-wrap' }}>{comment.text}</div>
                        </li>
                    ))}
                </ol>
            ) : !loading && !error && <Typography.Text type="secondary">Комментариев пока нет</Typography.Text>}
            {loading ? <Spin /> : error ? (
                <Alert type="error" message={error}
                    action={<Button onClick={() => setRequest({ ...request })}>Повторить</Button>} />
            ) : nextCursor && (
                <Button onClick={() => setRequest({ cursor: nextCursor })}>Загрузить ещё</Button>
            )}
        </Flex>
    );
}

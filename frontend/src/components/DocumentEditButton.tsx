import React from 'react';
import { Button, Tooltip } from 'antd';
import { EditOutlined, LockOutlined } from '@ant-design/icons';

export function DocumentEditButton({ notice, onEdit }: { notice?: string; onEdit: () => void }) {
    const title = notice || 'Редактировать документ';
    return (
        <Tooltip title={title}>
            <span>
                <Button size="small" disabled={!!notice} aria-label={title}
                    icon={notice ? <LockOutlined /> : <EditOutlined />} onClick={onEdit} />
            </span>
        </Tooltip>
    );
}

import React, { lazy, Suspense } from 'react';
import { Button, Spin, Tabs, Typography } from 'antd';

import { useCurrentAccessSummary } from '../hooks/useCurrentAccessSummary';

const DocumentStatisticsTab = lazy(() => import('../features/statistics/DocumentStatisticsTab'));
const DeadlineStatisticsTab = lazy(() => import('../features/statistics/DeadlineStatisticsTab'));
const tabFallback = <div style={{ display: 'flex', justifyContent: 'center', padding: '48px 0' }}><Spin size="large" /></div>;

const StatisticsPage: React.FC = () => {
  const { summary } = useCurrentAccessSummary();
  const department = !!summary?.canViewDepartmentStatistics;
  const full = !!summary?.systemPermissions.includes('full_statistics');
  const [preferFull, setPreferFull] = React.useState(false);
  if (!department && !full) return null;
  const scope = full && (!department || preferFull) ? 'all' : 'department';
  return <div style={{ padding: 24 }}>
    <div className="workspace-heading"><Typography.Title level={3} style={{ marginTop: 0 }}>Статистика</Typography.Title>
      {department && full && <span className="workspace-modes" role="group" aria-label="Область статистики">
        {'( '}<Button type="link" aria-pressed={scope === 'department'} onClick={() => setPreferFull(false)}>статистика отдела</Button>
        {' / '}<Button type="link" aria-pressed={scope === 'all'} onClick={() => setPreferFull(true)}>вся</Button>{' )'}
      </span>}</div>
    <Tabs destroyOnHidden items={[
      { key: 'documents', label: 'Документы', children: <Suspense fallback={tabFallback}><DocumentStatisticsTab key={scope} scope={scope} /></Suspense> },
      { key: 'controls', label: 'Контроль сроков', children: <Suspense fallback={tabFallback}><DeadlineStatisticsTab key={scope} scope={scope} /></Suspense> },
    ]} />
  </div>;
};

export default StatisticsPage;

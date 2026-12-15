import React from 'react';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { fireEvent, screen } from '@testing-library/react';
import StatisticsPage from '../../src/pages/StatisticsPage';
import SettingsPage from '../../src/pages/SettingsPage';
import { useAuthStore } from '../../src/store/useAuthStore';
import { renderWithApp } from '../componentTestUtils';

const summary = vi.hoisted(() => ({ canViewDepartmentStatistics: false, systemPermissions: [] as string[] }));
vi.mock('../../src/hooks/useCurrentAccessSummary', () => ({ useCurrentAccessSummary: () => ({ summary }) }));
vi.mock('../../src/features/statistics/DocumentStatisticsTab', () => ({ default: () => <div>documents statistics content</div> }));
vi.mock('../../src/features/statistics/DeadlineStatisticsTab', () => ({ default: () => <div>controls statistics content</div> }));
vi.mock('../../src/features/statistics/SystemStatisticsTab', () => ({ default: () => <div>system statistics content</div> }));
vi.mock('../../src/features/settings/NomenclatureTab', () => ({ default: () => <div>nomenclature content</div> }));
vi.mock('../../src/features/settings/DepartmentsTab', () => ({ default: () => <div>departments content</div> }));
vi.mock('../../src/features/settings/UsersTab', () => ({ default: () => <div>users content</div> }));
vi.mock('../../src/features/settings/SystemSettingsTab', () => ({ default: () => <div>settings content</div> }));
vi.mock('../../src/features/settings/MigrationsTab', () => ({ default: () => <div>migrations content</div> }));
vi.mock('../../src/features/settings/AuditLogTab', () => ({ default: () => <div>audit content</div> }));
vi.mock('../../src/features/settings/OutboxTab', () => ({ default: () => <div>outbox content</div> }));

const setPermissions = (systemPermissions: string[]) => {
  useAuthStore.setState({
    isAuthenticated: true,
    user: {
      id: 'user-1',
      login: 'tester',
      fullName: 'Tester',
      isDocumentParticipant: false,
      systemPermissions,
    },
  });
};

afterEach(() => {
  useAuthStore.setState({ user: null, isAuthenticated: false, error: null, isLoading: false });
});

describe('permission-based page visibility', () => {
  test.each([[false, false], [true, false], [false, true], [true, true]])('statistics visibility for department=%s and full=%s', (department, full) => {
    summary.canViewDepartmentStatistics = department;
    summary.systemPermissions = full ? ['full_statistics'] : [];
    renderWithApp(<StatisticsPage />);
    expect(!!screen.queryByRole('tab', { name: 'Документы' })).toBe(department || full);
    expect(!!screen.queryByRole('group', { name: 'Область статистики' })).toBe(department && full);
    if (department && full) {
      expect(screen.getByRole('button', { name: 'статистика отдела' })).toHaveAttribute('aria-pressed', 'true');
      fireEvent.click(screen.getByRole('button', { name: 'вся' }));
      expect(screen.getByRole('button', { name: 'вся' })).toHaveAttribute('aria-pressed', 'true');
    }
  });

  test('technical diagnostics are shown only in administrator settings', async () => {
    setPermissions(['admin']);
    renderWithApp(<SettingsPage />);
    fireEvent.click(screen.getByRole('tab', { name: /Техническая диагностика/ }));
    expect(await screen.findByText('system statistics content')).toBeInTheDocument();
  });

  test('settings page hides administration tabs from a non-admin', () => {
    setPermissions([]);
    renderWithApp(<SettingsPage />);

    expect(screen.getByText('Настройки')).toBeInTheDocument();
    expect(screen.queryByRole('tab')).not.toBeInTheDocument();
    expect(screen.queryByText('system statistics content')).not.toBeInTheDocument();
  });

  test('settings page exposes administration tabs to an admin', () => {
    setPermissions(['admin']);
    renderWithApp(<SettingsPage />);

    expect(screen.getByRole('tab', { name: /Номенклатура/ })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: /Миграции/ })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: /Очередь событий/ })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: /Доступность разделов/ })).toBeInTheDocument();
  });
});

import React from 'react';
import { act, fireEvent, screen, waitFor } from '@testing-library/react';
import { beforeEach, expect, test, vi } from 'vitest';
import ReportsPage from '../../src/pages/ReportsPage';
import { deferred, installWailsMock, renderWithApp } from '../componentTestUtils';

const access = vi.hoisted(() => ({ canViewDepartmentReports: true, systemPermissions: ['full_reports'] }));

vi.mock('../../src/hooks/useCurrentAccessSummary', () => ({
  useCurrentAccessSummary: () => ({ summary: access }),
}));

const events=vi.hoisted(()=>({listeners:[] as Array<(event:{topic:string,resource?:string})=>void>}));
vi.mock('../../src/events/serverEvents',()=>({onServerEvent:(listener:(event:{topic:string,resource?:string})=>void)=>{events.listeners.push(listener);return()=>{events.listeners=events.listeners.filter((item)=>item!==listener);};}}));
const filters={kinds:[],users:[],executors:[],organizations:[],departments:[],nomenclature:[]};
const result={template:'organizations',rows:[{key:'org',name:'Доступная организация',incoming:1,outgoing:0,count:1,metric:0}],summary:{count:1,incoming:1,outgoing:0,uniqueDocuments:1},definition:'Документы',filters:'Доступная область',timezone:'Asia/Yekaterinburg',startDate:'2026-01-01',endDate:'2026-12-31',generatedAt:'2026-10-14T12:00:00Z',version:2};
beforeEach(() => {
  events.listeners = [];
  access.canViewDepartmentReports = true;
  access.systemPermissions = ['full_reports'];
});
test('reports use the organization timezone and clear results on access changes without generating another report',async()=>{
 const run=vi.fn().mockResolvedValue(result);
 installWailsMock({ReportingService:{GetFilters:vi.fn().mockResolvedValue(filters),Run:run}});
 renderWithApp(<ReportsPage/>);
 fireEvent.click(screen.getByRole('button',{name:/Построить/}));
 expect(await screen.findByText('Доступная организация')).toBeInTheDocument();
 expect(run).toHaveBeenCalledWith(expect.objectContaining({timezone:'Asia/Yekaterinburg',periodBasis:'registration_date'}), 'department');
 act(()=>events.listeners.forEach((listener)=>listener({topic:'access-changed'})));
 expect(screen.queryByText('Доступная организация')).not.toBeInTheDocument();
 expect(run).toHaveBeenCalledTimes(1);
});
test('a late report response cannot restore data after access invalidation',async()=>{
 const pending=deferred<typeof result>();const run=vi.fn().mockReturnValue(pending.promise);
 installWailsMock({ReportingService:{GetFilters:vi.fn().mockResolvedValue(filters),Run:run}});
 renderWithApp(<ReportsPage/>);
 fireEvent.click(screen.getByRole('button',{name:/Построить/}));await waitFor(()=>expect(run).toHaveBeenCalledTimes(1));
 act(()=>events.listeners.forEach((listener)=>listener({topic:'resync'})));
 await act(async()=>pending.resolve(result));
 expect(screen.queryByText('Доступная организация')).not.toBeInTheDocument();
});

test('switching the report between registrars and executors clears the selected user', async () => {
 const run = vi.fn().mockResolvedValueOnce(result).mockResolvedValueOnce(result).mockResolvedValue({ ...result, rows: [], summary: { ...result.summary, metric: 0 } });
 const getFilters = vi.fn().mockResolvedValue({
   ...filters,
   users: [{ value: 'registrar', label: 'Иванов' }],
   executors: [{ value: 'executor', label: 'Петров' }],
 });
 installWailsMock({ ReportingService: { GetFilters: getFilters, Run: run } });
 renderWithApp(<ReportsPage/>);
 await waitFor(() => expect(getFilters).toHaveBeenCalled());
 const select = async (label: string, option: string) => {
   fireEvent.mouseDown(screen.getByRole('combobox', { name: label }));
   fireEvent.click(await screen.findByText(option));
 };
 const generate = async (call: number, template: string, userId: string) => {
   fireEvent.click(screen.getByRole('button', { name: /Построить/ }));
   await waitFor(() => expect(run).toHaveBeenNthCalledWith(call, expect.objectContaining({ template, userId }), 'department'));
   await waitFor(() => expect(screen.getByRole('button', { name: /Построить/ })).not.toHaveClass('ant-btn-loading'));
 };

 await select('Регистратор', 'Иванов');
 await generate(1, 'organizations', 'registrar');
 const loads = getFilters.mock.calls.length;
 for (let i = 0; i < 2; i++) {
   act(() => events.listeners.forEach(listener => listener({ topic: 'document-changed', resource: 'edit' })));
 }
 expect(screen.getByText('Доступная организация')).toBeInTheDocument();
 await generate(2, 'organizations', 'registrar');
 expect(screen.getByText('Доступная организация')).toBeInTheDocument();
 expect(getFilters).toHaveBeenCalledTimes(loads);
 act(() => events.listeners.forEach(listener => listener({ topic: 'document-changed', resource: 'document' })));
 expect(screen.queryByText('Доступная организация')).not.toBeInTheDocument();
 await select('Вид отчёта', 'Доля просрочки');
 await generate(3, 'overdue_rate', '');
 await select('Исполнитель', 'Петров');
 await generate(4, 'overdue_rate', 'executor');
 await select('Вид отчёта', 'Входящие и исходящие по организациям');
 await generate(5, 'organizations', '');
});

test('switching scope reloads filters and discards a pending department report', async () => {
  const pending = deferred<typeof result>();
  const run = vi.fn().mockReturnValueOnce(pending.promise).mockResolvedValue(result);
  const getFilters = vi.fn().mockResolvedValue(filters);
  installWailsMock({ ReportingService: { GetFilters: getFilters, Run: run } });
  renderWithApp(<ReportsPage />);
  await waitFor(() => expect(getFilters).toHaveBeenCalledWith('department'));
  fireEvent.click(screen.getByRole('button', { name: /Построить/ }));
  await waitFor(() => expect(run).toHaveBeenCalledTimes(1));
  fireEvent.click(screen.getByRole('button', { name: 'Полные отчёты' }));
  await waitFor(() => expect(getFilters).toHaveBeenLastCalledWith('all'));
  await act(async () => pending.resolve(result));
  expect(screen.queryByText('Доступная организация')).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: /Построить/ }));
  await waitFor(() => expect(run).toHaveBeenLastCalledWith(expect.anything(), 'all'));
});

test('only the granted report scope is used, and revocation clears the full result', async () => {
  access.canViewDepartmentReports = false;
  const getFilters = vi.fn().mockResolvedValue(filters);
  const run = vi.fn().mockResolvedValue(result);
  installWailsMock({ ReportingService: { GetFilters: getFilters, Run: run } });
  const { rerender } = renderWithApp(<ReportsPage />);
  expect(screen.queryByRole('group', { name: 'Область отчётов' })).not.toBeInTheDocument();
  await waitFor(() => expect(getFilters).toHaveBeenCalledWith('all'));
  fireEvent.click(screen.getByRole('button', { name: /Построить/ }));
  expect(await screen.findByText('Доступная организация')).toBeInTheDocument();
  expect(run).toHaveBeenCalledWith(expect.anything(), 'all');

  access.systemPermissions = ['full_statistics'];
  rerender(<ReportsPage />);
  expect(screen.queryByText('Доступная организация')).not.toBeInTheDocument();
  expect(screen.queryByRole('button', { name: /Построить/ })).not.toBeInTheDocument();

  access.canViewDepartmentReports = true;
  rerender(<ReportsPage />);
  await waitFor(() => expect(getFilters).toHaveBeenLastCalledWith('department'));
  expect(screen.queryByText('Полные отчёты')).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: /Построить/ }));
  await waitFor(() => expect(run).toHaveBeenLastCalledWith(expect.anything(), 'department'));
});

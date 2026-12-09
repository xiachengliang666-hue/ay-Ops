import { tr, trFormat } from '@/i18n';
import type { ProColumns } from '@ant-design/pro-components';
import { Button, Select, Space, Typography, message } from 'antd';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { EmptyState, ErrorAlert, TmProTable } from '@/components/ui';
import { productSourceLabel } from '@/constants/userFriendly';
import {
  acknowledgePriceAlert,
  listPriceAlerts,
  priceMonitoringErrorMessage,
  type PriceAlert,
} from '@/services/priceMonitoring';
import { formatDateTime } from '@/utils/formatTime';
import { createTenantReadGuard } from '@/utils/tenantAsync';
import { AlertSeverityTag, AlertStatusTag, alertDescription, alertKindLabel } from './shared';

type Props = {
  canManage: boolean;
  refreshKey: number;
  onChanged: () => void;
};

export default function AlertsTab({ canManage, refreshKey, onChanged }: Props) {
  const [status, setStatus] = useState<string>('open');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [rows, setRows] = useState<PriceAlert[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string>();
  const [busyId, setBusyId] = useState<string>();
  const readGuard = useMemo(createTenantReadGuard, []);
  const busyRef = useRef(false);

  const load = useCallback(async () => {
    const isCurrent = readGuard.begin();
    setLoading(true);
    setError(undefined);
    try {
      const result = await listPriceAlerts({ status: status === 'all' ? undefined : status, page, pageSize });
      if (!isCurrent()) return;
      setRows(result.list || []);
      setTotal(result.pagination?.total ?? 0);
    } catch (nextError) {
      if (!isCurrent()) return;
      setRows([]);
      setTotal(0);
      setError(priceMonitoringErrorMessage(nextError, tr('价格预警加载失败，请稍后重试。')));
    } finally {
      if (isCurrent()) setLoading(false);
    }
  }, [readGuard, status, page, pageSize]);

  useEffect(() => {
    void load();
    return () => readGuard.invalidate();
  }, [load, readGuard, refreshKey]);

  const acknowledge = async (row: PriceAlert) => {
    if (!canManage || busyRef.current) return;
    busyRef.current = true;
    setBusyId(row.id);
    try {
      await acknowledgePriceAlert(row.id);
      message.success(tr('预警已确认'));
      onChanged();
    } catch (nextError) {
      message.error(priceMonitoringErrorMessage(nextError, tr('操作失败，请刷新后重试。')));
      await load();
    } finally {
      busyRef.current = false;
      setBusyId(undefined);
    }
  };

  const columns: ProColumns<PriceAlert>[] = [
    { title: tr('级别'), dataIndex: 'severity', width: 80, render: (_, row) => <AlertSeverityTag severity={row.severity} /> },
    { title: tr('类型'), dataIndex: 'kind', width: 120, renderText: (_, row) => alertKindLabel(row.kind) },
    {
      title: tr('监控'), key: 'monitor', minWidth: 220,
      render: (_, row) => (
        <div className="tm-price-cell">
          <Typography.Text ellipsis={{ tooltip: row.monitorName }}>{row.monitorName || '—'}</Typography.Text>
          <Typography.Text type="secondary">
            {[row.platform ? productSourceLabel(row.platform) : '', row.standardName].filter(Boolean).join(' · ') || '—'}
          </Typography.Text>
        </div>
      ),
    },
    { title: tr('说明'), key: 'detail', minWidth: 320, render: (_, row) => alertDescription(row) },
    { title: tr('发生时间'), dataIndex: 'createdAt', width: 170, renderText: (value: string) => formatDateTime(value) },
    { title: tr('状态'), dataIndex: 'status', width: 90, render: (_, row) => <AlertStatusTag status={row.status} /> },
    {
      title: tr('操作'), valueType: 'option', width: 100, fixed: 'right',
      render: (_, row) => (row.status === 'open' ? (
        <Button type="link" size="small" disabled={!canManage || Boolean(busyId)} loading={busyId === row.id} onClick={() => void acknowledge(row)}>
          {tr('确认')}
        </Button>
      ) : '—'),
    },
  ];

  return (
    <>
      {error ? <ErrorAlert title={tr(error)} actionHint={<Button onClick={() => void load()}>{tr('重新加载')}</Button>} /> : null}
      <TmProTable<PriceAlert>
        rowKey="id" columns={columns} dataSource={rows} loading={loading} search={false} options={false}
        filterBar={
          <Select
            aria-label={tr('预警状态')}
            value={status}
            style={{ width: 160 }}
            options={[
              { value: 'open', label: tr('待处理') },
              { value: 'acknowledged', label: tr('已确认') },
              { value: 'all', label: tr('全部') },
            ]}
            onChange={(value) => { setStatus(value); setPage(1); }}
          />
        }
        toolBarRender={() => [
          <Typography.Text key="count" type="secondary">{trFormat('共 {count} 条', { count: total })}</Typography.Text>,
          <Button key="refresh" loading={loading} onClick={() => void load()}>{tr('刷新列表')}</Button>,
        ]}
        pagination={{ current: page, pageSize, total, showSizeChanger: true, onChange: (nextPage, nextSize) => { setPage(nextPage); setPageSize(nextSize); } }}
        cardBordered scroll={{ x: 1000 }}
        locale={{
          emptyText: error ? tr('价格预警暂不可用') : (
            <EmptyState
              compact
              title={status === 'open' ? tr('没有待处理的预警') : tr('暂无价格预警')}
              description={tr('价格低于目标价、跌幅超过阈值或低于指导价时，会在这里生成预警。')}
            />
          ),
        }}
      />
    </>
  );
}

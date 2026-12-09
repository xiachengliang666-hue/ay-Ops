import { tr, trFormat } from '@/i18n';
import type { ProColumns } from '@ant-design/pro-components';
import { Button, Popconfirm, Select, Space, Typography, message } from 'antd';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { EmptyState, ErrorAlert, TmProTable } from '@/components/ui';
import {
  confirmProductMatch,
  listProductMatches,
  rejectProductMatch,
  standardProductErrorMessage,
  type ProductMatch,
} from '@/services/standardProducts';
import { formatDateTime } from '@/utils/formatTime';
import { createTenantReadGuard } from '@/utils/tenantAsync';
import {
  ConfidenceTag,
  DEFAULT_STATUS_FILTER,
  isReviewableStatus,
  matchStatusFilters,
  MatchStatusTag,
  ProductCell,
  SignalTags,
} from './shared';

type Props = {
  canManage: boolean;
  refreshKey: number;
  onRunMatching: () => void;
  onChanged: () => void;
};

export default function MatchReviewTab({ canManage, refreshKey, onRunMatching, onChanged }: Props) {
  const [status, setStatus] = useState<string>(DEFAULT_STATUS_FILTER);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [rows, setRows] = useState<ProductMatch[]>([]);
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
      const result = await listProductMatches({ status: status === 'all' ? undefined : status, page, pageSize });
      if (!isCurrent()) return;
      setRows(result.list || []);
      setTotal(result.pagination?.total ?? 0);
    } catch (nextError) {
      if (!isCurrent()) return;
      setRows([]);
      setTotal(0);
      setError(standardProductErrorMessage(nextError, tr('匹配结果加载失败，请稍后重试。')));
    } finally {
      if (isCurrent()) setLoading(false);
    }
  }, [readGuard, status, page, pageSize]);

  useEffect(() => {
    void load();
    return () => readGuard.invalidate();
  }, [load, readGuard, refreshKey]);

  const review = async (row: ProductMatch, action: 'confirm' | 'reject') => {
    if (!canManage || busyRef.current) return;
    busyRef.current = true;
    setBusyId(row.id);
    try {
      if (action === 'confirm') await confirmProductMatch(row.id);
      else await rejectProductMatch(row.id);
      message.success(action === 'confirm' ? tr('已确认关联') : tr('已拒绝，该商品可在「待处理商品」中手动处理'));
      onChanged();
    } catch (nextError) {
      message.error(standardProductErrorMessage(nextError, tr('操作失败，请刷新后重试。')));
      await load();
    } finally {
      busyRef.current = false;
      setBusyId(undefined);
    }
  };

  const columns: ProColumns<ProductMatch>[] = [
    { title: tr('平台商品'), key: 'product', minWidth: 280, render: (_, row) => <ProductCell product={row.product} /> },
    {
      title: tr('标准商品'), key: 'standard', minWidth: 220,
      render: (_, row) => row.standardProduct ? (
        <div>
          <Typography.Text ellipsis={{ tooltip: row.standardProduct.name }}>{row.standardProduct.name}</Typography.Text>
          <div><Typography.Text type="secondary">{row.standardProduct.code}</Typography.Text></div>
        </div>
      ) : '—',
    },
    { title: tr('匹配度'), dataIndex: 'confidence', width: 90, render: (_, row) => <ConfidenceTag value={row.confidence} /> },
    { title: tr('匹配依据'), key: 'signals', width: 220, render: (_, row) => <SignalTags signals={row.signals} manual={row.matchedBy === 'manual'} /> },
    { title: tr('状态'), dataIndex: 'status', width: 100, render: (_, row) => <MatchStatusTag status={row.status} /> },
    { title: tr('创建时间'), dataIndex: 'createdAt', width: 170, renderText: (value: string) => formatDateTime(value) },
    {
      title: tr('操作'), valueType: 'option', width: 150, fixed: 'right',
      render: (_, row) => isReviewableStatus(row.status) ? (
        <Space size={0}>
          <Button type="link" size="small" disabled={!canManage || Boolean(busyId)} loading={busyId === row.id} onClick={() => void review(row, 'confirm')}>{tr('确认关联')}</Button>
          <Popconfirm
            title={tr('拒绝该匹配？')}
            description={tr('拒绝后不会再自动为该商品推荐标准商品。')}
            okText={tr('确认拒绝')}
            cancelText={tr('取消')}
            okButtonProps={{ danger: true }}
            disabled={!canManage || Boolean(busyId)}
            onConfirm={() => void review(row, 'reject')}
          >
            <Button type="link" size="small" danger disabled={!canManage || Boolean(busyId)}>{tr('拒绝')}</Button>
          </Popconfirm>
        </Space>
      ) : '—',
    },
  ];

  return (
    <>
      {error ? <ErrorAlert title={tr(error)} actionHint={<Button onClick={() => void load()}>{tr('重新加载')}</Button>} /> : null}
      <TmProTable<ProductMatch>
        rowKey="id" columns={columns} dataSource={rows} loading={loading} search={false} options={false}
        filterBar={
          <Select
            aria-label={tr('匹配状态')}
            value={status}
            style={{ width: 160 }}
            options={matchStatusFilters()}
            onChange={(value) => { setStatus(value); setPage(1); }}
          />
        }
        toolBarRender={() => [
          <Typography.Text key="count" type="secondary">{trFormat('共 {count} 条', { count: total })}</Typography.Text>,
          <Button key="refresh" loading={loading} onClick={() => void load()}>{tr('刷新列表')}</Button>,
        ]}
        pagination={{ current: page, pageSize, total, showSizeChanger: true, onChange: (nextPage, nextSize) => { setPage(nextPage); setPageSize(nextSize); } }}
        cardBordered scroll={{ x: 1180 }}
        locale={{
          emptyText: error ? tr('匹配结果暂不可用') : (
            <EmptyState
              compact
              title={status === 'pending_review' ? tr('暂无待审核的匹配') : tr('暂无匹配结果')}
              description={tr('运行匹配后，高度相似的商品会自动关联，其余进入待审核。')}
              actionLabel={canManage ? tr('运行匹配') : undefined}
              onAction={canManage ? onRunMatching : undefined}
            />
          ),
        }}
      />
    </>
  );
}

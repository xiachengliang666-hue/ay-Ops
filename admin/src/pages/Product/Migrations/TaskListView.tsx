import { tr, trFormat } from '@/i18n';
import { PlusOutlined } from '@ant-design/icons';
import type { ProColumns } from '@ant-design/pro-components';
import { Button, Typography } from 'antd';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { EmptyState, ErrorAlert, TmProTable } from '@/components/ui';
import { productSourceLabel } from '@/constants/userFriendly';
import { listMigrationTasks, migrationErrorMessage, type MigrationTask } from '@/services/productMigrations';
import { formatDateTime } from '@/utils/formatTime';
import { createTenantReadGuard } from '@/utils/tenantAsync';
import { TaskStatusTag } from './shared';

type Props = {
  canManage: boolean;
  refreshKey: number;
  onCreate: () => void;
  onOpen: (id: string) => void;
};

export default function TaskListView({ canManage, refreshKey, onCreate, onOpen }: Props) {
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [rows, setRows] = useState<MigrationTask[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string>();
  const readGuard = useMemo(createTenantReadGuard, []);

  const load = useCallback(async () => {
    const isCurrent = readGuard.begin();
    setLoading(true);
    setError(undefined);
    try {
      const result = await listMigrationTasks({ page, pageSize });
      if (!isCurrent()) return;
      setRows(result.list || []);
      setTotal(result.pagination?.total ?? 0);
    } catch (nextError) {
      if (!isCurrent()) return;
      setRows([]);
      setTotal(0);
      setError(migrationErrorMessage(nextError, tr('搬家任务加载失败，请稍后重试。')));
    } finally {
      if (isCurrent()) setLoading(false);
    }
  }, [readGuard, page, pageSize]);

  useEffect(() => {
    void load();
    return () => readGuard.invalidate();
  }, [load, readGuard, refreshKey]);

  const columns: ProColumns<MigrationTask>[] = [
    {
      title: tr('任务'), key: 'name', minWidth: 240,
      render: (_, row) => (
        <div className="tm-migration-cell">
          <Typography.Text strong ellipsis={{ tooltip: row.name }}>{row.name || tr('未命名任务')}</Typography.Text>
          <Typography.Text type="secondary">
            {`${productSourceLabel(row.sourcePlatform)} → ${productSourceLabel(row.targetPlatform)}`}
          </Typography.Text>
        </div>
      ),
    },
    { title: tr('状态'), dataIndex: 'status', width: 100, render: (_, row) => <TaskStatusTag status={row.status} /> },
    { title: tr('商品数'), dataIndex: 'totalCount', width: 90 },
    { title: tr('可发布'), dataIndex: 'readyCount', width: 90 },
    { title: tr('需处理'), dataIndex: 'blockedCount', width: 90 },
    {
      title: tr('发布结果'), key: 'result', width: 140,
      render: (_, row) => (row.status === 'completed'
        ? trFormat('成功 {ok} / 失败 {failed}', { ok: row.successCount, failed: row.failedCount })
        : '—'),
    },
    { title: tr('创建时间'), dataIndex: 'createdAt', width: 170, renderText: (value: string) => formatDateTime(value) },
    {
      title: tr('操作'), valueType: 'option', width: 90, fixed: 'right',
      render: (_, row) => <Button type="link" size="small" onClick={() => onOpen(row.id)}>{tr('查看')}</Button>,
    },
  ];

  return (
    <>
      {error ? <ErrorAlert title={tr(error)} actionHint={<Button onClick={() => void load()}>{tr('重新加载')}</Button>} /> : null}
      <TmProTable<MigrationTask>
        rowKey="id" columns={columns} dataSource={rows} loading={loading} search={false} options={false}
        toolBarRender={() => [
          <Typography.Text key="count" type="secondary">{trFormat('共 {count} 条', { count: total })}</Typography.Text>,
          <Button key="refresh" loading={loading} onClick={() => void load()}>{tr('刷新列表')}</Button>,
          <Button key="create" type="primary" icon={<PlusOutlined />} disabled={!canManage} onClick={onCreate}>{tr('新建搬家任务')}</Button>,
        ]}
        pagination={{ current: page, pageSize, total, showSizeChanger: true, onChange: (nextPage, nextSize) => { setPage(nextPage); setPageSize(nextSize); } }}
        cardBordered scroll={{ x: 960 }}
        locale={{
          emptyText: error ? tr('搬家任务暂不可用') : (
            <EmptyState
              compact
              title={tr('还没有搬家任务')}
              description={tr('选择已关联的标准商品，把一个平台的商品转换为另一个平台的格式并校验。')}
              actionLabel={canManage ? tr('新建搬家任务') : undefined}
              onAction={canManage ? onCreate : undefined}
            />
          ),
        }}
      />
    </>
  );
}

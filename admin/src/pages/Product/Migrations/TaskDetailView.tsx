import { tr, trFormat } from '@/i18n';
import { ArrowLeftOutlined } from '@ant-design/icons';
import type { ProColumns } from '@ant-design/pro-components';
import { Alert, Button, Popconfirm, Space, Statistic, Steps, Typography, message } from 'antd';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { ErrorAlert, SectionCard, TmProTable } from '@/components/ui';
import { productSourceLabel } from '@/constants/userFriendly';
import {
  convertMigrationTask,
  getMigrationTask,
  migrationErrorMessage,
  publishMigrationTask,
  validateMigrationTask,
  type MigrationItem,
  type MigrationTaskDetail,
} from '@/services/productMigrations';
import { createTenantReadGuard } from '@/utils/tenantAsync';
import { IssueList, ItemStatusTag, TaskStatusTag, priceRange, resultText, stepIndex } from './shared';

type Props = {
  taskId: string;
  canManage: boolean;
  onBack: () => void;
  onChanged: () => void;
};

type StepAction = 'convert' | 'validate' | 'publish';

export default function TaskDetailView({ taskId, canManage, onBack, onChanged }: Props) {
  const [task, setTask] = useState<MigrationTaskDetail>();
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string>();
  const [running, setRunning] = useState<StepAction>();
  const readGuard = useMemo(createTenantReadGuard, []);
  const runRef = useRef(false);

  const load = useCallback(async () => {
    const isCurrent = readGuard.begin();
    setLoading(true);
    setError(undefined);
    try {
      const result = await getMigrationTask(taskId);
      if (isCurrent()) setTask(result);
    } catch (nextError) {
      if (!isCurrent()) return;
      setTask(undefined);
      setError(migrationErrorMessage(nextError, tr('搬家任务加载失败，请稍后重试。')));
    } finally {
      if (isCurrent()) setLoading(false);
    }
  }, [readGuard, taskId]);

  useEffect(() => {
    void load();
    return () => readGuard.invalidate();
  }, [load, readGuard]);

  const run = async (action: StepAction) => {
    if (!canManage || runRef.current) return;
    runRef.current = true;
    setRunning(action);
    try {
      const next = action === 'convert'
        ? await convertMigrationTask(taskId)
        : action === 'validate' ? await validateMigrationTask(taskId) : await publishMigrationTask(taskId);
      setTask(next);
      message.success(
        action === 'convert' ? tr('转换完成') : action === 'validate' ? tr('校验完成') : tr('模拟发布完成'),
      );
      onChanged();
    } catch (nextError) {
      message.error(migrationErrorMessage(nextError, tr('操作失败，请刷新后重试。')));
      await load();
    } finally {
      runRef.current = false;
      setRunning(undefined);
    }
  };

  const columns: ProColumns<MigrationItem>[] = [
    {
      title: tr('标准商品'), key: 'standard', minWidth: 200,
      render: (_, row) => (
        <div className="tm-migration-cell">
          <Typography.Text ellipsis={{ tooltip: row.standardName }}>{row.standardName || '—'}</Typography.Text>
          <Typography.Text type="secondary">{row.standardCode}</Typography.Text>
        </div>
      ),
    },
    {
      title: tr('来源商品'), key: 'source', minWidth: 220,
      render: (_, row) => <Typography.Text ellipsis={{ tooltip: row.sourceTitle }}>{row.sourceTitle || '—'}</Typography.Text>,
    },
    {
      title: tr('转换后'), key: 'converted', minWidth: 280,
      render: (_, row) => (row.converted ? (
        <div className="tm-migration-cell">
          <Typography.Text ellipsis={{ tooltip: row.converted.title }}>{row.converted.title || '—'}</Typography.Text>
          <Typography.Text type="secondary">
            {[row.converted.category?.path, priceRange(row.converted.skus)].filter(Boolean).join(' · ')}
          </Typography.Text>
        </div>
      ) : '—'),
    },
    { title: tr('状态'), dataIndex: 'status', width: 110, render: (_, row) => <ItemStatusTag status={row.status} /> },
    {
      title: tr('问题与结果'), key: 'issues', minWidth: 320,
      render: (_, row) => (
        <Space direction="vertical" size={4}>
          <IssueList issues={row.issues ?? []} />
          {row.result?.code === 'simulated_created' ? <Typography.Text type="success">{resultText(row.result)}</Typography.Text> : null}
        </Space>
      ),
    },
  ];

  const index = task ? stepIndex(task.status) : 0;
  const finished = task?.status === 'completed';
  const disabled = !canManage || Boolean(running);

  return (
    <>
      <div>
        <Button type="link" icon={<ArrowLeftOutlined />} onClick={onBack} style={{ paddingInline: 0 }}>{tr('返回任务列表')}</Button>
      </div>
      {error ? <ErrorAlert title={tr(error)} actionHint={<Button onClick={() => void load()}>{tr('重新加载')}</Button>} /> : null}
      {task ? (
        <>
          <Alert
            type="warning"
            showIcon
            message={tr('模拟发布：不会调用任何平台接口，也不会创建真实商品。')}
            description={trFormat('类目与字段规则为演示规则（{version}），不是平台官方规则。', { version: task.rules.version })}
          />
          <SectionCard
            title={task.name || tr('未命名任务')}
            description={`${productSourceLabel(task.sourcePlatform)} → ${productSourceLabel(task.targetPlatform)}`}
            headerExtra={<TaskStatusTag status={task.status} />}
          >
            <Steps
              size="small"
              current={finished ? 3 : index}
              items={[
                { title: tr('创建任务') },
                { title: tr('转换格式') },
                { title: tr('校验规则') },
                { title: tr('模拟发布') },
              ]}
            />
            <div className="tm-migration-stats" style={{ marginTop: 24 }}>
              <Statistic title={tr('商品数')} value={task.totalCount} />
              <Statistic title={tr('可发布')} value={task.readyCount} valueStyle={{ color: '#389e0d' }} />
              <Statistic title={tr('需处理')} value={task.blockedCount} valueStyle={task.blockedCount > 0 ? { color: '#cf1322' } : undefined} />
              <Statistic title={tr('模拟发布成功')} value={task.successCount} />
              <Statistic title={tr('模拟发布失败')} value={task.failedCount} valueStyle={task.failedCount > 0 ? { color: '#cf1322' } : undefined} />
              <Statistic title={tr('调价比例')} value={`${task.priceMarkupPct}%`} />
            </div>
            {!finished ? (
              <Space wrap style={{ marginTop: 8 }}>
                {task.status === 'draft' ? (
                  <Button type="primary" loading={running === 'convert'} disabled={disabled} onClick={() => void run('convert')}>{tr('开始转换')}</Button>
                ) : null}
                {task.status === 'converted' ? (
                  <>
                    <Button type="primary" loading={running === 'validate'} disabled={disabled} onClick={() => void run('validate')}>{tr('开始校验')}</Button>
                    <Button loading={running === 'convert'} disabled={disabled} onClick={() => void run('convert')}>{tr('重新转换')}</Button>
                  </>
                ) : null}
                {task.status === 'validated' ? (
                  <>
                    <Popconfirm
                      title={tr('确认模拟发布？')}
                      description={trFormat('将对 {count} 个可发布商品执行模拟发布，不会调用任何平台接口。', { count: task.readyCount })}
                      okText={tr('确认发布')}
                      cancelText={tr('取消')}
                      disabled={disabled || task.readyCount === 0}
                      onConfirm={() => void run('publish')}
                    >
                      <Button type="primary" loading={running === 'publish'} disabled={disabled || task.readyCount === 0}>{tr('模拟发布')}</Button>
                    </Popconfirm>
                    <Button loading={running === 'validate'} disabled={disabled} onClick={() => void run('validate')}>{tr('重新校验')}</Button>
                    <Button loading={running === 'convert'} disabled={disabled} onClick={() => void run('convert')}>{tr('重新转换')}</Button>
                  </>
                ) : null}
                {task.status === 'validated' && task.readyCount === 0 ? (
                  <Typography.Text type="secondary">{tr('没有可发布的商品，请先处理「需处理」的商品。')}</Typography.Text>
                ) : null}
              </Space>
            ) : null}
          </SectionCard>
          <TmProTable<MigrationItem>
            rowKey="id" columns={columns} dataSource={task.items} loading={loading} search={false} options={false}
            headerTitle={tr('商品明细')}
            pagination={{ pageSize: 20, hideOnSinglePage: true }} cardBordered scroll={{ x: 1100 }}
            locale={{ emptyText: tr('任务没有商品') }}
          />
        </>
      ) : null}
    </>
  );
}

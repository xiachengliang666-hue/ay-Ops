import { tr } from '@/i18n';
import { useLanguage } from '@/i18n/useLanguage';
import { useSearchParams } from '@umijs/max';
import { Alert, message } from 'antd';
import { useCallback, useEffect, useMemo, useState } from 'react';
import PermissionGuard from '@/components/PermissionGuard';
import { TmPageContainer } from '@/components/ui';
import { usePermission } from '@/hooks/usePermission';
import {
  createMigrationTask,
  getMigrationOptions,
  migrationErrorMessage,
  type CreateMigrationBody,
} from '@/services/productMigrations';
import { PERMISSIONS } from '@/utils/permission';
import { createTenantReadGuard } from '@/utils/tenantAsync';
import CreateTaskModal from './CreateTaskModal';
import TaskDetailView from './TaskDetailView';
import TaskListView from './TaskListView';
import './index.less';

const FALLBACK_PLATFORMS = ['taobao', 'pinduoduo', 'douyin'];

export default function ProductMigrationsPage() {
  useLanguage();
  const [searchParams, setSearchParams] = useSearchParams();
  const { can, readonly } = usePermission();
  const canManage = !readonly && can(PERMISSIONS.PRODUCT_WRITE);
  const [refreshKey, setRefreshKey] = useState(0);
  const [platforms, setPlatforms] = useState<string[]>(FALLBACK_PLATFORMS);
  const [createOpen, setCreateOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const readGuard = useMemo(createTenantReadGuard, []);
  const taskId = searchParams.get('task');

  useEffect(() => {
    const isCurrent = readGuard.begin();
    getMigrationOptions()
      .then((options) => { if (isCurrent() && options.platforms?.length) setPlatforms(options.platforms); })
      .catch(() => undefined);
    return () => readGuard.invalidate();
  }, [readGuard]);

  const refresh = useCallback(() => setRefreshKey((value) => value + 1), []);

  const openTask = useCallback((id?: string) => {
    const next = new URLSearchParams(searchParams);
    if (id) next.set('task', id);
    else next.delete('task');
    setSearchParams(next);
  }, [searchParams, setSearchParams]);

  const create = async (body: CreateMigrationBody) => {
    if (!canManage || submitting) return;
    setSubmitting(true);
    try {
      const task = await createMigrationTask(body);
      message.success(tr('搬家任务已创建'));
      setCreateOpen(false);
      refresh();
      openTask(task.id);
    } catch (nextError) {
      message.error(migrationErrorMessage(nextError, tr('搬家任务创建失败，请检查填写内容。')));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <PermissionGuard require={PERMISSIONS.PRODUCT_VIEW} showForbiddenPage>
      <TmPageContainer className="tm-migration-page" title={tr('搬家任务')}>
        {!canManage ? <Alert type="info" showIcon message={tr('当前账号为只读模式，无法创建或执行搬家任务。')} /> : null}
        {taskId ? (
          <TaskDetailView key={taskId} taskId={taskId} canManage={canManage} onBack={() => openTask()} onChanged={refresh} />
        ) : (
          <TaskListView canManage={canManage} refreshKey={refreshKey} onCreate={() => setCreateOpen(true)} onOpen={openTask} />
        )}
        <CreateTaskModal open={createOpen} platforms={platforms} submitting={submitting} onCancel={() => setCreateOpen(false)} onSubmit={(body) => void create(body)} />
      </TmPageContainer>
    </PermissionGuard>
  );
}

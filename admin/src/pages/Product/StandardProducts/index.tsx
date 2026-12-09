import { tr, trFormat } from '@/i18n';
import { useLanguage } from '@/i18n/useLanguage';
import { ThunderboltOutlined } from '@ant-design/icons';
import { useSearchParams } from '@umijs/max';
import { Alert, Button, Popconfirm, Tabs, message } from 'antd';
import { useCallback, useRef, useState } from 'react';
import PermissionGuard from '@/components/PermissionGuard';
import { TmPageContainer, TmPageHeaderExtra } from '@/components/ui';
import { usePermission } from '@/hooks/usePermission';
import { runProductMatching, standardProductErrorMessage } from '@/services/standardProducts';
import { PERMISSIONS } from '@/utils/permission';
import MatchReviewTab from './MatchReviewTab';
import StandardLibraryTab from './StandardLibraryTab';
import UnlinkedProductsTab from './UnlinkedProductsTab';
import './index.less';

const TAB_KEYS = ['review', 'library', 'unlinked'] as const;
type TabKey = (typeof TAB_KEYS)[number];

function resolveTab(value: string | null): TabKey {
  return TAB_KEYS.find((key) => key === value) ?? 'review';
}

export default function StandardProductsPage() {
  useLanguage();
  const [searchParams, setSearchParams] = useSearchParams();
  const { can, readonly } = usePermission();
  const canManage = !readonly && can(PERMISSIONS.PRODUCT_WRITE);
  const [refreshKey, setRefreshKey] = useState(0);
  const [running, setRunning] = useState(false);
  const runRef = useRef(false);
  const activeTab = resolveTab(searchParams.get('tab'));

  const refresh = useCallback(() => setRefreshKey((value) => value + 1), []);

  const changeTab = useCallback((key: string) => {
    const next = new URLSearchParams(searchParams);
    next.set('tab', key);
    setSearchParams(next, { replace: true });
  }, [searchParams, setSearchParams]);

  const runMatching = useCallback(async () => {
    if (!canManage || runRef.current) return;
    runRef.current = true;
    setRunning(true);
    try {
      const result = await runProductMatching();
      message.success(trFormat('已扫描 {scanned} 个商品：自动关联 {auto} 个，待审核 {pending} 个，未匹配 {unmatched} 个', {
        scanned: result.scanned,
        auto: result.autoMatched,
        pending: result.pendingReview,
        unmatched: result.unmatched,
      }));
      refresh();
    } catch (nextError) {
      message.error(standardProductErrorMessage(nextError, tr('运行匹配失败，请稍后重试。')));
    } finally {
      runRef.current = false;
      setRunning(false);
    }
  }, [canManage, refresh]);

  return (
    <PermissionGuard require={PERMISSIONS.PRODUCT_VIEW} showForbiddenPage>
      <TmPageContainer
        className="tm-standard-products-page"
        title={tr('标准商品')}
        extra={
          <TmPageHeaderExtra>
            <Popconfirm
              title={tr('运行匹配？')}
              description={tr('将为尚未关联的商品生成匹配结果，不会修改商品或平台数据。')}
              okText={tr('开始匹配')}
              cancelText={tr('取消')}
              disabled={!canManage || running}
              onConfirm={() => void runMatching()}
            >
              <Button type="primary" icon={<ThunderboltOutlined />} loading={running} disabled={!canManage}>{tr('运行匹配')}</Button>
            </Popconfirm>
          </TmPageHeaderExtra>
        }
      >
        {!canManage ? <Alert type="info" showIcon message={tr('当前账号为只读模式，无法运行匹配、确认关联或创建标准商品。')} /> : null}
        <Tabs
          activeKey={activeTab}
          onChange={changeTab}
          items={[
            {
              key: 'review', label: tr('匹配结果'),
              children: <MatchReviewTab canManage={canManage} refreshKey={refreshKey} onRunMatching={() => void runMatching()} onChanged={refresh} />,
            },
            {
              key: 'library', label: tr('标准商品库'),
              children: <StandardLibraryTab canManage={canManage} refreshKey={refreshKey} onChanged={refresh} />,
            },
            {
              key: 'unlinked', label: tr('待处理商品'),
              children: <UnlinkedProductsTab canManage={canManage} refreshKey={refreshKey} onChanged={refresh} />,
            },
          ]}
        />
      </TmPageContainer>
    </PermissionGuard>
  );
}

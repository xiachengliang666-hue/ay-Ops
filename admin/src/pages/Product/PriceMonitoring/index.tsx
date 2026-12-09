import { tr, trFormat } from '@/i18n';
import { useLanguage } from '@/i18n/useLanguage';
import { useSearchParams } from '@umijs/max';
import { Alert, Badge, Tabs } from 'antd';
import { useCallback, useEffect, useMemo, useState } from 'react';
import PermissionGuard from '@/components/PermissionGuard';
import { TmPageContainer } from '@/components/ui';
import { usePermission } from '@/hooks/usePermission';
import { getPriceMonitoringSummary } from '@/services/priceMonitoring';
import { PERMISSIONS } from '@/utils/permission';
import { createTenantReadGuard } from '@/utils/tenantAsync';
import AlertsTab from './AlertsTab';
import ComparisonTab from './ComparisonTab';
import MonitorsTab from './MonitorsTab';
import './index.less';

const TAB_KEYS = ['compare', 'monitors', 'alerts'] as const;
type TabKey = (typeof TAB_KEYS)[number];

function resolveTab(value: string | null): TabKey {
  return TAB_KEYS.find((key) => key === value) ?? 'compare';
}

export default function PriceMonitoringPage() {
  useLanguage();
  const [searchParams, setSearchParams] = useSearchParams();
  const { can, readonly } = usePermission();
  const canManage = !readonly && can(PERMISSIONS.PRODUCT_WRITE);
  const [refreshKey, setRefreshKey] = useState(0);
  const [openAlerts, setOpenAlerts] = useState(0);
  const readGuard = useMemo(createTenantReadGuard, []);
  const activeTab = resolveTab(searchParams.get('tab'));

  const refresh = useCallback(() => setRefreshKey((value) => value + 1), []);

  useEffect(() => {
    const isCurrent = readGuard.begin();
    getPriceMonitoringSummary()
      .then((summary) => { if (isCurrent()) setOpenAlerts(summary.openAlerts); })
      .catch(() => { if (isCurrent()) setOpenAlerts(0); });
    return () => readGuard.invalidate();
  }, [readGuard, refreshKey]);

  const changeTab = useCallback((key: string) => {
    const next = new URLSearchParams(searchParams);
    next.set('tab', key);
    setSearchParams(next, { replace: true });
  }, [searchParams, setSearchParams]);

  return (
    <PermissionGuard require={PERMISSIONS.PRODUCT_VIEW} showForbiddenPage>
      <TmPageContainer className="tm-price-monitoring-page" title={tr('价格监控')}>
        {!canManage ? <Alert type="info" showIcon message={tr('当前账号为只读模式，无法新建监控、记录价格或确认预警。')} /> : null}
        <Tabs
          activeKey={activeTab}
          onChange={changeTab}
          items={[
            {
              key: 'compare', label: tr('跨平台比价'),
              children: <ComparisonTab canManage={canManage} refreshKey={refreshKey} onChanged={refresh} onOpenMonitors={() => changeTab('monitors')} />,
            },
            {
              key: 'monitors', label: tr('链接监控'),
              children: <MonitorsTab canManage={canManage} refreshKey={refreshKey} onChanged={refresh} />,
            },
            {
              key: 'alerts',
              label: (
                <Badge count={openAlerts} size="small" offset={[10, -2]} aria-label={trFormat('{count} 条待处理预警', { count: openAlerts })}>
                  <span>{tr('价格预警')}</span>
                </Badge>
              ),
              children: <AlertsTab canManage={canManage} refreshKey={refreshKey} onChanged={refresh} />,
            },
          ]}
        />
      </TmPageContainer>
    </PermissionGuard>
  );
}

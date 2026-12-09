import { tr, trFormat } from '@/i18n';
import { Tag } from 'antd';
import { productSourceLabel } from '@/constants/userFriendly';
import type { PriceAlert } from '@/services/priceMonitoring';

/** Platforms a price can be tracked on; matches the migration page platform set. */
export function monitorPlatformOptions(): Array<{ value: string; label: string }> {
  return ['taobao', 'pinduoduo', 'douyin'].map((value) => ({ value, label: productSourceLabel(value) }));
}

export function formatMoney(value?: number | null, currency?: string): string {
  if (value === undefined || value === null) return '—';
  return `${currency ? `${currency} ` : ''}${value.toFixed(2)}`;
}

export function formatPercent(value?: number | null): string {
  if (value === undefined || value === null) return '—';
  return `${value > 0 ? '+' : ''}${value.toFixed(1)}%`;
}

/** Resolved at render time so a language switch is reflected without a reload. */
export function MonitorStatusTag({ status }: { status: string }) {
  switch (status) {
    case 'active': return <Tag color="success">{tr('监控中')}</Tag>;
    case 'paused': return <Tag>{tr('已暂停')}</Tag>;
    default: return <Tag>{status || '—'}</Tag>;
  }
}

export function ComparisonStatusTag({ status }: { status: string }) {
  switch (status) {
    case 'ok': return <Tag color="success">{tr('价格正常')}</Tag>;
    case 'below_guide': return <Tag color="error">{tr('低于指导价')}</Tag>;
    case 'no_data': return <Tag>{tr('暂无价格')}</Tag>;
    case 'no_monitor': return <Tag color="warning">{tr('未建监控')}</Tag>;
    default: return <Tag>{status || '—'}</Tag>;
  }
}

export function alertKindLabel(kind: string): string {
  switch (kind) {
    case 'below_target': return tr('低于目标价');
    case 'price_drop': return tr('价格下跌');
    case 'below_guide': return tr('低于指导价');
    default: return kind;
  }
}

export function AlertSeverityTag({ severity }: { severity: string }) {
  return severity === 'critical' ? <Tag color="error">{tr('严重')}</Tag> : <Tag color="warning">{tr('提醒')}</Tag>;
}

export function AlertStatusTag({ status }: { status: string }) {
  return status === 'open' ? <Tag color="processing">{tr('待处理')}</Tag> : <Tag>{tr('已确认')}</Tag>;
}

const num = (value: unknown): string => (typeof value === 'number' ? value.toFixed(2) : String(value ?? '—'));

/** The backend stores kind + numbers only; the sentence is composed here so it is localized. */
export function alertDescription(alert: PriceAlert): string {
  const d = alert.detail ?? {};
  switch (alert.kind) {
    case 'below_target':
      return trFormat('现价 {price} 已达到目标价 {target}', { price: num(d.price), target: num(d.targetPrice) });
    case 'price_drop':
      return trFormat('从 {previous} 降到 {price}，跌幅 {drop}%（阈值 {threshold}%）', {
        previous: num(d.previousPrice), price: num(d.price), drop: num(d.dropPct), threshold: num(d.thresholdPct),
      });
    case 'below_guide':
      return trFormat('现价 {price} 低于最低容忍价 {floor}（指导价 {guide}，低 {below}%）', {
        price: num(d.price), floor: num(d.floorPrice), guide: num(d.guidePrice), below: num(d.belowGuidePct),
      });
    default:
      return '—';
  }
}

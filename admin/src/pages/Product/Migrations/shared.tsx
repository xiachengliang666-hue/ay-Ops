import { tr, trFormat } from '@/i18n';
import { CloseCircleFilled, WarningFilled } from '@ant-design/icons';
import { Space, Tag, Typography } from 'antd';
import { productSourceLabel } from '@/constants/userFriendly';
import type { MigrationIssue, MigrationResult } from '@/services/productMigrations';

export const STEP_ORDER = ['draft', 'converted', 'validated', 'completed'] as const;

/** Index of the last finished step; `publishing` counts as validated until it settles. */
export function stepIndex(status: string): number {
  switch (status) {
    case 'converted': return 1;
    case 'validated':
    case 'publishing': return 2;
    case 'completed': return 3;
    default: return 0;
  }
}

export function TaskStatusTag({ status }: { status: string }) {
  switch (status) {
    case 'draft': return <Tag>{tr('待转换')}</Tag>;
    case 'converted': return <Tag color="processing">{tr('已转换')}</Tag>;
    case 'validated': return <Tag color="cyan">{tr('已校验')}</Tag>;
    case 'publishing': return <Tag color="processing">{tr('发布中')}</Tag>;
    case 'completed': return <Tag color="success">{tr('已完成')}</Tag>;
    default: return <Tag>{status || '—'}</Tag>;
  }
}

export function ItemStatusTag({ status }: { status: string }) {
  switch (status) {
    case 'pending': return <Tag>{tr('待转换')}</Tag>;
    case 'converted': return <Tag color="processing">{tr('已转换')}</Tag>;
    case 'ready': return <Tag color="success">{tr('可发布')}</Tag>;
    case 'blocked': return <Tag color="error">{tr('需处理')}</Tag>;
    case 'published': return <Tag color="success">{tr('已模拟发布')}</Tag>;
    case 'failed': return <Tag color="error">{tr('发布失败')}</Tag>;
    default: return <Tag>{status || '—'}</Tag>;
  }
}

const num = (value: unknown): string => (typeof value === 'number' ? String(Math.round(value * 100) / 100) : String(value ?? '—'));
const platformName = (value: unknown): string => productSourceLabel(typeof value === 'string' ? value : undefined);

/** The backend sends a code plus numbers; the sentence is composed here so it is localized. */
export function issueText(issue: Pick<MigrationIssue, 'code' | 'params'>): string {
  const p = issue.params ?? {};
  switch (issue.code) {
    case 'source_missing':
      return trFormat('{platform} 上没有关联到该标准商品的商品', { platform: platformName(p.platform) });
    case 'already_on_target':
      return trFormat('{platform} 上已有同款商品，搬家会产生重复', { platform: platformName(p.platform) });
    case 'title_truncated':
      return trFormat('标题 {length} 字，已截断到 {max} 字', { length: num(p.length), max: num(p.max) });
    case 'category_unmapped':
      return tr('无法映射到目标平台类目，请调整商品标题后重新转换');
    case 'title_missing':
      return tr('标题为空');
    case 'attribute_missing':
      return trFormat('缺少必填属性：{attribute}', { attribute: String(p.attribute ?? '—') });
    case 'image_missing':
      return trFormat('至少需要 {min} 张图片，当前 {have} 张', { min: num(p.min), have: num(p.have) });
    case 'sku_missing':
      return tr('没有可用的规格');
    case 'price_invalid':
      return trFormat('规格 {sku} 的价格无效', { sku: String(p.skuCode ?? '—') });
    case 'below_min_publish_price':
      return trFormat('规格 {sku} 的价格 {price} 低于最低发布价 {floor}', {
        sku: String(p.skuCode ?? '—'), price: num(p.price), floor: num(p.minPublishPrice),
      });
    default:
      return issue.code;
  }
}

export function resultText(result: MigrationResult): string {
  if (result.code === 'simulated_created') return trFormat('模拟创建成功，编号 {ref}', { ref: result.externalRef ?? '—' });
  return issueText({ code: result.code, params: result.params });
}

export function IssueList({ issues }: { issues: MigrationIssue[] }) {
  if (issues.length === 0) return <span>—</span>;
  return (
    <Space direction="vertical" size={2}>
      {issues.map((issue, index) => (
        <Typography.Text key={`${issue.code}-${index}`} type={issue.severity === 'error' ? 'danger' : 'warning'}>
          {issue.severity === 'error' ? <CloseCircleFilled /> : <WarningFilled />}
          {' '}
          {issueText(issue)}
        </Typography.Text>
      ))}
    </Space>
  );
}

export function priceRange(skus?: Array<{ price?: number }>): string {
  const prices = (skus ?? []).map((s) => s.price).filter((v): v is number => typeof v === 'number');
  if (prices.length === 0) return '—';
  const min = Math.min(...prices);
  const max = Math.max(...prices);
  return min === max ? min.toFixed(2) : `${min.toFixed(2)} – ${max.toFixed(2)}`;
}

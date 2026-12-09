import { tr, trFormat } from '@/i18n';
import { Avatar, Space, Tag, Typography } from 'antd';
import { productSourceLabel } from '@/constants/userFriendly';
import type { MatchSignals, PlatformProductBrief } from '@/services/standardProducts';

export const DEFAULT_STATUS_FILTER = 'pending_review' as const;

/** Only links still awaiting a decision can be confirmed or rejected. */
export function isReviewableStatus(status: string): boolean {
  return status === 'pending_review' || status === 'auto_matched';
}

/** Resolved at render time so a language switch is reflected without a reload. */
export function matchStatusMeta(status: string): { label: string; color: string } | undefined {
  switch (status) {
    case 'pending_review': return { label: tr('待审核'), color: 'warning' };
    case 'auto_matched': return { label: tr('自动关联'), color: 'processing' };
    case 'confirmed': return { label: tr('已确认'), color: 'success' };
    case 'rejected': return { label: tr('已拒绝'), color: 'default' };
    default: return undefined;
  }
}

export function matchStatusFilters(): Array<{ value: string; label: string }> {
  return [
    { value: 'pending_review', label: tr('待审核') },
    { value: 'auto_matched', label: tr('自动关联') },
    { value: 'confirmed', label: tr('已确认') },
    { value: 'rejected', label: tr('已拒绝') },
    { value: 'all', label: tr('全部') },
  ];
}

export const AUTO_MATCH_THRESHOLD = 80;
export const REVIEW_THRESHOLD = 35;

export function MatchStatusTag({ status }: { status: string }) {
  const meta = matchStatusMeta(status);
  return meta ? <Tag color={meta.color}>{meta.label}</Tag> : <Tag>{status || '—'}</Tag>;
}

export function ConfidenceTag({ value }: { value: number }) {
  const color = value >= AUTO_MATCH_THRESHOLD ? 'success' : value >= REVIEW_THRESHOLD ? 'warning' : 'default';
  return <Tag color={color}>{trFormat('{score} 分', { score: value })}</Tag>;
}

export function SignalTags({ signals, manual }: { signals?: MatchSignals; manual?: boolean }) {
  if (manual) return <Tag color="blue">{tr('人工关联')}</Tag>;
  if (!signals) return <span>—</span>;
  const tags: Array<{ key: string; text: string; color?: string }> = [];
  if (signals.code > 0) tags.push({ key: 'code', text: tr('款号一致'), color: 'success' });
  if (signals.brand > 0) tags.push({ key: 'brand', text: tr('品牌一致'), color: 'success' });
  if (signals.brandConflict) tags.push({ key: 'conflict', text: tr('品牌冲突'), color: 'error' });
  if (signals.title > 0) tags.push({ key: 'title', text: tr('标题相似') });
  if (signals.attrs > 0) tags.push({ key: 'attrs', text: tr('属性一致') });
  if (tags.length === 0) return <span>—</span>;
  return (
    <Space size={[4, 4]} wrap>
      {tags.map((tag) => (
        <Tag key={tag.key} color={tag.color} style={{ marginInlineEnd: 0 }}>{tag.text}</Tag>
      ))}
    </Space>
  );
}

export function ProductCell({ product }: { product?: PlatformProductBrief }) {
  if (!product) return <Typography.Text type="secondary">{tr('商品已不存在')}</Typography.Text>;
  const detail = [product.brand, product.modelCode].filter(Boolean).join(' · ');
  return (
    <div className="tm-standard-product-cell">
      <Avatar shape="square" size={44} src={product.imageUrl || undefined}>{(product.title || '?').slice(0, 1)}</Avatar>
      <div className="tm-standard-product-cell__text">
        <Typography.Text ellipsis={{ tooltip: product.title }} className="tm-standard-product-cell__title">{product.title || '—'}</Typography.Text>
        <Space size={6} wrap>
          <Tag style={{ marginInlineEnd: 0 }}>{productSourceLabel(product.source)}</Tag>
          {detail ? <Typography.Text type="secondary">{detail}</Typography.Text> : null}
        </Space>
      </div>
    </div>
  );
}

export function formatPrice(value?: number, currency?: string): string {
  if (value === undefined || value === null) return '—';
  return `${currency ? `${currency} ` : ''}${value.toFixed(2)}`;
}

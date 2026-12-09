import { tr } from '@/i18n';
import { ApiRequestError, getJSON, getWithParams, postJSON } from './request';

export type MatchStatus = 'auto_matched' | 'pending_review' | 'confirmed' | 'rejected';

export type MatchSignals = {
  code: number;
  brand: number;
  title: number;
  attrs: number;
  brandConflict?: boolean;
};

export type StandardProduct = {
  id: string;
  code: string;
  name: string;
  brand?: string;
  modelCode?: string;
  category?: string;
  mainImageUrl?: string;
  status: 'active' | 'archived' | string;
  linkCount: number;
  createdAt: string;
  updatedAt: string;
};

export type PlatformProductBrief = {
  id: string;
  title: string;
  source: string;
  sourceUrl?: string;
  currency?: string;
  imageUrl?: string;
  brand?: string;
  modelCode?: string;
  minPrice?: number;
};

export type StandardProductBrief = {
  id: string;
  code: string;
  name: string;
  brand?: string;
  modelCode?: string;
};

export type ProductMatch = {
  id: string;
  productId: string;
  standardProductId: string;
  confidence: number;
  status: MatchStatus | string;
  matchedBy: 'rule' | 'manual' | string;
  signals?: MatchSignals;
  reviewedAt?: string;
  createdAt: string;
  product?: PlatformProductBrief;
  standardProduct?: StandardProductBrief;
};

export type StandardProductDetail = StandardProduct & { links: ProductMatch[] };

export type Pagination = { page: number; pageSize: number; total: number; totalPages: number };

export type MatchRunResult = {
  scanned: number;
  autoMatched: number;
  pendingReview: number;
  unmatched: number;
};

const enc = encodeURIComponent;

export async function listStandardProducts(params: { keyword?: string; page?: number; pageSize?: number }) {
  return getWithParams<{ list: StandardProduct[]; pagination: Pagination }>('/api/v1/standard-products', params);
}

export async function getStandardProduct(id: string) {
  return getJSON<StandardProductDetail>(`/api/v1/standard-products/${enc(id)}`);
}

export async function createStandardProduct(body: {
  name?: string;
  brand?: string;
  modelCode?: string;
  category?: string;
  fromProductId?: string;
}) {
  return postJSON<StandardProduct>('/api/v1/standard-products', {
    name: body.name ?? '',
    brand: body.brand ?? '',
    modelCode: body.modelCode ?? '',
    category: body.category ?? '',
    fromProductId: body.fromProductId ?? null,
  });
}

export async function attachProductToStandard(standardProductId: string, productId: string) {
  return postJSON<ProductMatch>(`/api/v1/standard-products/${enc(standardProductId)}/links`, { productId });
}

export async function listProductMatches(params: { status?: string; page?: number; pageSize?: number }) {
  return getWithParams<{ list: ProductMatch[]; pagination: Pagination }>('/api/v1/standard-product-matches', params);
}

export async function listUnlinkedProducts(limit = 100) {
  return getWithParams<{ list: PlatformProductBrief[] }>('/api/v1/standard-product-matches/unlinked-products', { limit });
}

export async function runProductMatching(limit = 0) {
  return postJSON<MatchRunResult>('/api/v1/standard-product-matches/run', { limit });
}

export async function confirmProductMatch(id: string) {
  return postJSON<ProductMatch>(`/api/v1/standard-product-matches/${enc(id)}/confirm`, {});
}

export async function rejectProductMatch(id: string) {
  return postJSON<ProductMatch>(`/api/v1/standard-product-matches/${enc(id)}/reject`, {});
}

/** Maps raw API errors to localized, actionable copy; unknown upstream text is not shown verbatim. `fallback` must already be localized. */
export function standardProductErrorMessage(error: unknown, fallback: string): string {
  const raw = error instanceof ApiRequestError ? error.rawMessage : error instanceof Error ? error.message : '';
  const message = raw.toLowerCase();
  if (message.includes('permission denied')) return tr('当前账号没有执行此操作的权限。');
  if (message.includes('does not allow this action')) return tr('该匹配结果已被处理，请刷新后确认最新状态。');
  if (message.includes('standard product conflict')) return tr('该商品已关联标准商品，请刷新后确认。');
  if (message.includes('product not found')) return tr('商品不存在或已被删除，请刷新后重试。');
  if (message.includes('standard product not found')) return tr('标准商品不存在，请刷新后重试。');
  if (message.includes('link not found')) return tr('匹配结果不存在，请刷新后重试。');
  if (message.includes('invalid standard product request')) return tr('填写内容不符合要求，请检查名称和长度后重试。');
  return fallback;
}

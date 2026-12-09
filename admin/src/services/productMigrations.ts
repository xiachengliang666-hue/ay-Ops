import { tr } from '@/i18n';
import { ApiRequestError, getJSON, getWithParams, postJSON } from './request';

export type MigrationTaskStatus = 'draft' | 'converted' | 'validated' | 'publishing' | 'completed';
export type MigrationItemStatus = 'pending' | 'converted' | 'ready' | 'blocked' | 'published' | 'failed';

export type Pagination = { page: number; pageSize: number; total: number; totalPages: number };

export type MigrationTask = {
  id: string;
  name: string;
  sourcePlatform: string;
  targetPlatform: string;
  status: MigrationTaskStatus | string;
  mode: string;
  priceMarkupPct: number;
  totalCount: number;
  readyCount: number;
  blockedCount: number;
  successCount: number;
  failedCount: number;
  convertedAt?: string;
  validatedAt?: string;
  publishedAt?: string;
  createdAt: string;
};

export type MigrationIssue = {
  code: string;
  severity: 'error' | 'warning' | string;
  phase: 'convert' | 'validate' | 'publish' | string;
  params?: Record<string, string | number | undefined>;
};

export type ConvertedSku = { sourceSkuCode: string; skuCode: string; name?: string; price?: number; minPublishPrice?: number };

export type ConvertedListing = {
  title: string;
  category?: { code: string; path: string };
  attributes?: Array<{ name: string; value: string }>;
  images?: string[];
  skus?: ConvertedSku[];
  currency?: string;
};

export type MigrationResult = {
  code: string;
  mode?: string;
  simulated?: boolean;
  externalRef?: string;
  params?: Record<string, string | number | undefined>;
};

export type MigrationItem = {
  id: string;
  standardProductId: string;
  standardCode?: string;
  standardName?: string;
  sourceProductId?: string;
  sourceTitle?: string;
  targetProductId?: string;
  status: MigrationItemStatus | string;
  converted?: ConvertedListing;
  issues?: MigrationIssue[];
  result?: MigrationResult;
};

export type MigrationTaskDetail = MigrationTask & {
  rules: { version: string; titleMax: number; minImages: number; requiredAttrs: string[] };
  items: MigrationItem[];
};

export type MigrationOptions = { platforms: string[]; mode: string; rulesVersion: string; publishAvailable: boolean };

export type CreateMigrationBody = {
  name?: string;
  sourcePlatform: string;
  targetPlatform: string;
  standardProductIds: string[];
  priceMarkupPct: number;
};

const enc = encodeURIComponent;
const BASE = '/api/v1/product-migrations';

export async function getMigrationOptions() {
  return getJSON<MigrationOptions>(`${BASE}/options`);
}

export async function listMigrationTasks(params: { page?: number; pageSize?: number } = {}) {
  return getWithParams<{ list: MigrationTask[]; pagination: Pagination }>(BASE, params);
}

export async function getMigrationTask(id: string) {
  return getJSON<MigrationTaskDetail>(`${BASE}/${enc(id)}`);
}

export async function createMigrationTask(body: CreateMigrationBody) {
  return postJSON<MigrationTaskDetail>(BASE, { ...body, name: body.name ?? '' });
}

export async function convertMigrationTask(id: string) {
  return postJSON<MigrationTaskDetail>(`${BASE}/${enc(id)}/convert`, {});
}

export async function validateMigrationTask(id: string) {
  return postJSON<MigrationTaskDetail>(`${BASE}/${enc(id)}/validate`, {});
}

export async function publishMigrationTask(id: string) {
  return postJSON<MigrationTaskDetail>(`${BASE}/${enc(id)}/publish`, { confirm: true });
}

/** Maps raw API errors to localized copy; `fallback` must already be localized. */
export function migrationErrorMessage(error: unknown, fallback: string): string {
  const raw = error instanceof ApiRequestError ? error.rawMessage : error instanceof Error ? error.message : '';
  const message = raw.toLowerCase();
  if (message.includes('permission denied')) return tr('当前账号没有执行此操作的权限。');
  if (message.includes('invalid product migration request')) return tr('填写内容不符合要求，请检查平台、商品数量和调价比例后重试。');
  if (message.includes('migration task not found')) return tr('搬家任务不存在，请刷新后重试。');
  if (message.includes('standard product not found')) return tr('所选标准商品不存在，请刷新后重试。');
  if (message.includes('does not allow this action')) return tr('任务当前状态不允许此操作，请刷新后确认最新状态。');
  if (message.includes('publisher unavailable')) return tr('发布通道未启用，暂时无法发布。');
  return fallback;
}

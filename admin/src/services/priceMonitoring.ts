import { tr } from '@/i18n';
import { ApiRequestError, deleteJSON, getJSON, getWithParams, postJSON, putJSON } from './request';

export type MonitorStatus = 'active' | 'paused';
export type AlertKind = 'below_target' | 'price_drop' | 'below_guide';
export type AlertStatus = 'open' | 'acknowledged';
export type ComparisonRowStatus = 'ok' | 'below_guide' | 'no_data' | 'no_monitor';

export type Pagination = { page: number; pageSize: number; total: number; totalPages: number };

export type PriceMonitor = {
  id: string;
  name: string;
  platform: string;
  sourceUrl?: string;
  productId?: string;
  productTitle?: string;
  standardProductId?: string;
  standardName?: string;
  currency: string;
  targetPrice?: number;
  dropThresholdPct: number;
  status: MonitorStatus | string;
  lastPrice?: number;
  lastObservedAt?: string;
  belowTarget: boolean;
  createdAt: string;
};

export type PricePoint = { price: number; observedAt: string; source: string };

export type PriceStats = { count: number; min: number; max: number; first: number; latest: number; changePct: number };

export type PriceMonitorDetail = PriceMonitor & { points: PricePoint[]; stats?: PriceStats };

export type PriceAlert = {
  id: string;
  monitorId: string;
  monitorName?: string;
  platform?: string;
  standardProductId?: string;
  standardName?: string;
  kind: AlertKind | string;
  severity: 'warning' | 'critical' | string;
  detail?: Record<string, number | string | undefined>;
  status: AlertStatus | string;
  acknowledgedAt?: string;
  createdAt: string;
};

export type GuidePrice = { guidePrice: number; gapPct: number; currency: string; floorPrice: number };

export type ComparisonRow = {
  productId: string;
  productTitle: string;
  platform: string;
  monitorId?: string;
  latestPrice?: number;
  observedAt?: string;
  gapPct?: number;
  status: ComparisonRowStatus | string;
  monitorStatus?: string;
};

export type ComparisonSeries = { monitorId: string; platform: string; points: PricePoint[] };

export type PriceComparison = {
  standardProduct: { id: string; code: string; name: string; brand?: string; modelCode?: string };
  guide?: GuidePrice;
  rows: ComparisonRow[];
  series: ComparisonSeries[];
  lowestPrice?: number;
  highestPrice?: number;
  spreadPct?: number;
  belowGuideCount: number;
};

export type MonitorFormBody = {
  name: string;
  sourceUrl?: string;
  targetPrice?: number | null;
  dropThresholdPct?: number;
};

const enc = encodeURIComponent;
const BASE = '/api/v1/price-monitoring';

export async function getPriceMonitoringSummary() {
  return getJSON<{ openAlerts: number }>(`${BASE}/summary`);
}

export async function listPriceMonitors(params: { keyword?: string; status?: string; platform?: string; page?: number; pageSize?: number }) {
  return getWithParams<{ list: PriceMonitor[]; pagination: Pagination }>(`${BASE}/monitors`, params);
}

export async function getPriceMonitor(id: string, days = 30) {
  return getWithParams<PriceMonitorDetail>(`${BASE}/monitors/${enc(id)}`, { days });
}

export async function createPriceMonitor(body: MonitorFormBody & { platform: string; productId?: string | null; initialPrice?: number | null }) {
  return postJSON<{ monitor: PriceMonitor; alertsCreated: number }>(`${BASE}/monitors`, {
    name: body.name,
    platform: body.platform,
    sourceUrl: body.sourceUrl ?? '',
    productId: body.productId ?? null,
    targetPrice: body.targetPrice ?? null,
    dropThresholdPct: body.dropThresholdPct ?? 0,
    initialPrice: body.initialPrice ?? null,
  });
}

export async function updatePriceMonitor(id: string, body: MonitorFormBody & { status: string }) {
  return putJSON<PriceMonitor>(`${BASE}/monitors/${enc(id)}`, {
    name: body.name,
    sourceUrl: body.sourceUrl ?? '',
    targetPrice: body.targetPrice ?? null,
    dropThresholdPct: body.dropThresholdPct ?? 0,
    status: body.status,
  });
}

export async function deletePriceMonitor(id: string) {
  return deleteJSON<{ id: string }>(`${BASE}/monitors/${enc(id)}`);
}

export async function recordPrice(id: string, body: { price: number; observedAt?: string }) {
  return postJSON<{ added: number; alertsCreated: number; monitor: PriceMonitor }>(`${BASE}/monitors/${enc(id)}/points`, {
    points: [{ price: body.price, observedAt: body.observedAt ?? new Date().toISOString(), source: 'manual' }],
  });
}

export async function listPriceComparisons(params: { standardProductId?: string; days?: number } = {}) {
  return getWithParams<{ list: PriceComparison[] }>(`${BASE}/comparisons`, params);
}

export async function savePriceGuide(standardProductId: string, body: { guidePrice: number; gapPct?: number }) {
  return putJSON<{ comparison: PriceComparison; alertsCreated: number }>(`${BASE}/comparisons/${enc(standardProductId)}/guide`, {
    guidePrice: body.guidePrice,
    gapPct: body.gapPct ?? null,
  });
}

export async function listPriceAlerts(params: { status?: string; page?: number; pageSize?: number }) {
  return getWithParams<{ list: PriceAlert[]; pagination: Pagination }>(`${BASE}/alerts`, params);
}

export async function acknowledgePriceAlert(id: string) {
  return postJSON<PriceAlert>(`${BASE}/alerts/${enc(id)}/acknowledge`, {});
}

/** Maps raw API errors to localized copy; `fallback` must already be localized. */
export function priceMonitoringErrorMessage(error: unknown, fallback: string): string {
  const raw = error instanceof ApiRequestError ? error.rawMessage : error instanceof Error ? error.message : '';
  const message = raw.toLowerCase();
  if (message.includes('permission denied')) return tr('当前账号没有执行此操作的权限。');
  if (message.includes('invalid price monitor request')) return tr('填写内容不符合要求，请检查价格、平台和链接后重试。');
  if (message.includes('price monitor not found')) return tr('监控不存在或已被删除，请刷新后重试。');
  if (message.includes('price alert not found')) return tr('预警不存在，请刷新后重试。');
  if (message.includes('standard product not found')) return tr('标准商品不存在，请刷新后重试。');
  if (message.includes('product not found')) return tr('商品不存在或已被删除，请刷新后重试。');
  return fallback;
}

import { describe, expect, it } from 'vitest';
import type { PriceAlert } from '@/services/priceMonitoring';
import { alertDescription, alertKindLabel, formatMoney, formatPercent } from './shared';

function alert(kind: string, detail: PriceAlert['detail']): PriceAlert {
  return { id: 'a', monitorId: 'm', kind, severity: 'warning', detail, status: 'open', createdAt: '2026-12-09T00:00:00Z' };
}

describe('price monitoring helpers', () => {
  it('composes localized alert sentences from kind and numbers', () => {
    expect(alertDescription(alert('below_target', { price: 89, targetPrice: 90 }))).toBe('现价 89.00 已达到目标价 90.00');
    expect(alertDescription(alert('price_drop', { price: 90, previousPrice: 100, dropPct: 10, thresholdPct: 8 })))
      .toBe('从 100.00 降到 90.00，跌幅 10.00%（阈值 8.00%）');
    expect(alertDescription(alert('below_guide', { price: 150, floorPrice: 180, guidePrice: 200, belowGuidePct: 25 })))
      .toBe('现价 150.00 低于最低容忍价 180.00（指导价 200.00，低 25.00%）');
  });

  it('labels alert kinds and falls back for unknown ones', () => {
    expect(alertKindLabel('below_target')).toBe('低于目标价');
    expect(alertKindLabel('price_drop')).toBe('价格下跌');
    expect(alertKindLabel('below_guide')).toBe('低于指导价');
    expect(alertDescription(alert('mystery', undefined))).toBe('—');
  });

  it('formats money and percentages', () => {
    expect(formatMoney(12.5, 'CNY')).toBe('CNY 12.50');
    expect(formatMoney(undefined)).toBe('—');
    expect(formatPercent(-8.25)).toBe('-8.3%');
    expect(formatPercent(3)).toBe('+3.0%');
    expect(formatPercent(null)).toBe('—');
  });
});

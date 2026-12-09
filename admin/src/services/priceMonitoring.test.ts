import { describe, expect, it } from 'vitest';
import { ApiRequestError } from './request';
import { priceMonitoringErrorMessage } from './priceMonitoring';

const fallback = '操作失败，请稍后重试。';

function apiError(message: string, code = 40001) {
  return new ApiRequestError({ code, message, data: null });
}

describe('price monitoring service helpers', () => {
  it('maps backend reasons to actionable copy', () => {
    expect(priceMonitoringErrorMessage(apiError('invalid price monitor request'), fallback)).toContain('价格');
    expect(priceMonitoringErrorMessage(apiError('price monitor not found', 40401), fallback)).toContain('监控不存在');
    expect(priceMonitoringErrorMessage(apiError('price alert not found', 40401), fallback)).toContain('预警不存在');
    expect(priceMonitoringErrorMessage(apiError('standard product not found', 40401), fallback)).toContain('标准商品不存在');
    expect(priceMonitoringErrorMessage(apiError('product not found', 40401), fallback)).toContain('商品不存在');
    expect(priceMonitoringErrorMessage(apiError('price monitoring permission denied', 40301), fallback)).toContain('没有');
  });

  it('falls back instead of leaking unknown upstream text', () => {
    expect(priceMonitoringErrorMessage(apiError('pq: relation "x" does not exist', 50000), fallback)).toBe(fallback);
    expect(priceMonitoringErrorMessage('not an error', fallback)).toBe(fallback);
  });
});

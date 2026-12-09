import { describe, expect, it } from 'vitest';
import { ApiRequestError } from './request';
import { migrationErrorMessage } from './productMigrations';

const fallback = '操作失败，请稍后重试。';

function apiError(message: string, code = 40001) {
  return new ApiRequestError({ code, message, data: null });
}

describe('product migration service helpers', () => {
  it('maps backend reasons to actionable copy', () => {
    expect(migrationErrorMessage(apiError('invalid product migration request'), fallback)).toContain('调价比例');
    expect(migrationErrorMessage(apiError('migration task not found', 40401), fallback)).toContain('搬家任务不存在');
    expect(migrationErrorMessage(apiError('standard product not found', 40401), fallback)).toContain('标准商品不存在');
    expect(migrationErrorMessage(apiError('migration task state does not allow this action', 40901), fallback)).toContain('状态');
    expect(migrationErrorMessage(apiError('migration publisher unavailable', 50000), fallback)).toContain('发布通道');
  });

  it('falls back instead of leaking unknown upstream text', () => {
    expect(migrationErrorMessage(apiError('pq: deadlock detected', 50000), fallback)).toBe(fallback);
    expect(migrationErrorMessage(undefined, fallback)).toBe(fallback);
  });
});

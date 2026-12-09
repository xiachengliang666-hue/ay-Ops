import { describe, expect, it } from 'vitest';
import { supportedLanguages, translateMessage } from '@/i18n/dictionaries';
import { ApiRequestError } from './request';
import { standardProductErrorMessage } from './standardProducts';

const fallback = '操作失败，请稍后重试。';

function apiError(message: string, code = 40901) {
  return new ApiRequestError({ code, message, data: null });
}

describe('standard product service helpers', () => {
  it('maps backend reasons to actionable copy', () => {
    expect(standardProductErrorMessage(apiError('standard product link state does not allow this action'), fallback)).toContain('已被处理');
    expect(standardProductErrorMessage(apiError('standard product conflict'), fallback)).toContain('已关联');
    expect(standardProductErrorMessage(apiError('standard product permission denied', 40301), fallback)).toContain('没有');
    expect(standardProductErrorMessage(apiError('product not found', 40401), fallback)).toContain('商品不存在');
  });

  it('falls back instead of leaking unknown upstream text', () => {
    expect(standardProductErrorMessage(apiError('pq: relation "x" does not exist', 50000), fallback)).toBe(fallback);
    expect(standardProductErrorMessage('not an error', fallback)).toBe(fallback);
  });

  it('has a translation for every mapped message in every non-Chinese language', () => {
    const sources = [
      '当前账号没有执行此操作的权限。',
      '该匹配结果已被处理，请刷新后确认最新状态。',
      '该商品已关联标准商品，请刷新后确认。',
      '商品不存在或已被删除，请刷新后重试。',
      '标准商品不存在，请刷新后重试。',
      '匹配结果不存在，请刷新后重试。',
      '填写内容不符合要求，请检查名称和长度后重试。',
    ];
    for (const language of supportedLanguages.slice(1)) {
      for (const source of sources) {
        expect(translateMessage(language, source)).not.toBe(source);
      }
    }
  });
});

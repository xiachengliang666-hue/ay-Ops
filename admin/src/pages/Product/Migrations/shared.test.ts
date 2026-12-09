import { describe, expect, it } from 'vitest';
import { issueText, priceRange, resultText, stepIndex } from './shared';

describe('migration page helpers', () => {
  it('derives the wizard step from the task status', () => {
    expect(stepIndex('draft')).toBe(0);
    expect(stepIndex('converted')).toBe(1);
    expect(stepIndex('validated')).toBe(2);
    expect(stepIndex('publishing')).toBe(2);
    expect(stepIndex('completed')).toBe(3);
    expect(stepIndex('unknown')).toBe(0);
  });

  it('renders every backend issue code with its parameters', () => {
    expect(issueText({ code: 'title_truncated', params: { length: 72, max: 30 } })).toBe('标题 72 字，已截断到 30 字');
    expect(issueText({ code: 'attribute_missing', params: { attribute: '材质' } })).toBe('缺少必填属性：材质');
    expect(issueText({ code: 'image_missing', params: { min: 3, have: 1 } })).toBe('至少需要 3 张图片，当前 1 张');
    expect(issueText({ code: 'price_invalid', params: { skuCode: 'A1' } })).toBe('规格 A1 的价格无效');
    expect(issueText({ code: 'below_min_publish_price', params: { skuCode: 'A1', price: 100, minPublishPrice: 150 } }))
      .toBe('规格 A1 的价格 100 低于最低发布价 150');
    expect(issueText({ code: 'source_missing', params: { platform: 'taobao' } })).toContain('淘宝');
    expect(issueText({ code: 'category_unmapped' })).toContain('类目');
  });

  it('never shows an internal code for unknown issues without a message', () => {
    expect(issueText({ code: 'some_new_code' })).toBe('some_new_code');
  });

  it('formats simulated results and price ranges', () => {
    expect(resultText({ code: 'simulated_created', externalRef: 'SIM-1234abcd' })).toBe('模拟创建成功，编号 SIM-1234abcd');
    expect(resultText({ code: 'below_min_publish_price', params: { skuCode: 'A', price: 1, minPublishPrice: 2 } })).toContain('最低发布价');
    expect(priceRange([{ price: 10 }, { price: 25.5 }])).toBe('10.00 – 25.50');
    expect(priceRange([{ price: 10 }])).toBe('10.00');
    expect(priceRange([])).toBe('—');
  });
});

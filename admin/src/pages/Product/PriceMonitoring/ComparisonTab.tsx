import { tr, trFormat } from '@/i18n';
import type { ProColumns } from '@ant-design/pro-components';
import { Button, Form, InputNumber, Modal, Select, Space, Statistic, Typography, message } from 'antd';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { EmptyState, ErrorAlert, SectionCard, TmProTable } from '@/components/ui';
import { productSourceLabel } from '@/constants/userFriendly';
import {
  listPriceComparisons,
  priceMonitoringErrorMessage,
  savePriceGuide,
  type ComparisonRow,
  type PriceComparison,
} from '@/services/priceMonitoring';
import { formatDateTime } from '@/utils/formatTime';
import { createTenantReadGuard } from '@/utils/tenantAsync';
import PriceChart, { CHART_COLORS, type ChartReference, type ChartSeries } from './PriceChart';
import { ComparisonStatusTag, formatMoney, formatPercent } from './shared';

type Props = {
  canManage: boolean;
  refreshKey: number;
  onChanged: () => void;
  onOpenMonitors: () => void;
};

type GuideValues = { guidePrice: number; gapPct: number };

const DEFAULT_GAP_PCT = 10;

function chartFor(comparison: PriceComparison): { series: ChartSeries[]; references: ChartReference[] } {
  const series = comparison.series.map((item, index) => ({
    key: item.monitorId,
    label: productSourceLabel(item.platform),
    color: CHART_COLORS[index % CHART_COLORS.length],
    points: item.points,
  }));
  const references: ChartReference[] = comparison.guide
    ? [{ key: 'floor', label: tr('最低容忍价'), value: comparison.guide.floorPrice, color: '#ff4d4f' }]
    : [];
  return { series, references };
}

export default function ComparisonTab({ canManage, refreshKey, onChanged, onOpenMonitors }: Props) {
  const [form] = Form.useForm<GuideValues>();
  const [days, setDays] = useState(30);
  const [list, setList] = useState<PriceComparison[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string>();
  const [editing, setEditing] = useState<PriceComparison>();
  const [submitting, setSubmitting] = useState(false);
  const readGuard = useMemo(createTenantReadGuard, []);
  const submitRef = useRef(false);

  const load = useCallback(async () => {
    const isCurrent = readGuard.begin();
    setLoading(true);
    setError(undefined);
    try {
      const result = await listPriceComparisons({ days });
      if (isCurrent()) setList(result.list || []);
    } catch (nextError) {
      if (!isCurrent()) return;
      setList([]);
      setError(priceMonitoringErrorMessage(nextError, tr('比价数据加载失败，请稍后重试。')));
    } finally {
      if (isCurrent()) setLoading(false);
    }
  }, [readGuard, days]);

  useEffect(() => {
    void load();
    return () => readGuard.invalidate();
  }, [load, readGuard, refreshKey]);

  const openGuide = (comparison: PriceComparison) => {
    form.setFieldsValue({ guidePrice: comparison.guide?.guidePrice, gapPct: comparison.guide?.gapPct ?? DEFAULT_GAP_PCT });
    setEditing(comparison);
  };

  const submitGuide = async (values: GuideValues) => {
    if (!canManage || !editing || submitRef.current) return;
    submitRef.current = true;
    setSubmitting(true);
    try {
      const result = await savePriceGuide(editing.standardProduct.id, { guidePrice: values.guidePrice, gapPct: values.gapPct });
      message.success(tr('指导价已保存'));
      if (result.alertsCreated > 0) message.warning(trFormat('已生成 {count} 条价格预警，请到「价格预警」查看', { count: result.alertsCreated }));
      setEditing(undefined);
      onChanged();
    } catch (nextError) {
      message.error(priceMonitoringErrorMessage(nextError, tr('指导价保存失败，请检查填写内容。')));
    } finally {
      submitRef.current = false;
      setSubmitting(false);
    }
  };

  const columns = (currency?: string): ProColumns<ComparisonRow>[] => [
    {
      title: tr('平台商品'), key: 'product', minWidth: 220,
      render: (_, row) => (
        <div className="tm-price-cell">
          <Typography.Text ellipsis={{ tooltip: row.productTitle }}>{row.productTitle}</Typography.Text>
          <Typography.Text type="secondary">{productSourceLabel(row.platform)}</Typography.Text>
        </div>
      ),
    },
    { title: tr('现价'), key: 'price', width: 110, render: (_, row) => formatMoney(row.latestPrice, currency) },
    { title: tr('较指导价'), key: 'gap', width: 100, render: (_, row) => formatPercent(row.gapPct) },
    { title: tr('最近记录'), key: 'at', width: 160, render: (_, row) => (row.observedAt ? formatDateTime(row.observedAt) : '—') },
    { title: tr('状态'), key: 'status', width: 110, render: (_, row) => <ComparisonStatusTag status={row.status} /> },
  ];

  return (
    <div className="tm-price-compare">
      {error ? <ErrorAlert title={tr(error)} actionHint={<Button onClick={() => void load()}>{tr('重新加载')}</Button>} /> : null}
      <div className="tm-price-compare__bar">
        <Typography.Text type="secondary">{trFormat('共 {count} 个标准商品', { count: list.length })}</Typography.Text>
        <Space wrap>
          <Select
            aria-label={tr('走势范围')}
            value={days}
            style={{ width: 140 }}
            onChange={setDays}
            options={[
              { value: 14, label: tr('最近 14 天') },
              { value: 30, label: tr('最近 30 天') },
              { value: 90, label: tr('最近 90 天') },
            ]}
          />
          <Button loading={loading} onClick={() => void load()}>{tr('刷新列表')}</Button>
        </Space>
      </div>

      {!loading && !error && list.length === 0 ? (
        <EmptyState
          title={tr('还没有可比价的标准商品')}
          description={tr('先在「标准商品」中把各平台的同款商品关联起来，再为这些商品建立价格监控。')}
          actionLabel={tr('前往标准商品')}
          actionPath="/product/standard-products"
        />
      ) : null}

      {list.map((comparison) => {
        const { series, references } = chartFor(comparison);
        const currency = comparison.guide?.currency;
        const hasLinks = comparison.rows.length > 0;
        return (
          <SectionCard
            key={comparison.standardProduct.id}
            title={comparison.standardProduct.name}
            description={[comparison.standardProduct.code, comparison.standardProduct.brand].filter(Boolean).join(' · ')}
            headerExtra={
              <Button size="small" disabled={!canManage} onClick={() => openGuide(comparison)}>
                {comparison.guide ? tr('调整指导价') : tr('设置指导价')}
              </Button>
            }
          >
            <div className="tm-price-stats">
              <Statistic title={tr('指导价')} value={comparison.guide ? formatMoney(comparison.guide.guidePrice, currency) : '—'} />
              <Statistic title={tr('最低容忍价')} value={comparison.guide ? formatMoney(comparison.guide.floorPrice, currency) : '—'} />
              <Statistic title={tr('各平台最低价')} value={formatMoney(comparison.lowestPrice, currency)} />
              <Statistic title={tr('平台价差')} value={comparison.spreadPct === undefined ? '—' : `${comparison.spreadPct.toFixed(1)}%`} />
              <Statistic
                title={tr('低于指导价的平台')}
                value={comparison.belowGuideCount}
                valueStyle={comparison.belowGuideCount > 0 ? { color: '#cf1322' } : undefined}
              />
            </div>
            {hasLinks ? (
              <div className="tm-price-compare__body">
                <TmProTable<ComparisonRow>
                  rowKey="productId" columns={columns(currency)} dataSource={comparison.rows} search={false} options={false}
                  pagination={false} cardBordered={false} scroll={{ x: 640 }}
                />
                {series.some((item) => item.points.length > 0) ? (
                  <PriceChart series={series} references={references} />
                ) : (
                  <Typography.Paragraph type="secondary">
                    {tr('这些商品还没有价格记录。')}
                    {' '}
                    <Button type="link" size="small" onClick={onOpenMonitors}>{tr('去建立监控')}</Button>
                  </Typography.Paragraph>
                )}
              </div>
            ) : (
              <Typography.Paragraph type="secondary">{tr('该标准商品还没有关联的平台商品。')}</Typography.Paragraph>
            )}
          </SectionCard>
        );
      })}

      <Modal
        title={editing ? trFormat('指导价 · {name}', { name: editing.standardProduct.name }) : tr('指导价')}
        open={Boolean(editing)}
        confirmLoading={submitting}
        okText={tr('保存指导价')}
        cancelText={tr('取消')}
        onCancel={() => !submitting && setEditing(undefined)}
        onOk={() => form.submit()}
        destroyOnClose
      >
        <Form form={form} layout="vertical" preserve={false} onFinish={(values) => void submitGuide(values)}>
          <Form.Item label={tr('指导价')} name="guidePrice" rules={[{ required: true, message: tr('请输入指导价') }]}>
            <InputNumber min={0.01} max={1000000000} precision={2} style={{ width: '100%' }} autoFocus />
          </Form.Item>
          <Form.Item
            label={tr('容忍价差（%）')}
            name="gapPct"
            extra={tr('任一平台价格低于「指导价 × (1 − 容忍价差)」时，视为乱价并生成严重预警。')}
            rules={[{ required: true, message: tr('请输入容忍价差') }]}
          >
            <InputNumber min={0} max={90} precision={1} style={{ width: '100%' }} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}

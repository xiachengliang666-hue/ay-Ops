import { tr, trFormat } from '@/i18n';
import type { ProColumns } from '@ant-design/pro-components';
import { Descriptions, Statistic, Tag, Typography } from 'antd';
import AppDrawer from '@/components/AppDrawer';
import { ErrorAlert, TmProTable } from '@/components/ui';
import { productSourceLabel } from '@/constants/userFriendly';
import type { PriceMonitorDetail, PricePoint } from '@/services/priceMonitoring';
import { formatDateTime } from '@/utils/formatTime';
import PriceChart, { CHART_COLORS, type ChartReference } from './PriceChart';
import { MonitorStatusTag, formatMoney, formatPercent } from './shared';

type Props = {
  open: boolean;
  loading: boolean;
  error?: string;
  detail?: PriceMonitorDetail;
  onClose: () => void;
};

export default function MonitorDrawer({ open, loading, error, detail, onClose }: Props) {
  const columns: ProColumns<PricePoint>[] = [
    { title: tr('时间'), dataIndex: 'observedAt', width: 170, renderText: (value: string) => formatDateTime(value) },
    { title: tr('价格'), dataIndex: 'price', width: 120, renderText: (value: number) => formatMoney(value, detail?.currency) },
    {
      title: tr('来源'), dataIndex: 'source', width: 100,
      render: (_, row) => (row.source === 'import' ? <Tag>{tr('导入')}</Tag> : <Tag color="blue">{tr('手动录入')}</Tag>),
    },
  ];
  const references: ChartReference[] = detail?.targetPrice
    ? [{ key: 'target', label: tr('目标价'), value: detail.targetPrice, color: '#52c41a' }]
    : [];
  const recent = detail ? [...detail.points].reverse() : [];

  return (
    <AppDrawer title={detail ? trFormat('价格监控 · {name}', { name: detail.name }) : tr('价格监控详情')} open={open} onClose={onClose}>
      {error ? <ErrorAlert title={tr(error)} /> : null}
      {loading ? <Typography.Text type="secondary">{tr('正在加载')}</Typography.Text> : null}
      {detail ? (
        <>
          <div className="tm-price-stats">
            <Statistic title={tr('现价')} value={formatMoney(detail.lastPrice, detail.currency)} />
            <Statistic title={tr('近期最低')} value={formatMoney(detail.stats?.min, detail.currency)} />
            <Statistic title={tr('近期最高')} value={formatMoney(detail.stats?.max, detail.currency)} />
            <Statistic title={tr('区间涨跌')} value={formatPercent(detail.stats?.changePct)} />
          </div>
          {detail.points.length > 0 ? (
            <PriceChart
              series={[{ key: detail.id, label: productSourceLabel(detail.platform), color: CHART_COLORS[0], points: detail.points }]}
              references={references}
            />
          ) : (
            <Typography.Paragraph type="secondary">{tr('还没有价格记录，请先在列表中点击「记录价格」。')}</Typography.Paragraph>
          )}
          <Descriptions size="small" column={1} bordered style={{ marginTop: 16 }}>
            <Descriptions.Item label={tr('平台')}>{productSourceLabel(detail.platform)}</Descriptions.Item>
            <Descriptions.Item label={tr('状态')}><MonitorStatusTag status={detail.status} /></Descriptions.Item>
            <Descriptions.Item label={tr('关联商品')}>{detail.productTitle || '—'}</Descriptions.Item>
            <Descriptions.Item label={tr('标准商品')}>{detail.standardName || '—'}</Descriptions.Item>
            <Descriptions.Item label={tr('目标价')}>{formatMoney(detail.targetPrice, detail.currency)}</Descriptions.Item>
            <Descriptions.Item label={tr('下跌预警阈值（%）')}>{detail.dropThresholdPct > 0 ? `${detail.dropThresholdPct}%` : '—'}</Descriptions.Item>
            <Descriptions.Item label={tr('商品链接')}>
              {detail.sourceUrl ? <Typography.Link href={detail.sourceUrl} target="_blank" rel="noreferrer noopener">{detail.sourceUrl}</Typography.Link> : '—'}
            </Descriptions.Item>
          </Descriptions>
          <Typography.Title level={5} style={{ marginTop: 24 }}>{tr('价格记录')}</Typography.Title>
          <TmProTable<PricePoint>
            rowKey={(row) => `${row.observedAt}-${row.price}`} columns={columns} dataSource={recent} search={false} options={false}
            pagination={{ pageSize: 10, hideOnSinglePage: true }} cardBordered={false} scroll={{ x: 420 }}
            locale={{ emptyText: tr('暂无价格记录') }}
          />
        </>
      ) : null}
    </AppDrawer>
  );
}

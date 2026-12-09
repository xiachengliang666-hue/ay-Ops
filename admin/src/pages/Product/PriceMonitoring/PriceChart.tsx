import { tr, trFormat } from '@/i18n';
import { Space, Tag } from 'antd';
import type { PricePoint } from '@/services/priceMonitoring';

export type ChartSeries = { key: string; label: string; color: string; points: PricePoint[] };
export type ChartReference = { key: string; label: string; value: number; color: string };

type Props = {
  series: ChartSeries[];
  references?: ChartReference[];
  height?: number;
};

const WIDTH = 640;
const PAD = { top: 14, right: 16, bottom: 26, left: 52 };

export const CHART_COLORS = ['#1677ff', '#13a8a8', '#722ed1', '#fa8c16', '#eb2f96'];

function shortDate(ms: number): string {
  const d = new Date(ms);
  return `${d.getMonth() + 1}/${d.getDate()}`;
}

/** Dependency-free line chart; all geometry derives from the data so it needs no chart library. */
export default function PriceChart({ series, references = [], height = 220 }: Props) {
  const drawable = series.filter((s) => s.points.length > 0);
  if (drawable.length === 0) return null;

  const times = drawable.flatMap((s) => s.points.map((p) => new Date(p.observedAt).getTime()));
  const prices = [...drawable.flatMap((s) => s.points.map((p) => p.price)), ...references.map((r) => r.value)];
  const minT = Math.min(...times);
  const maxT = Math.max(...times);
  const rawMin = Math.min(...prices);
  const rawMax = Math.max(...prices);
  const span = rawMax - rawMin || Math.max(rawMax * 0.1, 1);
  const minP = rawMin - span * 0.1;
  const maxP = rawMax + span * 0.1;

  const innerW = WIDTH - PAD.left - PAD.right;
  const innerH = height - PAD.top - PAD.bottom;
  const x = (t: number) => PAD.left + (maxT === minT ? innerW / 2 : ((t - minT) / (maxT - minT)) * innerW);
  const y = (p: number) => PAD.top + (1 - (p - minP) / (maxP - minP)) * innerH;
  const ticks = [0, 1, 2, 3].map((i) => minP + ((maxP - minP) * i) / 3);

  const summary = drawable
    .map((s) => {
      const last = s.points[s.points.length - 1];
      return `${s.label} ${last.price.toFixed(2)}`;
    })
    .join('; ');

  return (
    <div className="tm-price-chart">
      <svg
        viewBox={`0 0 ${WIDTH} ${height}`}
        width="100%"
        role="img"
        aria-label={trFormat('价格走势图：{summary}', { summary })}
        preserveAspectRatio="xMidYMid meet"
      >
        {ticks.map((tick) => (
          <g key={tick}>
            <line x1={PAD.left} x2={WIDTH - PAD.right} y1={y(tick)} y2={y(tick)} stroke="currentColor" strokeOpacity={0.1} />
            <text x={PAD.left - 8} y={y(tick) + 4} textAnchor="end" fontSize={11} fill="currentColor" fillOpacity={0.55}>{tick.toFixed(0)}</text>
          </g>
        ))}
        <text x={PAD.left} y={height - 6} fontSize={11} fill="currentColor" fillOpacity={0.55}>{shortDate(minT)}</text>
        {maxT !== minT ? (
          <text x={WIDTH - PAD.right} y={height - 6} textAnchor="end" fontSize={11} fill="currentColor" fillOpacity={0.55}>{shortDate(maxT)}</text>
        ) : null}
        {references.map((ref) => (
          <g key={ref.key}>
            <line x1={PAD.left} x2={WIDTH - PAD.right} y1={y(ref.value)} y2={y(ref.value)} stroke={ref.color} strokeDasharray="5 4" strokeWidth={1.2} />
            <text x={WIDTH - PAD.right} y={y(ref.value) - 4} textAnchor="end" fontSize={11} fill={ref.color}>{`${ref.label} ${ref.value.toFixed(2)}`}</text>
          </g>
        ))}
        {drawable.map((s) => {
          const coords = s.points.map((p) => `${x(new Date(p.observedAt).getTime()).toFixed(1)},${y(p.price).toFixed(1)}`);
          const lastPoint = s.points[s.points.length - 1];
          return (
            <g key={s.key}>
              {coords.length > 1 ? <polyline points={coords.join(' ')} fill="none" stroke={s.color} strokeWidth={2} strokeLinejoin="round" /> : null}
              <circle cx={x(new Date(lastPoint.observedAt).getTime())} cy={y(lastPoint.price)} r={3.5} fill={s.color} />
            </g>
          );
        })}
      </svg>
      <Space size={[8, 4]} wrap className="tm-price-chart__legend" aria-label={tr('图例')}>
        {drawable.map((s) => (
          <Tag key={s.key} color={s.color} style={{ marginInlineEnd: 0 }}>{s.label}</Tag>
        ))}
      </Space>
    </div>
  );
}

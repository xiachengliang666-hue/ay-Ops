import { tr, trFormat } from '@/i18n';
import { PlusOutlined } from '@ant-design/icons';
import type { ProColumns } from '@ant-design/pro-components';
import { Button, Form, Input, InputNumber, Modal, Popconfirm, Select, Space, Tag, Typography, message } from 'antd';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { EmptyState, ErrorAlert, TmProTable } from '@/components/ui';
import { productSourceLabel } from '@/constants/userFriendly';
import {
  createPriceMonitor,
  deletePriceMonitor,
  getPriceMonitor,
  listPriceMonitors,
  priceMonitoringErrorMessage,
  recordPrice,
  updatePriceMonitor,
  type PriceMonitor,
  type PriceMonitorDetail,
} from '@/services/priceMonitoring';
import { formatDateTime } from '@/utils/formatTime';
import { createTenantReadGuard } from '@/utils/tenantAsync';
import MonitorDrawer from './MonitorDrawer';
import MonitorFormModal, { type MonitorFormValues } from './MonitorFormModal';
import { MonitorStatusTag, formatMoney, monitorPlatformOptions } from './shared';

type Props = {
  canManage: boolean;
  refreshKey: number;
  onChanged: () => void;
};

export default function MonitorsTab({ canManage, refreshKey, onChanged }: Props) {
  const [priceForm] = Form.useForm<{ price: number }>();
  const [keyword, setKeyword] = useState('');
  const [status, setStatus] = useState<string>();
  const [platform, setPlatform] = useState<string>();
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [rows, setRows] = useState<PriceMonitor[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string>();
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<PriceMonitor>();
  const [submitting, setSubmitting] = useState(false);
  const [recording, setRecording] = useState<PriceMonitor>();
  const [busyId, setBusyId] = useState<string>();
  const [detail, setDetail] = useState<PriceMonitorDetail>();
  const [detailOpen, setDetailOpen] = useState(false);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState<string>();
  const readGuard = useMemo(createTenantReadGuard, []);
  const detailGuard = useMemo(createTenantReadGuard, []);
  const busyRef = useRef(false);
  const platformOptions = useMemo(monitorPlatformOptions, []);

  const load = useCallback(async () => {
    const isCurrent = readGuard.begin();
    setLoading(true);
    setError(undefined);
    try {
      const result = await listPriceMonitors({ keyword: keyword.trim() || undefined, status, platform, page, pageSize });
      if (!isCurrent()) return;
      setRows(result.list || []);
      setTotal(result.pagination?.total ?? 0);
    } catch (nextError) {
      if (!isCurrent()) return;
      setRows([]);
      setTotal(0);
      setError(priceMonitoringErrorMessage(nextError, tr('价格监控加载失败，请稍后重试。')));
    } finally {
      if (isCurrent()) setLoading(false);
    }
  }, [readGuard, keyword, status, platform, page, pageSize]);

  useEffect(() => {
    void load();
    return () => readGuard.invalidate();
  }, [load, readGuard, refreshKey]);

  useEffect(() => () => detailGuard.invalidate(), [detailGuard]);

  /** Serialises writes so a double click cannot submit twice. */
  const guarded = async (id: string | undefined, action: () => Promise<void>, failure: string) => {
    if (!canManage || busyRef.current) return;
    busyRef.current = true;
    setBusyId(id);
    setSubmitting(true);
    try {
      await action();
    } catch (nextError) {
      message.error(priceMonitoringErrorMessage(nextError, failure));
    } finally {
      busyRef.current = false;
      setBusyId(undefined);
      setSubmitting(false);
    }
  };

  const alertNotice = (created: number) => {
    if (created > 0) message.warning(trFormat('已生成 {count} 条价格预警，请到「价格预警」查看', { count: created }));
  };

  const openDetail = async (row: PriceMonitor) => {
    const isCurrent = detailGuard.begin();
    setDetail(undefined);
    setDetailError(undefined);
    setDetailOpen(true);
    setDetailLoading(true);
    try {
      const result = await getPriceMonitor(row.id);
      if (isCurrent()) setDetail(result);
    } catch (nextError) {
      if (isCurrent()) setDetailError(priceMonitoringErrorMessage(nextError, tr('监控详情加载失败，请稍后重试。')));
    } finally {
      if (isCurrent()) setDetailLoading(false);
    }
  };

  const closeDetail = () => {
    detailGuard.invalidate();
    setDetailOpen(false);
    setDetail(undefined);
    setDetailError(undefined);
    setDetailLoading(false);
  };

  const submitForm = (values: MonitorFormValues) => guarded(undefined, async () => {
    if (editing) {
      await updatePriceMonitor(editing.id, {
        name: values.name.trim(), sourceUrl: values.sourceUrl?.trim(), targetPrice: values.targetPrice ?? null,
        dropThresholdPct: values.dropThresholdPct ?? 0, status: editing.status,
      });
      message.success(tr('监控已保存'));
    } else {
      const result = await createPriceMonitor({
        name: values.name.trim(), platform: values.platform, sourceUrl: values.sourceUrl?.trim(),
        productId: values.productId ?? null, targetPrice: values.targetPrice ?? null,
        dropThresholdPct: values.dropThresholdPct ?? 0, initialPrice: values.initialPrice ?? null,
      });
      message.success(tr('监控已创建'));
      alertNotice(result.alertsCreated);
    }
    setFormOpen(false);
    onChanged();
  }, editing ? tr('监控保存失败，请检查填写内容。') : tr('监控创建失败，请检查填写内容。'));

  const submitPrice = (values: { price: number }) => guarded(recording?.id, async () => {
    if (!recording) return;
    const result = await recordPrice(recording.id, { price: values.price });
    message.success(tr('价格已记录'));
    alertNotice(result.alertsCreated);
    setRecording(undefined);
    onChanged();
  }, tr('价格记录失败，请检查填写内容。'));

  const toggleStatus = (row: PriceMonitor) => guarded(row.id, async () => {
    const next = row.status === 'active' ? 'paused' : 'active';
    await updatePriceMonitor(row.id, {
      name: row.name, sourceUrl: row.sourceUrl, targetPrice: row.targetPrice ?? null,
      dropThresholdPct: row.dropThresholdPct, status: next,
    });
    message.success(next === 'paused' ? tr('监控已暂停') : tr('监控已恢复'));
    onChanged();
  }, tr('操作失败，请刷新后重试。'));

  const remove = (row: PriceMonitor) => guarded(row.id, async () => {
    await deletePriceMonitor(row.id);
    message.success(tr('监控已删除'));
    onChanged();
  }, tr('监控删除失败，请刷新后重试。'));

  const disabled = !canManage || Boolean(busyId);
  const columns: ProColumns<PriceMonitor>[] = [
    {
      title: tr('监控'), key: 'name', minWidth: 260,
      render: (_, row) => (
        <div className="tm-price-cell">
          <Typography.Text ellipsis={{ tooltip: row.name }}>{row.name}</Typography.Text>
          <Space size={6} wrap>
            <Tag style={{ marginInlineEnd: 0 }}>{productSourceLabel(row.platform)}</Tag>
            {row.standardName ? <Typography.Text type="secondary">{row.standardName}</Typography.Text> : null}
          </Space>
        </div>
      ),
    },
    {
      title: tr('现价'), key: 'lastPrice', width: 130,
      render: (_, row) => (row.belowTarget
        ? <Typography.Text type="danger" strong>{formatMoney(row.lastPrice, row.currency)}</Typography.Text>
        : formatMoney(row.lastPrice, row.currency)),
    },
    { title: tr('目标价'), key: 'targetPrice', width: 120, render: (_, row) => formatMoney(row.targetPrice, row.currency) },
    { title: tr('最近记录'), dataIndex: 'lastObservedAt', width: 170, renderText: (value?: string) => (value ? formatDateTime(value) : '—') },
    { title: tr('状态'), dataIndex: 'status', width: 100, render: (_, row) => <MonitorStatusTag status={row.status} /> },
    {
      title: tr('操作'), valueType: 'option', width: 290, fixed: 'right',
      render: (_, row) => (
        <Space size={0} wrap>
          <Button type="link" size="small" onClick={() => void openDetail(row)}>{tr('走势')}</Button>
          <Button type="link" size="small" disabled={disabled} onClick={() => { priceForm.resetFields(); setRecording(row); }}>{tr('记录价格')}</Button>
          <Button type="link" size="small" disabled={disabled} onClick={() => { setEditing(row); setFormOpen(true); }}>{tr('编辑')}</Button>
          <Button type="link" size="small" disabled={disabled} loading={busyId === row.id} onClick={() => void toggleStatus(row)}>
            {row.status === 'active' ? tr('暂停') : tr('恢复')}
          </Button>
          <Popconfirm
            title={tr('删除该监控？')}
            description={tr('价格记录会一并删除，且无法恢复。')}
            okText={tr('确认删除')}
            cancelText={tr('取消')}
            okButtonProps={{ danger: true }}
            disabled={disabled}
            onConfirm={() => void remove(row)}
          >
            <Button type="link" size="small" danger disabled={disabled}>{tr('删除')}</Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <>
      {error ? <ErrorAlert title={tr(error)} actionHint={<Button onClick={() => void load()}>{tr('重新加载')}</Button>} /> : null}
      <TmProTable<PriceMonitor>
        rowKey="id" columns={columns} dataSource={rows} loading={loading} search={false} options={false}
        filterBar={
          <Space wrap>
            <Input.Search
              allowClear
              aria-label={tr('搜索监控')}
              placeholder={tr('搜索监控名称')}
              className="tm-price-search"
              onSearch={(value) => { setKeyword(value); setPage(1); }}
            />
            <Select
              allowClear
              aria-label={tr('平台')}
              placeholder={tr('全部平台')}
              style={{ width: 140 }}
              options={platformOptions}
              value={platform}
              onChange={(value) => { setPlatform(value); setPage(1); }}
            />
            <Select
              allowClear
              aria-label={tr('状态')}
              placeholder={tr('全部状态')}
              style={{ width: 140 }}
              options={[{ value: 'active', label: tr('监控中') }, { value: 'paused', label: tr('已暂停') }]}
              value={status}
              onChange={(value) => { setStatus(value); setPage(1); }}
            />
          </Space>
        }
        toolBarRender={() => [
          <Typography.Text key="count" type="secondary">{trFormat('共 {count} 条', { count: total })}</Typography.Text>,
          <Button key="refresh" loading={loading} onClick={() => void load()}>{tr('刷新列表')}</Button>,
          <Button key="create" type="primary" icon={<PlusOutlined />} disabled={!canManage} onClick={() => { setEditing(undefined); setFormOpen(true); }}>{tr('新建监控')}</Button>,
        ]}
        pagination={{ current: page, pageSize, total, showSizeChanger: true, onChange: (nextPage, nextSize) => { setPage(nextPage); setPageSize(nextSize); } }}
        cardBordered scroll={{ x: 1080 }}
        locale={{
          emptyText: error ? tr('价格监控暂不可用') : (
            <EmptyState
              compact
              title={keyword || status || platform ? tr('没有符合条件的监控') : tr('还没有价格监控')}
              description={tr('为商品链接建立监控并记录价格，价格低于目标价或指导价时会生成预警。')}
              actionLabel={canManage ? tr('新建监控') : undefined}
              onAction={canManage ? () => { setEditing(undefined); setFormOpen(true); } : undefined}
            />
          ),
        }}
      />

      <MonitorFormModal open={formOpen} editing={editing} submitting={submitting} onCancel={() => setFormOpen(false)} onSubmit={(values) => void submitForm(values)} />

      <Modal
        title={recording ? trFormat('记录价格 · {name}', { name: recording.name }) : tr('记录价格')}
        open={Boolean(recording)}
        confirmLoading={submitting}
        okText={tr('保存价格')}
        cancelText={tr('取消')}
        onCancel={() => !submitting && setRecording(undefined)}
        onOk={() => priceForm.submit()}
        destroyOnClose
      >
        <Form form={priceForm} layout="vertical" preserve={false} onFinish={(values) => void submitPrice(values)}>
          <Form.Item label={tr('当前价格')} name="price" rules={[{ required: true, message: tr('请输入价格') }]}>
            <InputNumber min={0.01} max={1000000000} precision={2} style={{ width: '100%' }} autoFocus />
          </Form.Item>
        </Form>
      </Modal>

      <MonitorDrawer open={detailOpen} loading={detailLoading} error={detailError} detail={detail} onClose={closeDetail} />
    </>
  );
}

import { tr } from '@/i18n';
import { Form, Input, InputNumber, Modal, Select } from 'antd';
import { useEffect, useMemo, useRef, useState } from 'react';
import { fetchProducts, type ProductListRow } from '@/services/products';
import type { PriceMonitor } from '@/services/priceMonitoring';
import { monitorPlatformOptions } from './shared';

export type MonitorFormValues = {
  name: string;
  platform: string;
  sourceUrl?: string;
  productId?: string;
  targetPrice?: number | null;
  dropThresholdPct?: number | null;
  initialPrice?: number | null;
};

type Props = {
  open: boolean;
  /** When set the modal edits this monitor; platform and product binding stay fixed. */
  editing?: PriceMonitor;
  submitting: boolean;
  onCancel: () => void;
  onSubmit: (values: MonitorFormValues) => void;
};

const CANONICAL_SOURCE: Record<string, string> = { pdd: 'pinduoduo', taobao_tmall: 'taobao' };

export default function MonitorFormModal({ open, editing, submitting, onCancel, onSubmit }: Props) {
  const [form] = Form.useForm<MonitorFormValues>();
  const [products, setProducts] = useState<ProductListRow[]>([]);
  const [searching, setSearching] = useState(false);
  const searchSeq = useRef(0);
  const platformOptions = useMemo(monitorPlatformOptions, []);

  const searchProducts = async (keyword: string) => {
    const seq = ++searchSeq.current;
    setSearching(true);
    try {
      const result = await fetchProducts({ keyword: keyword.trim() || undefined, page: 1, pageSize: 20 });
      if (seq === searchSeq.current) setProducts(result.list || []);
    } catch {
      if (seq === searchSeq.current) setProducts([]);
    } finally {
      if (seq === searchSeq.current) setSearching(false);
    }
  };

  useEffect(() => {
    if (!open) return;
    if (editing) {
      form.setFieldsValue({
        name: editing.name, platform: editing.platform, sourceUrl: editing.sourceUrl,
        targetPrice: editing.targetPrice ?? null, dropThresholdPct: editing.dropThresholdPct,
      });
    } else {
      form.resetFields();
      form.setFieldsValue({ platform: platformOptions[0]?.value, dropThresholdPct: 0 });
      void searchProducts('');
    }
    // searchProducts only touches local state.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, editing, form, platformOptions]);

  const onProductChange = (id?: string) => {
    const picked = products.find((p) => p.id === id);
    if (!picked) return;
    const source = CANONICAL_SOURCE[picked.source?.toLowerCase()] ?? picked.source?.toLowerCase();
    const patch: Partial<MonitorFormValues> = {};
    if (platformOptions.some((o) => o.value === source)) patch.platform = source;
    if (!form.getFieldValue('name')) patch.name = picked.title;
    if (!form.getFieldValue('sourceUrl') && picked.sourceUrl) patch.sourceUrl = picked.sourceUrl;
    form.setFieldsValue(patch);
  };

  return (
    <Modal
      title={editing ? tr('编辑价格监控') : tr('新建价格监控')}
      open={open}
      confirmLoading={submitting}
      okText={editing ? tr('保存') : tr('创建监控')}
      cancelText={tr('取消')}
      onCancel={() => !submitting && onCancel()}
      onOk={() => form.submit()}
      destroyOnClose
    >
      <Form form={form} layout="vertical" preserve={false} onFinish={onSubmit}>
        {!editing ? (
          <Form.Item label={tr('关联商品')} name="productId" extra={tr('关联后，该价格会进入「跨平台比价」。')}>
            <Select
              showSearch
              allowClear
              filterOption={false}
              loading={searching}
              placeholder={tr('搜索商品标题，可不选')}
              onSearch={(value) => void searchProducts(value)}
              onChange={onProductChange}
              options={products.map((p) => ({ value: p.id, label: p.title }))}
            />
          </Form.Item>
        ) : null}
        <Form.Item label={tr('监控名称')} name="name" rules={[{ required: true, whitespace: true, message: tr('请输入监控名称') }]}>
          <Input maxLength={255} />
        </Form.Item>
        <Form.Item label={tr('平台')} name="platform" rules={[{ required: true, message: tr('请选择平台') }]}>
          <Select options={platformOptions} disabled={Boolean(editing)} />
        </Form.Item>
        <Form.Item label={tr('商品链接')} name="sourceUrl" rules={[{ type: 'url', message: tr('请输入有效的链接') }]}>
          <Input maxLength={2048} placeholder="https://" />
        </Form.Item>
        <Form.Item label={tr('目标价')} name="targetPrice" extra={tr('现价达到或低于目标价时生成预警。')}>
          <InputNumber min={0.01} max={1000000000} precision={2} style={{ width: '100%' }} />
        </Form.Item>
        <Form.Item label={tr('下跌预警阈值（%）')} name="dropThresholdPct" extra={tr('单次降幅达到该百分比时生成预警，0 表示不启用。')}>
          <InputNumber min={0} max={100} precision={1} style={{ width: '100%' }} />
        </Form.Item>
        {!editing ? (
          <Form.Item label={tr('当前价格')} name="initialPrice" extra={tr('可选，作为第一条价格记录。')}>
            <InputNumber min={0.01} max={1000000000} precision={2} style={{ width: '100%' }} />
          </Form.Item>
        ) : null}
      </Form>
    </Modal>
  );
}

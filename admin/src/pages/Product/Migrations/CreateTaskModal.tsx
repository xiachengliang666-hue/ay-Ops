import { tr, trFormat } from '@/i18n';
import { Form, Input, InputNumber, Modal, Select } from 'antd';
import { useEffect, useMemo, useRef, useState } from 'react';
import { productSourceLabel } from '@/constants/userFriendly';
import type { CreateMigrationBody } from '@/services/productMigrations';
import { listStandardProducts, type StandardProduct } from '@/services/standardProducts';

type Props = {
  open: boolean;
  platforms: string[];
  submitting: boolean;
  onCancel: () => void;
  onSubmit: (body: CreateMigrationBody) => void;
};

type Values = {
  name?: string;
  sourcePlatform: string;
  targetPlatform: string;
  standardProductIds: string[];
  priceMarkupPct: number;
};

const MAX_ITEMS = 50;

export default function CreateTaskModal({ open, platforms, submitting, onCancel, onSubmit }: Props) {
  const [form] = Form.useForm<Values>();
  const [found, setFound] = useState<StandardProduct[]>([]);
  const [searching, setSearching] = useState(false);
  const known = useRef(new Map<string, StandardProduct>());
  const seq = useRef(0);
  const source = Form.useWatch('sourcePlatform', form);
  const target = Form.useWatch('targetPlatform', form);
  const selected = Form.useWatch('standardProductIds', form);

  const search = async (keyword: string) => {
    const current = ++seq.current;
    setSearching(true);
    try {
      const result = await listStandardProducts({ keyword: keyword.trim() || undefined, page: 1, pageSize: 50 });
      if (current !== seq.current) return;
      result.list.forEach((item) => known.current.set(item.id, item));
      setFound(result.list);
    } catch {
      if (current === seq.current) setFound([]);
    } finally {
      if (current === seq.current) setSearching(false);
    }
  };

  useEffect(() => {
    if (!open) return;
    form.resetFields();
    form.setFieldsValue({ sourcePlatform: platforms[0], targetPlatform: platforms[1] ?? platforms[0], priceMarkupPct: 0, standardProductIds: [] });
    void search('');
    // search only touches local state.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, form, platforms]);

  const platformOptions = useMemo(
    () => platforms.map((value) => ({ value, label: productSourceLabel(value) })),
    [platforms],
  );
  const options = useMemo(() => {
    const merged = new Map<string, StandardProduct>();
    (selected ?? []).forEach((id) => { const item = known.current.get(id); if (item) merged.set(id, item); });
    found.forEach((item) => merged.set(item.id, item));
    return Array.from(merged.values()).map((item) => ({ value: item.id, label: `${item.name} · ${item.code}` }));
  }, [found, selected]);

  return (
    <Modal
      title={tr('新建搬家任务')}
      open={open}
      width={560}
      confirmLoading={submitting}
      okText={tr('创建任务')}
      cancelText={tr('取消')}
      onCancel={() => !submitting && onCancel()}
      onOk={() => form.submit()}
      destroyOnClose
    >
      <Form
        form={form}
        layout="vertical"
        preserve={false}
        onFinish={(values) => onSubmit({
          name: values.name?.trim(), sourcePlatform: values.sourcePlatform, targetPlatform: values.targetPlatform,
          standardProductIds: values.standardProductIds, priceMarkupPct: values.priceMarkupPct ?? 0,
        })}
      >
        <Form.Item label={tr('任务名称')} name="name"><Input maxLength={128} placeholder={tr('可不填')} /></Form.Item>
        <div className="tm-migration-platforms">
          <Form.Item label={tr('从')} name="sourcePlatform" rules={[{ required: true, message: tr('请选择来源平台') }]}>
            <Select options={platformOptions} />
          </Form.Item>
          <Form.Item
            label={tr('搬到')}
            name="targetPlatform"
            dependencies={['sourcePlatform']}
            rules={[
              { required: true, message: tr('请选择目标平台') },
              ({ getFieldValue }) => ({
                validator: (_, value) => (value && value === getFieldValue('sourcePlatform') ? Promise.reject(new Error(tr('目标平台不能与来源平台相同'))) : Promise.resolve()),
              }),
            ]}
          >
            <Select options={platformOptions} />
          </Form.Item>
        </div>
        <Form.Item
          label={tr('标准商品')}
          name="standardProductIds"
          extra={source ? trFormat('只会搬运已关联 {platform} 商品的标准商品，其余会标记为需处理。', { platform: productSourceLabel(source) }) : undefined}
          rules={[
            { required: true, type: 'array', min: 1, message: tr('请至少选择一个标准商品') },
            { type: 'array', max: MAX_ITEMS, message: trFormat('单个任务最多 {count} 个标准商品', { count: MAX_ITEMS }) },
          ]}
        >
          <Select
            mode="multiple"
            showSearch
            filterOption={false}
            loading={searching}
            maxTagCount="responsive"
            placeholder={tr('搜索并选择标准商品')}
            onSearch={(value) => void search(value)}
            options={options}
            notFoundContent={tr('没有找到标准商品')}
          />
        </Form.Item>
        <Form.Item
          label={tr('调价比例（%）')}
          name="priceMarkupPct"
          extra={target ? trFormat('搬到 {platform} 时按该比例上调（负数为下调）规格价格。', { platform: productSourceLabel(target) }) : undefined}
          rules={[{ required: true, message: tr('请输入调价比例') }]}
        >
          <InputNumber min={-50} max={100} precision={1} style={{ width: '100%' }} />
        </Form.Item>
      </Form>
    </Modal>
  );
}

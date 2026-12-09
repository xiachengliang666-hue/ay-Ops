import { tr, trFormat } from '@/i18n';
import { PlusOutlined } from '@ant-design/icons';
import type { ProColumns } from '@ant-design/pro-components';
import { Button, Descriptions, Form, Input, Modal, Tag, Typography, message } from 'antd';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import AppDrawer from '@/components/AppDrawer';
import { EmptyState, ErrorAlert, TmProTable } from '@/components/ui';
import {
  createStandardProduct,
  getStandardProduct,
  listStandardProducts,
  standardProductErrorMessage,
  type ProductMatch,
  type StandardProduct,
  type StandardProductDetail,
} from '@/services/standardProducts';
import { formatDateTime } from '@/utils/formatTime';
import { createTenantReadGuard } from '@/utils/tenantAsync';
import { ConfidenceTag, MatchStatusTag, ProductCell, formatPrice } from './shared';

type Props = {
  canManage: boolean;
  refreshKey: number;
  onChanged: () => void;
};

type CreateValues = { name: string; brand?: string; modelCode?: string; category?: string };

export default function StandardLibraryTab({ canManage, refreshKey, onChanged }: Props) {
  const [form] = Form.useForm<CreateValues>();
  const [keyword, setKeyword] = useState('');
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [rows, setRows] = useState<StandardProduct[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string>();
  const [createOpen, setCreateOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [detail, setDetail] = useState<StandardProductDetail>();
  const [detailOpen, setDetailOpen] = useState(false);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState<string>();
  const readGuard = useMemo(createTenantReadGuard, []);
  const detailGuard = useMemo(createTenantReadGuard, []);
  const submitRef = useRef(false);

  const load = useCallback(async () => {
    const isCurrent = readGuard.begin();
    setLoading(true);
    setError(undefined);
    try {
      const result = await listStandardProducts({ keyword: keyword.trim() || undefined, page, pageSize });
      if (!isCurrent()) return;
      setRows(result.list || []);
      setTotal(result.pagination?.total ?? 0);
    } catch (nextError) {
      if (!isCurrent()) return;
      setRows([]);
      setTotal(0);
      setError(standardProductErrorMessage(nextError, tr('标准商品加载失败，请稍后重试。')));
    } finally {
      if (isCurrent()) setLoading(false);
    }
  }, [readGuard, keyword, page, pageSize]);

  useEffect(() => {
    void load();
    return () => readGuard.invalidate();
  }, [load, readGuard, refreshKey]);

  useEffect(() => () => detailGuard.invalidate(), [detailGuard]);

  const openDetail = async (row: StandardProduct) => {
    const isCurrent = detailGuard.begin();
    setDetail(undefined);
    setDetailError(undefined);
    setDetailOpen(true);
    setDetailLoading(true);
    try {
      const result = await getStandardProduct(row.id);
      if (isCurrent()) setDetail(result);
    } catch (nextError) {
      if (isCurrent()) setDetailError(standardProductErrorMessage(nextError, tr('标准商品详情加载失败，请稍后重试。')));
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

  const submitCreate = async (values: CreateValues) => {
    if (!canManage || submitRef.current) return;
    submitRef.current = true;
    setSubmitting(true);
    try {
      await createStandardProduct({
        name: values.name.trim(),
        brand: values.brand?.trim(),
        modelCode: values.modelCode?.trim(),
        category: values.category?.trim(),
      });
      message.success(tr('标准商品已创建'));
      setCreateOpen(false);
      onChanged();
    } catch (nextError) {
      message.error(standardProductErrorMessage(nextError, tr('标准商品创建失败，请检查填写内容。')));
    } finally {
      submitRef.current = false;
      setSubmitting(false);
    }
  };

  const columns: ProColumns<StandardProduct>[] = [
    { title: tr('标准商品编码'), dataIndex: 'code', width: 140, copyable: true, ellipsis: true },
    { title: tr('标准商品名称'), dataIndex: 'name', minWidth: 240, ellipsis: true },
    { title: tr('品牌'), dataIndex: 'brand', width: 120, ellipsis: true, renderText: (value) => value || '—' },
    { title: tr('款号'), dataIndex: 'modelCode', width: 130, ellipsis: true, renderText: (value) => value || '—' },
    { title: tr('已关联商品'), dataIndex: 'linkCount', width: 110, renderText: (value: number) => trFormat('{count} 个', { count: value }) },
    { title: tr('创建时间'), dataIndex: 'createdAt', width: 170, renderText: (value: string) => formatDateTime(value) },
    {
      title: tr('操作'), valueType: 'option', width: 90, fixed: 'right',
      render: (_, row) => <Button type="link" size="small" onClick={() => void openDetail(row)}>{tr('查看')}</Button>,
    },
  ];

  const linkColumns: ProColumns<ProductMatch>[] = [
    { title: tr('平台商品'), key: 'product', minWidth: 260, render: (_, row) => <ProductCell product={row.product} /> },
    { title: tr('最低价'), key: 'price', width: 110, render: (_, row) => formatPrice(row.product?.minPrice, row.product?.currency) },
    { title: tr('匹配度'), dataIndex: 'confidence', width: 90, render: (_, row) => <ConfidenceTag value={row.confidence} /> },
    { title: tr('状态'), dataIndex: 'status', width: 100, render: (_, row) => <MatchStatusTag status={row.status} /> },
  ];

  return (
    <>
      {error ? <ErrorAlert title={tr(error)} actionHint={<Button onClick={() => void load()}>{tr('重新加载')}</Button>} /> : null}
      <TmProTable<StandardProduct>
        rowKey="id" columns={columns} dataSource={rows} loading={loading} search={false} options={false}
        filterBar={
          <Input.Search
            allowClear
            aria-label={tr('搜索标准商品')}
            placeholder={tr('搜索名称、品牌、款号或编码')}
            className="tm-standard-products-search"
            onSearch={(value) => { setKeyword(value); setPage(1); }}
          />
        }
        toolBarRender={() => [
          <Typography.Text key="count" type="secondary">{trFormat('共 {count} 个', { count: total })}</Typography.Text>,
          <Button key="refresh" loading={loading} onClick={() => void load()}>{tr('刷新列表')}</Button>,
          <Button key="create" icon={<PlusOutlined />} disabled={!canManage} onClick={() => { form.resetFields(); setCreateOpen(true); }}>{tr('新建标准商品')}</Button>,
        ]}
        pagination={{ current: page, pageSize, total, showSizeChanger: true, onChange: (nextPage, nextSize) => { setPage(nextPage); setPageSize(nextSize); } }}
        cardBordered scroll={{ x: 1000 }}
        locale={{
          emptyText: error ? tr('标准商品暂不可用') : (
            <EmptyState
              compact
              title={keyword ? tr('没有符合条件的标准商品') : tr('暂无标准商品')}
              description={keyword ? tr('换个关键词再试。') : tr('在「待处理商品」中以某个平台商品为基础创建标准商品，或手动新建。')}
            />
          ),
        }}
      />

      <Modal
        title={tr('新建标准商品')}
        open={createOpen}
        confirmLoading={submitting}
        okText={tr('创建标准商品')}
        cancelText={tr('取消')}
        onCancel={() => !submitting && setCreateOpen(false)}
        onOk={() => form.submit()}
        destroyOnClose
      >
        <Form form={form} layout="vertical" preserve={false} onFinish={(values) => void submitCreate(values)}>
          <Form.Item label={tr('标准商品名称')} name="name" rules={[{ required: true, whitespace: true, message: tr('请输入标准商品名称') }]}>
            <Input maxLength={512} />
          </Form.Item>
          <Form.Item label={tr('品牌')} name="brand"><Input maxLength={128} /></Form.Item>
          <Form.Item label={tr('款号')} name="modelCode"><Input maxLength={128} /></Form.Item>
          <Form.Item label={tr('类目')} name="category"><Input maxLength={255} /></Form.Item>
        </Form>
      </Modal>

      <AppDrawer
        title={detail ? trFormat('标准商品 · {name}', { name: detail.name }) : tr('标准商品详情')}
        open={detailOpen}
        onClose={closeDetail}
      >
        {detailError ? <ErrorAlert title={tr(detailError)} /> : null}
        {detail ? (
          <>
            <Descriptions size="small" column={1} bordered>
              <Descriptions.Item label={tr('标准商品编码')}>{detail.code}</Descriptions.Item>
              <Descriptions.Item label={tr('品牌')}>{detail.brand || '—'}</Descriptions.Item>
              <Descriptions.Item label={tr('款号')}>{detail.modelCode || '—'}</Descriptions.Item>
              <Descriptions.Item label={tr('类目')}>{detail.category || '—'}</Descriptions.Item>
              <Descriptions.Item label={tr('状态')}>
                {detail.status === 'active' ? <Tag color="success">{tr('启用')}</Tag> : <Tag>{tr('已归档')}</Tag>}
              </Descriptions.Item>
            </Descriptions>
            <Typography.Title level={5} style={{ marginTop: 24 }}>{tr('已关联的平台商品')}</Typography.Title>
            <TmProTable<ProductMatch>
              rowKey="id" columns={linkColumns} dataSource={detail.links} search={false} options={false}
              pagination={false} cardBordered={false} scroll={{ x: 560 }}
              locale={{ emptyText: tr('尚未关联平台商品。') }}
            />
          </>
        ) : null}
        {detailLoading ? <Typography.Text type="secondary">{tr('正在加载')}</Typography.Text> : null}
      </AppDrawer>
    </>
  );
}

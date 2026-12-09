import { tr, trFormat } from '@/i18n';
import type { ProColumns } from '@ant-design/pro-components';
import { Button, Modal, Popconfirm, Select, Space, Typography, message } from 'antd';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { EmptyState, ErrorAlert, TmProTable } from '@/components/ui';
import {
  attachProductToStandard,
  createStandardProduct,
  listStandardProducts,
  listUnlinkedProducts,
  standardProductErrorMessage,
  type PlatformProductBrief,
  type StandardProduct,
} from '@/services/standardProducts';
import { createTenantReadGuard } from '@/utils/tenantAsync';
import { ProductCell, formatPrice } from './shared';

type Props = {
  canManage: boolean;
  refreshKey: number;
  onChanged: () => void;
};

export default function UnlinkedProductsTab({ canManage, refreshKey, onChanged }: Props) {
  const [rows, setRows] = useState<PlatformProductBrief[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string>();
  const [busyId, setBusyId] = useState<string>();
  const [attachTarget, setAttachTarget] = useState<PlatformProductBrief>();
  const [standardOptions, setStandardOptions] = useState<StandardProduct[]>([]);
  const [standardLoading, setStandardLoading] = useState(false);
  const [selectedStandardId, setSelectedStandardId] = useState<string>();
  const [attaching, setAttaching] = useState(false);
  const readGuard = useMemo(createTenantReadGuard, []);
  const searchGuard = useMemo(createTenantReadGuard, []);
  const busyRef = useRef(false);

  const load = useCallback(async () => {
    const isCurrent = readGuard.begin();
    setLoading(true);
    setError(undefined);
    try {
      const result = await listUnlinkedProducts();
      if (isCurrent()) setRows(result.list || []);
    } catch (nextError) {
      if (!isCurrent()) return;
      setRows([]);
      setError(standardProductErrorMessage(nextError, tr('待处理商品加载失败，请稍后重试。')));
    } finally {
      if (isCurrent()) setLoading(false);
    }
  }, [readGuard]);

  useEffect(() => {
    void load();
    return () => readGuard.invalidate();
  }, [load, readGuard, refreshKey]);

  useEffect(() => () => searchGuard.invalidate(), [searchGuard]);

  const searchStandards = useCallback(async (keyword = '') => {
    const isCurrent = searchGuard.begin();
    setStandardLoading(true);
    try {
      const result = await listStandardProducts({ keyword: keyword.trim() || undefined, pageSize: 30 });
      if (isCurrent()) setStandardOptions(result.list || []);
    } catch {
      if (isCurrent()) setStandardOptions([]);
    } finally {
      if (isCurrent()) setStandardLoading(false);
    }
  }, [searchGuard]);

  const createFrom = async (row: PlatformProductBrief) => {
    if (!canManage || busyRef.current) return;
    busyRef.current = true;
    setBusyId(row.id);
    try {
      await createStandardProduct({ fromProductId: row.id });
      message.success(tr('已创建标准商品并完成关联'));
      onChanged();
    } catch (nextError) {
      message.error(standardProductErrorMessage(nextError, tr('标准商品创建失败，请刷新后重试。')));
      await load();
    } finally {
      busyRef.current = false;
      setBusyId(undefined);
    }
  };

  const openAttach = (row: PlatformProductBrief) => {
    setAttachTarget(row);
    setSelectedStandardId(undefined);
    setStandardOptions([]);
    void searchStandards();
  };

  const closeAttach = () => {
    searchGuard.invalidate();
    setStandardLoading(false);
    setAttachTarget(undefined);
    setSelectedStandardId(undefined);
  };

  const submitAttach = async () => {
    if (!canManage || !attachTarget || !selectedStandardId || busyRef.current) return;
    busyRef.current = true;
    setAttaching(true);
    try {
      await attachProductToStandard(selectedStandardId, attachTarget.id);
      message.success(tr('已关联到标准商品'));
      closeAttach();
      onChanged();
    } catch (nextError) {
      message.error(standardProductErrorMessage(nextError, tr('关联失败，请刷新后重试。')));
    } finally {
      busyRef.current = false;
      setAttaching(false);
    }
  };

  const columns: ProColumns<PlatformProductBrief>[] = [
    { title: tr('平台商品'), key: 'product', minWidth: 320, render: (_, row) => <ProductCell product={row} /> },
    { title: tr('最低价'), key: 'price', width: 120, render: (_, row) => formatPrice(row.minPrice, row.currency) },
    {
      title: tr('操作'), valueType: 'option', width: 230, fixed: 'right',
      render: (_, row) => (
        <Space size={0}>
          <Popconfirm
            title={tr('以该商品创建标准商品？')}
            description={tr('将复用该商品的标题、品牌和款号，并自动完成关联。')}
            okText={tr('创建标准商品')}
            cancelText={tr('取消')}
            disabled={!canManage || Boolean(busyId)}
            onConfirm={() => void createFrom(row)}
          >
            <Button type="link" size="small" loading={busyId === row.id} disabled={!canManage || Boolean(busyId)}>{tr('创建标准商品')}</Button>
          </Popconfirm>
          <Button type="link" size="small" disabled={!canManage || Boolean(busyId)} onClick={() => openAttach(row)}>{tr('关联到已有')}</Button>
        </Space>
      ),
    },
  ];

  return (
    <>
      {error ? <ErrorAlert title={tr(error)} actionHint={<Button onClick={() => void load()}>{tr('重新加载')}</Button>} /> : null}
      <TmProTable<PlatformProductBrief>
        rowKey="id" columns={columns} dataSource={rows} loading={loading} search={false} options={false}
        toolBarRender={() => [
          <Typography.Text key="count" type="secondary">{trFormat('共 {count} 个', { count: rows.length })}</Typography.Text>,
          <Button key="refresh" loading={loading} onClick={() => void load()}>{tr('刷新列表')}</Button>,
        ]}
        pagination={false} cardBordered scroll={{ x: 760 }}
        locale={{
          emptyText: error ? tr('待处理商品暂不可用') : (
            <EmptyState
              compact
              title={tr('没有待处理的商品')}
              description={tr('所有商品都已关联标准商品；采集或导入新商品后会出现在这里。')}
              actionLabel={tr('前往商品草稿')}
              actionPath="/product/drafts"
            />
          ),
        }}
      />

      <Modal
        title={attachTarget ? trFormat('关联到已有标准商品 · {name}', { name: attachTarget.title }) : tr('关联到已有标准商品')}
        open={Boolean(attachTarget)}
        confirmLoading={attaching}
        okText={tr('确认关联')}
        cancelText={tr('取消')}
        okButtonProps={{ disabled: !selectedStandardId }}
        onCancel={() => !attaching && closeAttach()}
        onOk={() => void submitAttach()}
      >
        <Select
          showSearch
          filterOption={false}
          style={{ width: '100%' }}
          loading={standardLoading}
          value={selectedStandardId}
          placeholder={tr('输入名称、品牌或款号搜索标准商品')}
          aria-label={tr('标准商品')}
          onSearch={(value) => void searchStandards(value)}
          onChange={setSelectedStandardId}
          options={standardOptions.map((item) => ({ value: item.id, label: `${item.name} · ${item.code}` }))}
          notFoundContent={standardLoading ? tr('正在加载') : tr('没有找到标准商品')}
        />
      </Modal>
    </>
  );
}

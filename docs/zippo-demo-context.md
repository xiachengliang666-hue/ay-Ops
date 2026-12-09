# Zippo AI 演示项目：背景与选型结论

> 本文件整理自前期选型沟通，供在 `trademind-ai` 仓库内继续开发时作为上下文。
> 整理日期：2026-12-08。仓库基线提交：`8ea0960`（2026-12-03）。

## 1. 目标

给客户 **Zippo**（及内部领导）做一个能演示的 AI 电商 Demo，核心是下图所示两条流程：

**左：HUB 标准商品匹配**

1. 获取各平台商品（淘宝 / 拼多多 / 抖音）
2. 商品数据标准化（名称、品牌、图片、编码、规格、SKU）
3. 商品匹配与 AI 识别（SPU / SKU / 类目 / 属性；编码规则 + 属性比对 + AI 语义及图片识别）
4. 人工确认 / 自动匹配（高置信度自动关联，低置信度人工审核）
5. HUB 标准商品库（统一 SPU / SKU，一个标准商品关联多个平台商品）

**右：HUB 跨平台商品一键搬家**

1. 获取源平台商品（抖音 / 淘宝 / 拼多多）
2. 商品数据标准化
3. AI 商品识别与数据转换（推荐目标类目、属性、SKU 映射）
4. 商品审核与发布校验（目标平台规则、必填属性、图片、资质）
5. 目标平台数据转换（标题、详情、类目、属性、SKU）
6. 调用平台 API 发布到目标店铺
7. 返回发布结果、成功数量、失败原因

**追加需求：价格监控**

- 同一款 Zippo（标准 SPU）在各平台的售价对比
- 价格历史曲线
- 降价、破价阈值告警（企微 / 飞书等）
- 价格监控分两层：
  - 单链接监控：独立运行，不依赖标准商品（历史曲线、目标价、波动阈值告警）
  - 跨平台比价 / 乱价告警：需要先匹配成同一款（标准商品），再比较各平台价格
- 位置：事前（上架前参考现价给建议售价）和事后（上架后持续监控破价）

## 2. 已定决策

| 决策 | 结论 |
| --- | --- |
| 业务基座 | **TradeMind**（`lien0219/trademind-ai`，Apache-2.0） |
| 是否继续用启航 ERP 的 HUB | 否，不再管 `qihang-erp-open`，另起新 Demo |
| 是否整合成一个“大 AI 项目” | 否。TradeMind 当壳，其他项目只当能力补充 |
| Dify | 先不 clone，等客户问手册问答 / 类目推荐工作流时再接 |
| 第一场 Demo 数据 | 用 Zippo 样例数据 + 模拟价格历史，不现场爬淘宝 / 拼多多 |
| 平台发布 | 先模拟结果或只生成草稿；真实上架需各平台开放平台授权 |

## 3. TradeMind 现状（clone 后核对 README）

**技术栈**

| 层 | 技术 |
| --- | --- |
| Backend | Go + Gin + GORM |
| Admin | React + TypeScript + Ant Design Pro |
| Collector | Node.js + TypeScript + Playwright |
| Data | PostgreSQL + Redis |
| 部署 | pnpm workspace + Docker Compose |
| 扩展 | AI / Storage / Image / Platform / Collector 五类 Provider |

**已有能力（可直接复用）**

- 商品采集：1688、拼多多批发、淘宝 / 天猫、自定义规则
- 商品草稿：商品、SKU、图片、发布前检查
- AI 标题优化、描述生成、Prompt 模板、结果应用与撤销
- AI 图片处理（remove.bg、OpenAI Image、ComfyUI 等 Provider）
- 店铺授权：抖店 OAuth 最完整；订单同步、库存同步 MVP
- 商品刊登中心、批量发布、失败恢复
- AI 客服建议回复（人工确认）
- 多租户、RBAC、Docker Compose 部署

**缺口（Demo 需要自己加）**

1. **标准商品库**：一个标准 SPU / SKU 关联多个平台商品
2. **匹配流程**：AI 打分、高分自动关联、低分人工审核页
3. **跨平台搬家任务页**：源平台商品 → 标准化 → 目标平台草稿 → 发布结果
4. **价格监控**：同 SPU 跨平台价格、历史曲线、破价告警
5. **Zippo 样例数据**：同一款在三个平台标题不同的商品

## 4. 其他开源项目结论

### 不当主底座

| 项目 | 原因 |
| --- | --- |
| `yyf2002-oos/merchant-agent` | 选品 / 文案 / 客服 Agent，数据多为本地 JSON，无标准 SPU、无跨平台发布 |
| 启航 ERP HUB（`qihang-erp-open`） | 页面和流程较贴图，但搬家执行是随机模拟；已决定不再用 |
| 柠檬跨境 ERP、OmniTradeERP | 偏亚马逊 / Shopee / TikTok，国内三平台不是主线，二开成本高 |
| 十几 star 的 dropshipping / one-click-publish | 只适合借鉴思路 |

### 按需补充（独立部署或抽模块，不整合进一个项目）

| 需求 | 项目 | 协议 | 备注 |
| --- | --- | --- | --- |
| 手册 / 售后问答 | [RAGFlow](https://github.com/infiniflow/ragflow) | Apache-2.0 | 引用出处较稳 |
| 工作流 / 类目推荐编排 | [Dify](https://github.com/langgenius/dify) | 修改版 Apache-2.0 | 只调 API；多租户 SaaS、去 Logo 需授权 |
| 语义匹配 | [BGE-M3](https://huggingface.co/BAAI/bge-m3) | MIT | 模型，不是网站 |
| 详情图 OCR | [PaddleOCR](https://github.com/PaddlePaddle/PaddleOCR) | Apache-2.0 | 模型 / 服务 |
| 价格监控参考 | [Kumagt/price-monitor](https://github.com/Kumagt/price-monitor)、[PriceBuddy](https://github.com/jez500/pricebuddy) | MIT / GPLv3 | 只参考产品形态，别直接当底座 |
| 其他 | MaxKB | GPLv3 | 传染性强，不建议当底座 |

## 5. 价格监控与数据获取原则

- Demo 阶段：**造数据**（例如 7 至 14 天价格历史 + 一条“拼多多比淘宝低 12%，触发乱价告警”）
- 不接买手 API，不现场爬页面（风控高、合规风险）
- 正式上数据：优先各平台开放平台、品牌授权数据或 Excel 导入

## 6. 建议的 Demo 范围（三块）

1. **匹配**：多平台商品 → 标准化 → AI 打分 → 自动 / 人工确认 → 标准商品库
2. **搬家**：标准商品 → 目标平台字段转换 → 校验 → 生成草稿 → 发布结果（先模拟）
3. **价格监控**
   - 第一版：独立的单链接监控（历史曲线、目标价、阈值告警），不依赖匹配
   - 第二版：匹配完成后，监控记录关联标准商品，补跨平台比价和乱价告警

演示顺序建议：先匹配，再搬家，最后价格监控。Dify / RAGFlow 放在后续追问时再接。

## 7. 本地环境说明

| 项 | 状态 |
| --- | --- |
| 仓库路径 | `C:\Users\xia09\trademind-ai` |
| Java / Maven | 已有（JDK 21） |
| Docker | 已有 |
| Node / pnpm | 终端未识别到，需安装后才能本地 `pnpm dev` |
| Python | 仅 Windows 应用商店占位，不可用 |

TradeMind 官方推荐路径：

```powershell
cd C:\Users\xia09\trademind-ai
copy .env.example .env
# 在 .env 中设置 COLLECTOR_SERVICE_TOKEN（至少 32 字符随机串）
docker compose -f docker-compose.full.yml up -d --build
```

网络提示：国内直连 GitHub 容易 `Connection was reset`，clone 用 `git clone --depth 1` 或镜像。

## 8. 对话中的约定

- 用户不要在 git 命令里加 `-c http.version=HTTP/1.1` 这类额外参数
- 价值讲法：开源可私有化、关键动作人工确认、采集和自动刊登先试点，不一次替换现有搬家工具
- 对 Zippo 不要承诺“能稳定爬全网”或“已接通三家平台生产发布”

## 9. 下一步（在 trademind-ai 里开发时）

1. 阅读 `AGENTS.md`、`docs/architecture.md`、`docs/development.md`、`docs/provider.md`
2. 用 Docker 或本地 pnpm 先把现有系统跑通
3. 先做 **标准商品 + 匹配** 的后端模型与管理页
4. 再做 **搬家任务页**（复用现有刊登、草稿、Provider 抽象）
5. 做 **价格监控第一版**（独立单链接监控：样例数据 + 曲线 + 告警）
6. 匹配完成后做 **价格监控第二版**（关联标准商品，跨平台比价与乱价告警）
7. 灌入 Zippo 样例数据脚本（可接 `pnpm seed:demo-data` 的思路）

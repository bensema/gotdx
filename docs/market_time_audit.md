# 行情时间验收记录

本次验收于 2026-12-14 在上海时区进行，涵盖行情时间字段和按日期下载的历史原始 K 线。节点、市场和查询时刻会影响返回值，表中的时刻只用于说明本次样本。

## 快照与成交

同一主站分别查询排序行情 30 只、批量行情和详细行情各 38 只。将原始响应交给 Go 解码，和对应证券的 `0x0547` 独立整秒字段逐条核对，三组均无差异。股票之外还覆盖了指数、ETF 和转债。最后成交另外查询 MAC 最新一笔逐笔成交。

| 市场与代码 | 主站快照更新 | MAC 最后成交 |
| --- | --- | --- |
| 深市 000001 | 15:33:12 | 2026-12-14 15:26:30 |
| 沪市 600000 | 15:30:00 | 2026-12-14 15:06:48 |
| 沪市 600519 | 15:30:02 | 2026-12-14 15:28:37 |
| 深市 300033 | 15:33:12 | 2026-12-14 15:28:00 |

- `stock_quotes_list`、`stock_quotes`、`stock_quotes_detail` 的 `server_time` 可晚于收盘。同一页 30 只证券在一次查询中共用 15:33:12，实际有 22 个不同的最后成交时刻。另一次查询中 000001 的更新时间为 15:33:21。跨节点比较不能要求快照时间逐秒相等。
- 对 000001 的同一份报文，对照程序返回 15:33:00.030。gotdx 将差值与价格基准相加，按报价精度还原整秒，得到 15:33:12，与 `stock_quotes_encrypt` 相符。`ServerTime` 保留末尾的 `.000`，查看器隐藏整秒后的零。更新时间不截断到收盘时刻。
- 查看器勾选“查询最后成交”时，按市场与代码去重查询 MAC。取消勾选或传 `last_trade=false` 只查主站。没有逐笔记录或 MAC 连接失败时，成交栏为空并显示提示。原始快照仍可在 Raw 查看。
- `stock_volume_profile` 的 000001 更新时间为 15:33:12，`stock_index_info` 的 399001 为 15:30:57，均与独立字段一致。指数信息中的历史日线单列日期。

## 接口核对

检查了查看器 129 个方法的定义和相关协议字段，批量调用其中 105 个方法，另跑了 15 组日期及周期参数，并对空结果、长序列和跨午夜补测。一次汇总检查覆盖 61 个方法的 34,496 个非空日期和时间值，格式检查无错误。该计数包含不同参数的重复查询。格式检查只验证日期和时刻能否解析，语义另按下表核对。

| 接口 | 依据及验收结果 |
| --- | --- |
| `stock_tick_chart`、`stock_history_tick_chart`、`stock_history_orders` | 报文缺少逐点时间。沪深京常规时段以分钟结束标记，240 点的边界为 09:31、11:30、13:01、15:00。分页保留原始序号。 |
| `stock_chart_sampling`、`ex_chart_sampling`、`goods_chart_sampling` | 采样点没有逐点时刻，按顺序显示。 |
| `stock_transaction`、`stock_history_transaction`、`stock_history_transaction_trans` | 主站精确到分钟，历史成交使用查询日期，保留方向。 |
| `stock_auction`、`mac_auction`、`stock_unusual`、`mac_market_monitor` | 实测首条为 09:15:00，校验主站竞价和异动的异常分秒。 |
| `stock_kline`、`stock_kline_offset`、SDK 的 `GetIndexBars` | 修复涨跌家数误读为下一根时间及指数秒线解码。999999.SH 和 399001.SZ 各对比 240 根分钟线、10 根秒线、10 根日线，520 个时刻全部匹配。对照程序解析秒线时报年份越界，改用原始报文和专用指数接口交叉验证。 |
| `stock_history_kline`、`ex_history_kline`、`goods_history_kline` | 按日期下载保留原始时间和日期编号。A 股原始 1 分钟首根为 09:31，常规高层 K 线可按首笔拆出 09:30。扩展市场原始日内数据分列交易日和时刻。 |
| `ex_kline`、`ex_kline2`、`mac_ex_symbol_bars`、`goods_kline` | TSLA 各取 600 根分钟线，时间逐根一致，12 月 11 日 23:59 后接 12 月 12 日 00:00。美股分钟线和秒线将 00:00 至 05:59 的记录归到交易日的次日。日线及以上按交易日展示。 |
| `mac_symbol_bars`、`mac_ex_symbol_bars` | 单页计入前收基准，超过 699 根继续翻页。1201 根分钟线顺序正确，秒线保留秒数。国内期货按已有交易日历处理夜盘，AU2702 周一日线为 12 月 14 日。 |
| `mac_transactions`、`goods_history_transaction`、`ex_history_transaction` | MAC 同日 1201 笔和指定日期 1201 笔保持页内顺序，TSLA 历史成交取 2000 笔，均无跨页倒序。扩展站取 2026-11-25 的 00700 和 TSLA 各 120 笔，时间精确到分钟。 |
| `mac_tick_charts`、`mac_quotes`、`mac_ex_quotes`、`ex_tick_chart`、`goods_tick_chart` | 五日分时显示全部 1200 点。00700 共 330 点，09:31 至 16:00。TSLA 共 390 点，22:31 跨午夜到 05:00。SDK 用每分钟的结束时刻标记分时点，比起始时刻晚一分钟。日期列是协议交易日，缺失时留空。 |
| `mac_symbol_info`、`mac_symbol_quotes`、`mac_board_members_quotes_dynamic` | 摘要显示快照日期和时刻。动态字段可用 `field_bitmap=0000180000000000000000000000000000000000` 核验，000001 返回 2026-12-14 和 15:33:12。 |
| `ex_quote`、`ex_quotes`、`ex_quotes2`、`ex_quotes_list`、`goods_quote`、`goods_quotes`、`goods_quotes_list` | 只展示有效日期。扩展站缺失年份时沿用 SDK 的 1900-01-01 占位值，表格留空。 |
| `stock_finance`、`stock_company_info`、`stock_xdxr` | 财报更新、上市、除权除息分别显示日期，缺失时留空。 |
| `main_connect_info`、`main_server_info`、`main_heartbeat`、`ex_server_info`、`mac_server_info`、`main_announcement` | 区分登录时间、服务器时间、交易日、交易时段和公告到期日。MAC 的 TS2、TS3 仅作参考时刻，原数值保留。实测主站无公告，非空到期日用报文测试覆盖。 |
| ICFQS 题材、复盘、龙虎榜原始表 | 已核对 `rq`、`dataDate`、`date`、`time`，以及题材 K 线第 0 表的 `N001`。题材 880572 有 60 条 K 线，题材行情第 0 表含日期与时刻。每日复盘 20261214 有 242 行。个股和营业部详情的午夜日期只显示年月日。其他不透明数字列保持原样。 |

查询 `icfqs_yz_detail_raw` 游资详情时，包括“徐留胜”在内的样本均未返回非空结果。日期列仅通过共用格式化测试和其他龙虎榜表验证。无时间列的 `ex_board_list` 查询出现超时或 EOF，未计入通过项。未对主机探测、文件正文、未知二进制字段等逐条推断时间。

## 复验

```bash
go test -count=1 ./...
go vet ./...
go test -race -count=1 -run 'MAC|Clock|Snapshot|Futures|Quote|Time|KLine|Date|Trade|Minute|Chart|Trading|Transactions' . ./proto ./cmd/webviewer
GOTDX_INTEGRATION=1 go test -v -count=1 ./proto -run IndexClockIntegration
go run ./examples/stock_quotes
go run ./cmd/webviewer
```

离线快照报文见 [snapshot_time_test.go](../proto/snapshot_time_test.go)，指数和跨午夜用例见 [market_clock_test.go](../proto/market_clock_test.go)。实盘查询需要可用的行情节点。查看器在桌面和手机宽度下检查了三个股票快照页面，另核对了关闭逐笔补查后的返回和长表末行。

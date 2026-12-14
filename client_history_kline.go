package gotdx

import (
	"fmt"
	"strconv"
	"time"

	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

// 历史下载协议的一分钟周期编号为 7，兼容普通股票 K 线的编号 8。
func historyKLinePeriod(period uint16) uint16 {
	if period == types.KLINE_TYPE_1MIN {
		return types.KLINE_TYPE_EXHQ_1MIN
	}
	return period
}

// GetHistoryKLine 按 YYYYMMDD 闭区间查询主站未复权历史 K 线，单次最多 1000 根。
// 周期支持 5 分钟（0）、日线（4）、1 分钟（7 或 8）。
func (client *Client) GetHistoryKLine(market uint8, code string, startDate, endDate uint32, period uint16) (*proto.GetHistoryKLineReply, error) {
	obj := proto.NewGetHistoryKLine(&proto.GetHistoryKLineRequest{
		Market: market, Code: code, StartDate: startDate, EndDate: endDate, Period: historyKLinePeriod(period),
	})
	if err := obj.Validate(); err != nil {
		return nil, err
	}
	qc, err := client.quotationClient()
	if err != nil {
		return nil, err
	}
	return qc.execute(obj)
}

// ExGetHistoryKLine 按 YYYYMMDD 闭区间查询扩展站未复权历史 K 线，单次最多 1500 根。
// market 取 types.ExCategory*，周期与 GetHistoryKLine 相同。
func (client *Client) ExGetHistoryKLine(market uint8, code string, startDate, endDate uint32, period uint16) (*proto.GetHistoryKLineReply, error) {
	obj := proto.NewExGetHistoryKLine(&proto.GetHistoryKLineRequest{
		Market: market, Code: code, StartDate: startDate, EndDate: endDate, Period: historyKLinePeriod(period),
	})
	if err := obj.Validate(); err != nil {
		return nil, err
	}
	qc, err := client.exQuotationClient()
	if err != nil {
		return nil, err
	}
	return qc.execute(obj)
}

// StockHistoryKLineMaxDays 按主站单次 1000 根上限估算可请求的交易日数。
func StockHistoryKLineMaxDays(period uint16) (int, error) {
	return historyKLineMaxDays(period, 1000, 48)
}

// GoodsHistoryKLineMaxDays 按扩展站单次 1500 根上限和市场时段估算可请求的交易日数。
func GoodsHistoryKLineMaxDays(market uint8, period uint16) (int, error) {
	// 按市场估算每天的 5 分钟 K 线根数，未列出的市场按 111 根计算。
	bars := 111
	switch market {
	case types.ExCategoryBasicFX, types.ExCategoryCrossFX:
		bars = 285
	case types.ExCategoryCOMEXFutures, types.ExCategoryNYMEXFutures, types.ExCategoryCBOTFutures:
		bars = 276
	case types.ExCategoryHKFinancialFutures:
		bars = 207
	case types.ExCategoryMoneyMarket:
		bars = 138
	case types.ExCategoryGEStock:
		bars = 102
	case types.ExCategorySGStock:
		bars = 84
	case types.ExCategoryUSStock, types.ExCategoryIntlIndex, types.ExCategoryExtendedSectorIndex:
		bars = 78
	case types.ExCategoryDLFutures, types.ExCategoryDLFuturesOption, types.ExCategoryZZFutures:
		bars = 69
	case types.ExCategoryHKMainBoard, types.ExCategoryHKGEM, types.ExCategoryHKFund,
		types.ExCategoryHKIndex, types.ExCategoryHKStock, types.ExCategoryBToH:
		bars = 66
	case types.ExCategoryCFFEXFutures, types.ExCategoryCFFEXOption, types.ExCategorySHStockOption,
		types.ExCategorySZStockOption, types.ExCategoryCSIIndex, types.ExCategoryHuazhengIndex,
		types.ExCategorySZSEIndex, types.ExCategoryRiskControlIndex, types.ExCategoryNEEQ:
		bars = 48
	case types.ExCategoryGZFutures, types.ExCategoryGZOptions:
		bars = 45
	}
	return historyKLineMaxDays(period, 1500, bars)
}

func historyKLineMaxDays(period uint16, limit, bars5m int) (int, error) {
	switch historyKLinePeriod(period) {
	case types.KLINE_TYPE_DAILY:
		return limit, nil
	case types.KLINE_TYPE_5MIN:
		return limit / bars5m, nil
	case types.KLINE_TYPE_EXHQ_1MIN:
		return limit / (bars5m * 5), nil
	default:
		return 0, fmt.Errorf("unsupported history kline period %d", period)
	}
}

// historyKLineDates 只推算缺省日期，显式日期由两个协议的 Validate 统一检查。
func historyKLineDates(startDate, endDate uint32, days, maxDays int) (uint32, uint32, error) {
	if days < 0 {
		return 0, 0, fmt.Errorf("history kline days cannot be negative: %d", days)
	}
	if startDate != 0 && days != 0 {
		return 0, 0, fmt.Errorf("history kline start_date and days cannot both be specified")
	}
	if endDate == 0 {
		endDate = historyKLineYMD(time.Now())
	}
	if startDate != 0 {
		return startDate, endDate, nil
	}
	end, err := time.Parse("20060102", strconv.FormatUint(uint64(endDate), 10))
	if err != nil {
		return 0, 0, fmt.Errorf("invalid history kline end_date %d: %w", endDate, err)
	}
	if days == 0 || days > maxDays {
		days = maxDays
	}

	// 含结束日倒推工作日。周末仅影响起点计算，报文仍使用原结束日期。
	for end.Weekday() == time.Saturday || end.Weekday() == time.Sunday {
		end = end.AddDate(0, 0, -1)
	}
	back := days - 1
	start := end.AddDate(0, 0, -7*(back/5))
	for remain := back % 5; remain > 0; {
		start = start.AddDate(0, 0, -1)
		if start.Weekday() != time.Saturday && start.Weekday() != time.Sunday {
			remain--
		}
	}
	return historyKLineYMD(start), endDate, nil
}

func historyKLineYMD(t time.Time) uint32 {
	return uint32(t.Year()*10000 + int(t.Month())*100 + t.Day())
}

// StockHistoryKLine 单次下载 A 股未复权历史原始 K 线，保留服务端返回的首根和时间。
// startDate、endDate 为 YYYYMMDD 闭区间，endDate 为 0 时取本地当天。
// startDate 为 0 时含结束日回推 days 个工作日（仅跳过周末），days 为 0 或超限时取
// StockHistoryKLineMaxDays 估算值。显式指定 startDate 时 days 必须为 0，不自动翻页。
func (client *Client) StockHistoryKLine(market uint8, code string, period uint16, startDate, endDate uint32, days int) ([]proto.HistoryKLineBar, error) {
	maxDays, err := StockHistoryKLineMaxDays(period)
	if err != nil {
		return nil, err
	}
	startDate, endDate, err = historyKLineDates(startDate, endDate, days, maxDays)
	if err != nil {
		return nil, err
	}
	reply, err := client.GetHistoryKLine(market, code, startDate, endDate, period)
	if err != nil {
		return nil, err
	}
	return reply.List, nil
}

// ExHistoryKLine 单次下载扩展市场未复权历史原始 K 线，日期规则同 StockHistoryKLine，
// 默认天数按 GoodsHistoryKLineMaxDays 估算。
func (client *Client) ExHistoryKLine(market uint8, code string, period uint16, startDate, endDate uint32, days int) ([]proto.HistoryKLineBar, error) {
	maxDays, err := GoodsHistoryKLineMaxDays(market, period)
	if err != nil {
		return nil, err
	}
	startDate, endDate, err = historyKLineDates(startDate, endDate, days, maxDays)
	if err != nil {
		return nil, err
	}
	reply, err := client.ExGetHistoryKLine(market, code, startDate, endDate, period)
	if err != nil {
		return nil, err
	}
	return reply.List, nil
}

// GoodsHistoryKLine 从扩展行情站下载商品的未复权历史 K 线，日期规则同 ExHistoryKLine。
func (client *Client) GoodsHistoryKLine(market uint8, code string, period uint16, startDate, endDate uint32, days int) ([]proto.HistoryKLineBar, error) {
	return client.ExHistoryKLine(market, code, period, startDate, endDate, days)
}

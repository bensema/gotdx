// Command stock_quotes 演示通过统一接口 `StockQuotesDetail` 批量查询沪深证券主行情快照，并打印时间、价格、成交量与换手率。
//
// 运行示例：`go run ./examples/stock_quotes`
package main

import (
	"log"

	"github.com/bensema/gotdx/examples/internal/exampleutil"
	"github.com/bensema/gotdx/types"
)

func main() {
	client := exampleutil.NewMainClient()
	defer client.Disconnect()

	// 市场序列与代码序列按下标一一对应：深市 `000001`、沪市 `600000`；返回带五档买卖盘的详细行情快照。
	items, err := client.StockQuotesDetail(
		[]uint8{types.MarketSZ.Uint8(), types.MarketSH.Uint8()},
		[]string{"000001", "600000"},
	)
	if err != nil {
		log.Fatalln(err)
	}

	// ServerTime 是主站更新时间，盘后也会变化。最后成交取自独立的逐笔接口。
	mac := exampleutil.NewMACClient()
	defer mac.Disconnect()
	for _, item := range items {
		lastTrade := "无记录"
		trades, err := mac.MACTransactions(item.Market, item.Code, 0, 1)
		if err != nil {
			log.Printf("%s 逐笔查询失败 %v", item.Code, err)
		} else if len(trades) > 0 {
			last := trades[len(trades)-1]
			lastTrade = last.Time
			if !last.Datetime.IsZero() {
				lastTrade = last.Datetime.Format("2006-01-02 15:04:05")
			}
		}
		log.Printf("%s 最后成交=%s 快照更新=%s 现价=%.2f 今开=%.2f 最高=%.2f 最低=%.2f 成交量=%d手 换手率=%.2f%%",
			item.Code, lastTrade, item.ServerTime, item.Price, item.Open, item.High, item.Low, item.Vol, item.Turnover)
	}
}

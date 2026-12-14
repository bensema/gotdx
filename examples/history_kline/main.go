// Command history_kline 演示按日期下载未复权原始 K 线，以及对比主站补点后的分钟线。
//
// 运行示例：go run ./examples/history_kline
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/bensema/gotdx/examples/internal/exampleutil"
	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

func main() {
	mainClient := exampleutil.NewMainClient()
	defer mainClient.Disconnect()
	ex := exampleutil.NewExClient()
	defer ex.Disconnect()

	// 固定日期范围，首尾两日都包含在内。显式指定开始日期时最后一个参数 days 填 0。
	stock, err := mainClient.StockHistoryKLine(types.MarketSZ.Uint8(), "000001", types.KLINE_TYPE_5MIN, 20261125, 20261125, 0)
	printBars("深市 000001 5 分钟", stock, err)
	// startDate=0 时，按结束日向前推算 1 个工作日。
	hk, err := ex.GoodsHistoryKLine(types.ExCategoryHKMainBoard, "00700", types.KLINE_TYPE_5MIN, 0, 20261125, 1)
	printBars("港股 00700 5 分钟", hk, err)

	// 传统分钟线在包含 09:31 且取得匹配的开盘首笔时拆分出 09:30。
	bars, err := mainClient.StockKLine(types.KLINE_TYPE_1MIN, types.MarketSZ.Uint8(), "000001", 0, 240, 1, types.AdjustNone)
	if err != nil {
		log.Fatal(err)
	}
	for _, bar := range bars {
		if bar.Hour == 9 && (bar.Minute == 30 || bar.Minute == 31) {
			fmt.Printf("深市 000001 %s 收盘 %.2f 成交量 %.0f 股 成交额 %.2f 元\n", bar.DateTime.Format(time.DateTime), bar.Close, bar.Vol, bar.Amount)
		}
	}
}

func printBars(name string, bars []proto.HistoryKLineBar, err error) {
	if err != nil {
		log.Fatalf("%s 查询失败 %v", name, err)
	}
	fmt.Printf("%s 共 %d 根\n", name, len(bars))
	if len(bars) == 0 {
		return
	}
	fmt.Printf("首根 %s 开 %.3f 高 %.3f 低 %.3f 收 %.3f 成交量 %d，末根 %s\n", bars[0].DateTime.Format(time.DateTime), bars[0].Open, bars[0].High, bars[0].Low, bars[0].Close, bars[0].Vol, bars[len(bars)-1].DateTime.Format(time.DateTime))
}

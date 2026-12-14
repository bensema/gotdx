// Command mac_board_members_quotes 演示 MACBoardMembersQuotesWithFilter 获取板块 `880761` 的成分股报价，
// 按指定排序类型与顺序取前 20 只并打印行情字段。
//
// 运行示例：`go run ./examples/mac_board_members_quotes`
package main

import (
	"log"

	"github.com/bensema/gotdx"
	"github.com/bensema/gotdx/examples/internal/exampleutil"
)

func main() {
	client := exampleutil.NewMACClient()
	defer client.Disconnect()

	// 按涨幅降序取前 20 只，排除 ST 和北交所标的。
	items, err := client.MACBoardMembersQuotesWithFilter("880761", 20, 14, 1, gotdx.MACFilterST, gotdx.MACFilterBJ)
	if err != nil {
		log.Fatalln(err)
	}

	for _, item := range items {
		log.Printf("symbol=%s name=%s close=%.2f pre_close=%.2f turnover=%.2f main_net=%.2f tags=%v",
			item.Symbol, item.Name, item.Close, item.PreClose, item.TurnoverRate, item.MainNetAmount, gotdx.DecodeMACStockTagFlags(item.StockTagFlags))
	}
}

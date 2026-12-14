// Command mac_board_members 演示 MACBoardMembersWithFilter 获取板块 `880761` 的成分股列表，
// 按指定排序类型与顺序取前 20 只并打印代码、市场与名称。
//
// 运行示例：`go run ./examples/mac_board_members`
package main

import (
	"log"

	"github.com/bensema/gotdx"
	"github.com/bensema/gotdx/examples/internal/exampleutil"
)

func main() {
	client := exampleutil.NewMACClient()
	defer client.Disconnect()

	// 按成交量降序取前 20 只，排除 ST 和北交所标的。
	items, err := client.MACBoardMembersWithFilter("880761", 20, uint16(gotdx.MACSortVolume), 1, gotdx.MACFilterST, gotdx.MACFilterBJ)
	if err != nil {
		log.Fatalln(err)
	}

	for _, item := range items {
		log.Printf("mac_board_member sort_type=%d sort_order=%d symbol=%s market=%d name=%s",
			gotdx.MACSortVolume, 1, item.Symbol, item.Market, item.Name)
	}
}

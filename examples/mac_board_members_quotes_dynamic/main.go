// Command mac_board_members_quotes_dynamic 演示按字段位图动态解析板块成分报价：在通用字段预设基础上
// 追加主力净比和 10 日涨幅，按 10 日涨幅降序排列并排除 ST 和北交所标的。
//
// 运行示例：`go run ./examples/mac_board_members_quotes_dynamic`
package main

import (
	"log"

	"github.com/bensema/gotdx"
	"github.com/bensema/gotdx/examples/internal/exampleutil"
)

func main() {
	client := exampleutil.NewMACClient()
	defer client.Disconnect()

	// 板块请求只有前 128 位可选字段，封板状态等高位字段见 mac_symbol_quotes 示例。
	fieldBitmap := gotdx.MACFieldBitmap(
		gotdx.MACPresetCommon,
		gotdx.MACFieldMainNetRatio,
		gotdx.MACFieldChange10DPct,
	)
	reply, err := client.MACBoardMembersQuotesDynamicWithFilter(
		"880761",
		10,
		uint16(gotdx.MACSortChange10DPct),
		uint8(gotdx.MACSortOrderDesc),
		fieldBitmap,
		gotdx.MACFilterST, gotdx.MACFilterBJ,
	)
	if err != nil {
		log.Fatalln(err)
	}

	log.Printf("mac_member_quote_dynamic total=%d count=%d fields=%d bitmap=%x",
		reply.Total, reply.Count, len(reply.ActiveFields), reply.FieldBitmap)

	for _, item := range reply.Stocks[:min(5, len(reply.Stocks))] {
		log.Printf("symbol=%s name=%s close=%v pre_close=%v turnover=%v pe_ttm=%v main_net_ratio=%v change_10d_pct=%v",
			item.Symbol,
			item.Name,
			item.Values["close"],
			item.Values["pre_close"],
			item.Values["turnover"],
			item.Values["pe_ttm"],
			item.Values["main_net_ratio"],
			item.Values["change_10d_pct"],
		)
	}
}

// min 返回 `a`、`b` 中较小的整数，用于把截取条数限制在切片实际长度以内，避免越界。
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Command icfqs_raw 演示如何将 ICFQS 话题列表和批量行情的原始响应转成表格行。
//
// 运行示例：`go run ./examples/icfqs_raw`
package main

import (
	"context"
	"log"

	"github.com/bensema/gotdx"
)

func main() {
	client := gotdx.NewICFQS()
	printTopics(client)
	printQuotes(client)
}

func printTopics(client *gotdx.ICFQSClient) {
	// `ctx` 用 `context.Background()` 不设置超时；`category`、`setcode` 均传空串表示不按分类过滤；
	// `page` 为页码，传 1 表示第 1 页；返回未经字段解析的原始响应映射。
	raw, err := client.ICFQSTopicListRaw(context.Background(), "", "", 1)
	if err != nil {
		log.Fatalln(err)
	}

	// 将原始响应中的结果集转换为按列名对齐的表格行。
	tables := gotdx.ICFQSFormatTables(raw)
	if len(tables) == 0 {
		log.Println("icfqs topic list returned no tables")
		return
	}

	log.Printf("icfqs topic list rows=%d", len(tables[0].Rows))
	// 仅打印第一张表的前 5 行，用 `min(5, len(rows))` 兜底避免越界，同时控制输出长度。
	for i, row := range tables[0].Rows[:min(5, len(tables[0].Rows))] {
		log.Printf("#%d %+v", i+1, row)
	}
}

func printQuotes(client *gotdx.ICFQSClient) {
	codes := []gotdx.ICFQSCode{{Setcode: "0", Code: "000001"}, {Setcode: "1", Code: "600000"}}
	raw, err := client.ICFQSQuotesBatchRaw(context.Background(), codes, nil)
	if err != nil {
		log.Fatalln(err)
	}
	columns, rows := gotdx.ICFQSFormatQuotes(raw)
	log.Printf("icfqs quotes columns=%v rows=%d", columns, len(rows))
	for i, row := range rows {
		log.Printf("#%d %+v", i+1, row)
	}
}

// min 返回 `a`、`b` 中较小的整数，用于把截取条数限制在切片实际长度以内，避免越界。
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

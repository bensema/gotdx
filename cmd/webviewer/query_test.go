package main

import (
	"strings"
	"testing"
	"time"

	"github.com/bensema/gotdx"
	"github.com/bensema/gotdx/proto"
)

// hasMethodDef 在方法清单 `methodDefs` 中按方法标识查找是否存在同名定义。
//
// `key` 为待匹配的方法唯一标识（对应 `methodDef.Key`）；找到返回 `true`，未找到返回 `false`，
// 仅供方法覆盖性断言使用。
func hasMethodDef(key string) bool {
	for _, def := range methodDefs {
		if def.Key == key {
			return true
		}
	}
	return false
}

func TestParseExTableRows(t *testing.T) {
	rows := parseExTableRows("42#IMCI|上期有色,42#T001|通达信商品,")
	if len(rows) != 2 {
		t.Fatalf("unexpected rows len: %d", len(rows))
	}
	if rows[0][1] != "42" || rows[0][2] != "IMCI" || rows[0][3] != "上期有色" {
		t.Fatalf("unexpected first row: %#v", rows[0])
	}
}

func TestParseExTableDetailRows(t *testing.T) {
	columns, rows := parseExTableDetailRows("42#IMCI|3|2,42#T001|4|5|6")
	if len(columns) != 4 {
		t.Fatalf("unexpected columns len: %d", len(columns))
	}
	if len(rows) != 2 || rows[1][3] != "6" {
		t.Fatalf("unexpected rows: %#v", rows)
	}
}

func TestExpandUint8List(t *testing.T) {
	values, err := expandUint8List([]uint8{74}, 3, "categories")
	if err != nil {
		t.Fatalf("expand failed: %v", err)
	}
	if len(values) != 3 || values[0] != 74 || values[1] != 74 || values[2] != 74 {
		t.Fatalf("unexpected expanded values: %#v", values)
	}
}

func TestMethodDefsStockFirst(t *testing.T) {
	if len(methodDefs) == 0 {
		t.Fatal("expected method defs")
	}
	for i := 0; i < len(methodDefs); i++ {
		if methodDefs[i].Group == "连接状态" {
			for j := i + 1; j < len(methodDefs); j++ {
				if methodDefs[j].Group == "股票快照" || methodDefs[j].Group == "股票分时" || methodDefs[j].Group == "股票指数" || methodDefs[j].Group == "股票监控" || methodDefs[j].Group == "股票资料" {
					t.Fatalf("stock group %q appears after connection group", methodDefs[j].Group)
				}
			}
			break
		}
	}
	if methodDefs[0].Group != "股票快照" {
		t.Fatalf("expected stock methods first, got %q", methodDefs[0].Group)
	}
}

func TestMethodDefsIncludeNewComparisonMethods(t *testing.T) {
	keys := []string{
		"stock_file_meta",
		"stock_file_download",
		"stock_file_full",
		"stock_table_file",
		"stock_csv_file",
		"stock_block_flat",
		"ex_file_meta",
		"ex_file_download",
		"mac_board_count",
		"mac_board_members_quotes_dynamic",
		"mac_quotes",
		"mac_server_info",
		"mac_kline_offset",
		"mac_ex_board_count",
		"mac_ex_quotes",
		"icfqs_topic_list_raw",
		"icfqs_topic_search_raw",
		"icfqs_topic_stocks_raw",
		"icfqs_topic_quotes_raw",
		"icfqs_topic_rotation_raw",
		"icfqs_quotes_batch_raw",
		"icfqs_lhb_detail_raw",
		"icfqs_yyb_detail_raw",
		"icfqs_yz_detail_raw",
		"icfqs_mrfp_latest_date_raw",
		"icfqs_mrfp_raw",
		"goods_count",
		"goods_varieties",
		"goods_quotes",
		"goods_kline",
		"goods_history_transaction",
	}
	for _, key := range keys {
		if !hasMethodDef(key) {
			t.Fatalf("missing method def %q", key)
		}
	}
}

func TestRowsFromUnusualIncludesUnusualType(t *testing.T) {
	rows := rowsFromUnusual([]proto.UnusualData{{
		Index:       1,
		Market:      0,
		Code:        "000001",
		Time:        "09:30:00",
		Desc:        "加速拉升",
		Value:       "1.23%",
		UnusualType: 4,
		V1:          1, V2: 1.25, V3: 2.5, V4: 4294967295, Flag: 7,
	}})
	if len(rows) != 1 {
		t.Fatalf("unexpected rows len: %d", len(rows))
	}
	if len(rows[0]) != 12 || strings.Join(rows[0][6:], ",") != "4,1,1.25,2.50,4294967295,7" {
		t.Fatalf("unexpected unusual row: %#v", rows[0])
	}
	mac := rowsFromMACMarketMonitor([]proto.MACMarketMonitorItem{{V4: 4294967295, Flag: 7}})
	if len(mac[0]) != 13 || mac[0][11] != "4294967295" || mac[0][12] != "7" {
		t.Fatalf("unexpected MAC unusual row: %#v", mac[0])
	}
}

func TestRowsIncludeTurnoverColumns(t *testing.T) {
	detailRows := rowsFromQuoteDetail([]proto.SecurityQuote{{
		Market:     0,
		Code:       "000001",
		ServerTime: "09:30:00",
		Price:      10.01,
		Open:       9.80,
		High:       10.20,
		Low:        9.70,
		Vol:        100,
		Amount:     1000,
		Turnover:   1.23,
	}})
	if len(detailRows) != 1 || len(detailRows[0]) != 12 || detailRows[0][10] != "1.23" || detailRows[0][3] != "09:30:00" {
		t.Fatalf("unexpected quote detail rows: %#v", detailRows)
	}

	listRows := rowsFromQuoteList([]proto.QuoteListItem{{
		Market:    0,
		Code:      "000001",
		Price:     10.01,
		PreClose:  9.91,
		Vol:       100,
		Amount:    1000,
		RiseSpeed: 0.56,
		Turnover:  2.34,
	}})
	if len(listRows) != 1 || len(listRows[0]) != 11 || listRows[0][10] != "2.34" {
		t.Fatalf("unexpected quote list rows: %#v", listRows)
	}

	barRows := rowsFromSecurityBars([]proto.SecurityBar{{
		DateTime: time.Date(2024, time.Month(5), 31, 15, 0, 0, 0, time.Local),
		Open:     10,
		High:     11,
		Low:      9,
		Close:    10.5,
		Vol:      12345,
		Amount:   45678,
		Turnover: 3.45,
	}})
	if len(barRows) != 1 || len(barRows[0]) != 11 || barRows[0][8] != "3.45" {
		t.Fatalf("unexpected bar rows: %#v", barRows)
	}

	profileRows := rowsFromVolumeProfile([]proto.VolumeProfileItem{{
		Price: 10.01,
		Vol:   100,
		Buy:   60,
		Sell:  40,
	}}, 4.56, "15:33:12.000")
	if len(profileRows) != 1 || len(profileRows[0]) != 6 || profileRows[0][4] != "4.56" || profileRows[0][5] != "15:33:12" {
		t.Fatalf("unexpected volume profile rows: %#v", profileRows)
	}
}

func TestRowsFromFileMeta(t *testing.T) {
	item := &proto.GetFileMetaReply{
		Size:     1234,
		Unknown1: 7,
		Unknown2: 9,
	}
	copy(item.HashValue[:], []byte("hash-value-demo"))

	rows := rowsFromFileMeta(item)
	if len(rows) != 4 {
		t.Fatalf("unexpected rows len: %d", len(rows))
	}
	if rows[0][1] != "1234" || rows[1][1] != "7" || rows[3][1] != "9" {
		t.Fatalf("unexpected file meta rows: %#v", rows)
	}
	if !strings.HasPrefix(rows[2][1], "68617368") {
		t.Fatalf("unexpected hash row: %#v", rows[2])
	}
}

func TestRowsFromMACQuoteChart(t *testing.T) {
	rows := rowsFromMACQuoteChart([]proto.MACQuoteChartItem{{
		Time:     "09:30:00",
		Price:    10.1,
		Avg:      10.0,
		Vol:      1234,
		Momentum: 0.5,
	}})
	if len(rows) != 1 {
		t.Fatalf("unexpected rows len: %d", len(rows))
	}
	if len(rows[0]) != 5 || rows[0][0] != "09:30:00" || rows[0][3] != "1234" || rows[0][4] != "0.50" {
		t.Fatalf("unexpected mac quote chart rows: %#v", rows)
	}
}

func TestRowsFromMACSymbolBarsIncludesTurnover(t *testing.T) {
	rows := rowsFromMACSymbolBars([]proto.MACSymbolBar{{
		DateTime:    time.Now(),
		Open:        10,
		High:        11,
		Low:         9,
		Close:       10.5,
		Vol:         100,
		Amount:      1000,
		FloatShares: 10000,
		Turnover:    1.23,
	}})
	if len(rows) != 1 || len(rows[0]) != 9 || rows[0][8] != "1.23" {
		t.Fatalf("unexpected mac symbol bars rows: %#v", rows)
	}
}

func TestParseMACBoardMembersQuotesFieldBitmap(t *testing.T) {
	defaultBitmap, err := parseMACBoardMembersQuotesFieldBitmap("")
	if err != nil {
		t.Fatalf("parse default bitmap failed: %v", err)
	}
	if defaultBitmap[0] != 0xff || defaultBitmap[1] != 0xfc {
		t.Fatalf("unexpected default bitmap: %#v", defaultBitmap)
	}

	fullBitmap, err := parseMACBoardMembersQuotesFieldBitmap("full")
	if err != nil {
		t.Fatalf("parse full bitmap failed: %v", err)
	}
	if fullBitmap[0] != 0xff || fullBitmap[19] != 0xff {
		t.Fatalf("unexpected full bitmap: %#v", fullBitmap)
	}

	customBitmap, err := parseMACBoardMembersQuotesFieldBitmap("3100000000000000000000000000000000000000")
	if err != nil {
		t.Fatalf("parse custom bitmap failed: %v", err)
	}
	if customBitmap[0] != 0x31 || customBitmap[1] != 0x00 {
		t.Fatalf("unexpected custom bitmap: %#v", customBitmap)
	}
}

func TestRowsFromMACBoardMemberQuotesDynamic(t *testing.T) {
	reply := &proto.MACBoardMembersQuotesDynamicReply{
		ActiveFields: []proto.MACDynamicFieldDef{
			{Name: "pre_close"},
			{Name: "close"},
			{Name: "vol"},
		},
		Stocks: []proto.MACBoardMemberQuoteDynamicItem{{
			Market: 1,
			Symbol: "600000",
			Name:   "BANK",
			Values: map[string]any{
				"pre_close": 10.1,
				"close":     10.5,
				"vol":       uint32(1234),
			},
		}},
	}

	columns := columnsFromMACBoardMemberQuotesDynamic(reply)
	if len(columns) != 6 || columns[3] != "pre_close" || columns[5] != "vol" {
		t.Fatalf("unexpected dynamic columns: %#v", columns)
	}

	rows := rowsFromMACBoardMemberQuotesDynamic(reply)
	if len(rows) != 1 || len(rows[0]) != 6 {
		t.Fatalf("unexpected dynamic rows: %#v", rows)
	}
	if rows[0][0] != "1" || rows[0][1] != "600000" || rows[0][3] != "10.10" || rows[0][5] != "1234" {
		t.Fatalf("unexpected dynamic row values: %#v", rows[0])
	}
}

func TestMACBoardFilterParams(t *testing.T) {
	for _, key := range []string{"mac_board_members", "mac_board_members_quotes", "mac_board_members_quotes_dynamic"} {
		def := methodMap[key]
		found := false
		for _, param := range def.Params {
			if param.Key == "exclude_filter" && param.Default == "0" {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s missing exclude_filter", key)
		}
		if _, _, err := runMethod(def, map[string]string{"exclude_filter": "256"}); err == nil || !strings.Contains(err.Error(), "exclude_filter") {
			t.Errorf("%s invalid filter error: %v", key, err)
		}
	}
}

func TestMACQuoteLabels(t *testing.T) {
	fields := []proto.MACDynamicFieldDef{{Name: "stock_tag_flags"}, {Name: "recent_indicator"}, {Name: "change_up_type"}}
	values := map[string]any{"stock_tag_flags": uint32(6), "recent_indicator": 80.0, "change_up_type": int32(9)}
	symbols := rowsFromMACSymbolQuotes(&proto.MACSymbolQuotesReply{
		ActiveFields: fields, Stocks: []proto.MACSymbolQuoteItem{{Values: values}},
	})
	members := rowsFromMACBoardMemberQuotesDynamic(&proto.MACBoardMembersQuotesDynamicReply{
		ActiveFields: fields, Stocks: []proto.MACBoardMemberQuoteDynamicItem{{Values: values}},
	})
	for _, row := range [][]string{symbols[0], members[0]} {
		if row[3] != "6 (融资融券、沪港通)" || row[4] != "80 (价量齐升，多头)" || row[5] != "9 (炸板)" {
			t.Errorf("unexpected quote fields: %v", row)
		}
	}
	if formatMACField("recent_indicator", 80.5) != "80.50" || formatMACField("change_up_type", nil) != "" {
		t.Fatal("invalid or absent indicators should not get a label")
	}
	fixed := rowsFromMACBoardMemberQuotes([]proto.MACBoardMemberQuoteItem{{BoardStrength: -12, StockTagFlags: 6, PreIOPV: 1.25, MainNetAmount: 1234}})
	if len(fixed[0]) != 12 || strings.Join(fixed[0][8:], ",") != "-12,6 (融资融券、沪港通),1.25,1234.00" {
		t.Fatalf("unexpected fixed fields: %v", fixed)
	}
}

func TestRowsFromMACDynamicFieldDefs(t *testing.T) {
	rows := rowsFromMACDynamicFieldDefs([]proto.MACDynamicFieldDef{{
		Bit:         0x25,
		Name:        "speed_pct",
		Format:      "float32",
		Description: "涨速",
	}})
	if len(rows) != 1 || len(rows[0]) != 4 {
		t.Fatalf("unexpected field rows: %#v", rows)
	}
	if rows[0][0] != "37" || rows[0][1] != "speed_pct" || rows[0][3] != "涨速" {
		t.Fatalf("unexpected field row values: %#v", rows[0])
	}
}

func TestRowsFromICFQSResponses(t *testing.T) {
	tableRaw := map[string]any{
		"ResultSets": []any{
			map[string]any{
				"ColName": []any{"code", "name"},
				"Content": []any{
					[]any{"000001", "PINGAN"},
				},
			},
			map[string]any{
				"ColName": []any{"topic", "pct"},
				"Content": []any{
					[]any{"AI", "3.21"},
				},
			},
		},
	}
	columns, rows := rowsFromICFQSTables(tableRaw)
	if len(columns) != 2 || len(rows) != 1 || rows[0][0] != "000001" || rows[0][1] != "PINGAN" {
		t.Fatalf("unexpected icfqs table rows: columns=%#v rows=%#v", columns, rows)
	}
	columns, rows = rowsFromICFQSTable(tableRaw, 1)
	if len(columns) != 2 || columns[0] != "topic" || len(rows) != 1 || rows[0][0] != "AI" || rows[0][1] != "3.21" {
		t.Fatalf("unexpected icfqs indexed table rows: columns=%#v rows=%#v", columns, rows)
	}

	listRaw := map[string]any{
		"ListHead": map[string]any{"ItemHead": []any{"Code", "NOW"}},
		"ListItem": []any{
			map[string]any{"Item": []any{"000001", "12.34"}},
		},
	}
	columns, rows = rowsFromICFQSListItems(listRaw)
	if len(columns) != 2 || columns[1] != "NOW" || rows[0][1] != "12.34" {
		t.Fatalf("unexpected icfqs list rows: columns=%#v rows=%#v", columns, rows)
	}
}

func TestICFQSQuoteResponseVariants(t *testing.T) {
	head := map[string]any{"ItemHead": []any{"Code", "NOW"}}
	items := []any{map[string]any{"Item": []any{"000001"}}}
	quotes := map[string]any{"ColName": []any{"Code", "NOW"}, "Content": []any{[]any{"000001"}}}
	for name, raw := range map[string]map[string]any{
		"lower":       {"listhead": head, "listitem": items},
		"camel":       {"listHead": head, "listItem": items},
		"one table":   {"ResultSets": []any{quotes}},
		"empty list":  {"ListItem": []any{}, "ListHead": head, "ResultSets": []any{nil, quotes}},
		"prefer list": {"ListHead": head, "ListItem": items, "ResultSets": []any{nil}},
	} {
		t.Run(name, func(t *testing.T) {
			columns, rows := rowsFromICFQSListItems(raw)
			if len(columns) != 2 || columns[0] != "Code" || len(rows) != 1 ||
				len(rows[0]) != 2 || rows[0][0] != "000001" || rows[0][1] != "" {
				t.Fatalf("columns=%v rows=%v", columns, rows)
			}
		})
	}
}

func TestParseICFQSParams(t *testing.T) {
	tableIndex, err := parseICFQSTableIndex(map[string]string{"table_index": "2"}, 0)
	if err != nil {
		t.Fatalf("parse table index failed: %v", err)
	}
	if tableIndex != 2 {
		t.Fatalf("unexpected table index: %d", tableIndex)
	}

	codes, err := parseICFQSCodeParams(map[string]string{
		"setcodes": "2",
		"codes":    "308742,308743",
	}, "", "")
	if err != nil {
		t.Fatalf("parse icfqs codes failed: %v", err)
	}
	expected := []gotdx.ICFQSCode{
		{Setcode: "2", Code: "308742"},
		{Setcode: "2", Code: "308743"},
	}
	if len(codes) != len(expected) || codes[1] != expected[1] {
		t.Fatalf("unexpected icfqs codes: %#v", codes)
	}

	_, err = parseICFQSCodeParams(map[string]string{
		"setcodes": "0,1",
		"codes":    "000001",
	}, "", "")
	if err == nil {
		t.Fatal("expected setcodes/codes count error")
	}
}

func TestNormalizeTableRows(t *testing.T) {
	columns, rows := normalizeTableRows([][]string{
		{"a", "b"},
		{"1"},
	}, "col")
	if len(columns) != 2 || columns[0] != "col_0" || columns[1] != "col_1" {
		t.Fatalf("unexpected columns: %#v", columns)
	}
	if len(rows) != 2 || len(rows[1]) != 2 || rows[1][0] != "1" || rows[1][1] != "" {
		t.Fatalf("unexpected normalized rows: %#v", rows)
	}
}

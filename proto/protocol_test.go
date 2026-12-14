package proto

import (
	"bytes"
	"encoding/binary"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/bensema/gotdx/types"
)

func TestSeqIDConcurrent(t *testing.T) {
	const (
		workers   = 16
		perWorker = 128
	)

	ids := make(chan uint32, workers*perWorker)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range perWorker {
				ids <- seqID()
			}
		})
	}
	wg.Wait()
	close(ids)

	seen := make(map[uint32]struct{}, workers*perWorker)
	for id := range ids {
		if _, exists := seen[id]; exists {
			t.Fatalf("duplicate sequence ID: %d", id)
		}
		seen[id] = struct{}{}
	}
	if len(seen) != workers*perWorker {
		t.Fatalf("unexpected sequence ID count: %d", len(seen))
	}
}

// encodePrice 将整数价格按通达信变长编码规则编码为变长字节。
// 参数 `value` 为待编码的整数价格，允许负数；负号由首字节 `0x40` 标志位承载，
// 后续字节最高位为 1 表示仍有续字节；返回编码后的字节切片，不产生错误。
func encodePrice(value int) []byte {
	sign := value < 0
	if sign {
		value = -value
	}

	first := byte(value & 0x3f)
	value >>= 6
	if sign {
		first |= 0x40
	}
	if value > 0 {
		first |= 0x80
	}

	out := []byte{first}
	for value > 0 {
		part := byte(value & 0x7f)
		value >>= 7
		if value > 0 {
			part |= 0x80
		}
		out = append(out, part)
	}

	return out
}

// encodeVolumeProfilePriceDelta 将资金分布价格差按无符号变长规则编码为字节。
// 参数 `value` 为待编码的 `int32` 差值；该编码不携带独立负号标志位，
// 负数先按位模式转无符号再编码；返回编码后的字节切片，不产生错误。
func encodeVolumeProfilePriceDelta(value int32) []byte {
	u := uint32(value)
	first := byte(u & 0x3f)
	u >>= 6
	if u > 0 {
		first |= 0x80
	}

	out := []byte{first}
	for u > 0 {
		part := byte(u & 0x7f)
		u >>= 7
		if u > 0 {
			part |= 0x80
		}
		out = append(out, part)
	}

	return out
}

// mustBuildRequest 调用消息的 `BuildRequest` 生成请求报文。
// 参数 `msg` 为待构造的协议消息；返回生成的原始报文字节切片；
// 构造失败时通过 `t` 调用 `Fatalf` 终止测试。
func mustBuildRequest(t *testing.T, msg RequestBuilder) []byte {
	t.Helper()
	raw, err := msg.BuildRequest()
	if err != nil {
		t.Fatalf("build request failed: %v", err)
	}
	return raw
}

// readReqHeader 解析标准协议请求报文头部。
// 参数 `raw` 为完整请求报文，仅取前 12 字节解码为 `ReqHeader`；
// 返回解码后的头部；字节不足或解码失败时通过 `t` 调用 `Fatalf` 终止测试。
func readReqHeader(t *testing.T, raw []byte) ReqHeader {
	t.Helper()
	var header ReqHeader
	if err := binary.Read(bytes.NewReader(raw[:12]), binary.LittleEndian, &header); err != nil {
		t.Fatalf("read header failed: %v", err)
	}
	return header
}

// TestBaseUnit 验证 `ETF` 使用千分位，其他证券保持默认百分位。
func TestBaseUnit(t *testing.T) {
	tests := map[string]float64{
		"510300": 1000,
		"560000": 1000,
		"580000": 1000,
		"159307": 1000,
		"150001": 1000,
		"600000": 100,
		"000001": 100,
		"430047": 100,
	}
	for code, want := range tests {
		if got := baseUnit(code); got != want {
			t.Errorf("base unit for %s: got %v, want %v", code, got, want)
		}
	}
}

func TestGetSecurityCountBuildRequestUsesTodayDate(t *testing.T) {
	msg := NewGetSecurityCount(&GetSecurityCountRequest{Market: 1})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_SECURITYCOUNT {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	var req GetSecurityCountRequest
	if err := binary.Read(bytes.NewReader(raw[12:]), binary.LittleEndian, &req); err != nil {
		t.Fatalf("read request failed: %v", err)
	}

	if req.Market != 1 {
		t.Fatalf("unexpected market: %d", req.Market)
	}
	if req.Date != todayDate() {
		t.Fatalf("unexpected date: got %d want %d", req.Date, todayDate())
	}
}

func TestGetSecurityListBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetSecurityList(&GetSecurityListRequest{Market: 1, Start: 5})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_SECURITYLIST {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	var req GetSecurityListRequest
	if err := binary.Read(bytes.NewReader(raw[12:]), binary.LittleEndian, &req); err != nil {
		t.Fatalf("read request failed: %v", err)
	}
	if req.Start != 5 {
		t.Fatalf("unexpected start: %d", req.Start)
	}
	if req.Count != 1600 {
		t.Fatalf("unexpected count: %d", req.Count)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	code := [6]byte{'6', '0', '0', '0', '0', '0'}
	if err := binary.Write(buf, binary.LittleEndian, code); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(100)); err != nil {
		t.Fatal(err)
	}
	name := [16]byte{'T', 'E', 'S', 'T'}
	if err := binary.Write(buf, binary.LittleEndian, name); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(1.5)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, int8(2)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(12.34)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(7)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(8)); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if reply.Count != 1 {
		t.Fatalf("unexpected reply count: %d", reply.Count)
	}
	stock := reply.List[0]
	if stock.Code != "600000" {
		t.Fatalf("unexpected code: %q", stock.Code)
	}
	if stock.Vol != 100 || stock.VolUnit != 100 {
		t.Fatalf("unexpected vol: %d/%d", stock.Vol, stock.VolUnit)
	}
	if stock.Name != "TEST" {
		t.Fatalf("unexpected name: %q", stock.Name)
	}
	if stock.DecimalPoint != 2 {
		t.Fatalf("unexpected decimal point: %d", stock.DecimalPoint)
	}
	if math.Abs(stock.PreClose-12.34) > 0.001 {
		t.Fatalf("unexpected pre_close: %f", stock.PreClose)
	}
	if stock.Unknown2 != 7 || stock.Unknown3 != 8 {
		t.Fatalf("unexpected unknowns: %d/%d", stock.Unknown2, stock.Unknown3)
	}
}

func TestGetMinuteTimeDataBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetMinuteTimeData(&GetMinuteTimeDataRequest{
		Market: 1,
		Code:   [6]byte{'6', '0', '0', '0', '0', '0'},
		Start:  3,
		Count:  10,
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_MINUTETIMEDATA {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	var req GetMinuteTimeDataRequest
	if err := binary.Read(bytes.NewReader(raw[12:]), binary.LittleEndian, &req); err != nil {
		t.Fatalf("read request failed: %v", err)
	}
	if req.Start != 3 || req.Count != 10 {
		t.Fatalf("unexpected request: %+v", req)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(2)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(0)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(1000))
	buf.Write(encodePrice(100000))
	buf.Write(encodePrice(10))
	buf.Write(encodePrice(5))
	buf.Write(encodePrice(100))
	buf.Write(encodePrice(20))

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if reply.Count != 2 {
		t.Fatalf("unexpected count: %d", reply.Count)
	}
	if math.Abs(reply.List[0].Price-10.0) > 0.001 || math.Abs(reply.List[0].Avg-10.0) > 0.001 {
		t.Fatalf("unexpected first point: %+v", reply.List[0])
	}
	if math.Abs(reply.List[1].Price-10.05) > 0.001 || math.Abs(reply.List[1].Avg-10.01) > 0.001 {
		t.Fatalf("unexpected second point: %+v", reply.List[1])
	}
}

func TestGetHistoryMinuteTimeDataBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetHistoryMinuteTimeData(&GetHistoryMinuteTimeDataRequest{
		Date:   20240531,
		Market: 1,
		Code:   [6]byte{'6', '0', '0', '0', '0', '0'},
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_HISTORYMINUTETIMEDATE {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	var req GetHistoryMinuteTimeDataRequest
	if err := binary.Read(bytes.NewReader(raw[12:]), binary.LittleEndian, &req); err != nil {
		t.Fatalf("read request failed: %v", err)
	}
	if req.Date != -20240531 {
		t.Fatalf("unexpected request date: %d", req.Date)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(0)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(1000))
	buf.Write(encodePrice(100000))
	buf.Write(encodePrice(20))

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if reply.Count != 1 {
		t.Fatalf("unexpected count: %d", reply.Count)
	}
	if math.Abs(reply.List[0].Price-10.0) > 0.001 || math.Abs(reply.List[0].Avg-10.0) > 0.001 {
		t.Fatalf("unexpected point: %+v", reply.List[0])
	}
}

// 验证空报文或超短报文返回错误而非触发 `panic`（修复前 `data[:2]` 会越界）。
func TestGetHistoryMinuteTimeDataParseResponseShortData(t *testing.T) {
	msg := NewGetHistoryMinuteTimeData(&GetHistoryMinuteTimeDataRequest{
		Date:   20260811,
		Market: 0,
		Code:   [6]byte{'0', '0', '0', '7', '7', '9'},
	})

	// 空报文：修复前会触发切片下标越界并崩溃。
	if err := msg.ParseResponse(&RespHeader{}, []byte{}); err == nil {
		t.Fatal("expected error for empty payload")
	}
	// 少于 10 字节的头部报文同样应返回错误。
	if err := msg.ParseResponse(&RespHeader{}, make([]byte, 4)); err == nil {
		t.Fatal("expected error for short payload")
	}
}

// 验证 `Count` 声称的条数超过实际报文长度时，返回错误而非触发 `panic`。
func TestGetHistoryMinuteTimeDataParseResponseTruncatedData(t *testing.T) {
	msg := NewGetHistoryMinuteTimeData(&GetHistoryMinuteTimeDataRequest{
		Date:   20260811,
		Market: 0,
		Code:   [6]byte{'0', '0', '0', '7', '7', '9'},
	})

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(100)); err != nil { // 声称 100 条
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(0)); err != nil {
		t.Fatal(err)
	}
	// 正文只有 2 字节，远不足以承载 100 条记录。
	buf.Write(encodePrice(10))

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err == nil {
		t.Fatal("expected truncated payload error")
	}
}

// 验证变长价格字段在续字节处截断时，返回错误而非触发 `panic`。
// 修复前 `readPriceField` 仅检查起始位置，读取续字节时会越界。
func TestGetHistoryMinuteTimeDataParseResponseTruncatedVarint(t *testing.T) {
	msg := NewGetHistoryMinuteTimeData(&GetHistoryMinuteTimeDataRequest{
		Date:   20260811,
		Market: 0,
		Code:   [6]byte{'0', '0', '0', '7', '7', '9'},
	})

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(0)); err != nil {
		t.Fatal(err)
	}
	// 变长字段以续位 `0x80` 开头但无后续字节，直接越界。
	buf.Write([]byte{0x80})

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err == nil {
		t.Fatal("expected error for truncated varint field")
	}
}

func TestGetSecurityBarsBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetSecurityBars(&GetSecurityBarsRequest{
		Market:   1,
		Code:     [6]byte{'6', '0', '0', '0', '0', '0'},
		Category: types.KLINE_TYPE_DAILY,
		Times:    2,
		Start:    3,
		Count:    4,
		Adjust:   1,
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_SECURITYBARS {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	var req GetSecurityBarsRequest
	if err := binary.Read(bytes.NewReader(raw[12:]), binary.LittleEndian, &req); err != nil {
		t.Fatalf("read request failed: %v", err)
	}
	if req.Times != 2 || req.Adjust != 1 || req.Start != 3 || req.Count != 5 {
		t.Fatalf("unexpected request: %+v", req)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(2)); err != nil {
		t.Fatal(err)
	}
	writeBar := func(date uint32, open int, close int, high int, low int, vol float32, amount float32) {
		t.Helper()
		if err := binary.Write(buf, binary.LittleEndian, date); err != nil {
			t.Fatal(err)
		}
		buf.Write(encodePrice(open))
		buf.Write(encodePrice(close))
		buf.Write(encodePrice(high))
		buf.Write(encodePrice(low))
		if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(vol)); err != nil {
			t.Fatal(err)
		}
		if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(amount)); err != nil {
			t.Fatal(err)
		}
	}
	writeBar(20240530, 12000, 12100, 12200, 11900, 2000.5, 5000.25)
	writeBar(20240531, 12345, 12355, 12400, 12200, 3456.5, 7890.25)
	if err := binary.Write(buf, binary.LittleEndian, uint16(7)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(9)); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if reply.Count != 1 {
		t.Fatalf("unexpected count: %d", reply.Count)
	}
	bar := reply.List[0]
	if bar.DateTime != time.Date(2024, time.Month(5), 31, 15, 0, 0, 0, time.Local) {
		t.Fatalf("unexpected datetime: %s", bar.DateTime)
	}
	if math.Abs(bar.Open-12.345) > 0.0001 || math.Abs(bar.Close-12.355) > 0.0001 {
		t.Fatalf("unexpected prices: %+v", bar)
	}
	if math.Abs(bar.Vol-3456.5) > 0.001 || math.Abs(bar.Amount-7890.25) > 0.001 {
		t.Fatalf("unexpected volume/amount: %+v", bar)
	}
	if bar.UpCount != 7 || bar.DownCount != 9 {
		t.Fatalf("unexpected counts: %+v", bar)
	}
}

// TestGetSecurityBarsEmptyReplyNoUnderflow 覆盖空应答回归：服务器对无数据周期
// 返回 `Count=0`，解析时"多要一条昨收基准"的减一不得下溢成 65535（否则
// `isEmptyReply` 判空失效、空数据换节点不触发）。修复前该场景得到
// `Count=65535` 且 `List` 长度与 65535 不符。
func TestGetSecurityBarsEmptyReplyNoUnderflow(t *testing.T) {
	msg := NewGetSecurityBars(&GetSecurityBarsRequest{
		Market:   1,
		Code:     [6]byte{'6', '0', '0', '0', '0', '0'},
		Category: types.KLINE_TYPE_DAILY,
		Times:    2,
		Start:    3,
		Count:    4,
		Adjust:   1,
	})
	if err := msg.ParseResponse(&RespHeader{}, []byte{0, 0}); err != nil {
		t.Fatalf("parse empty response failed: %v", err)
	}
	reply := msg.Response()
	if reply.Count != 0 {
		t.Fatalf("empty reply underflow: count=%d, want 0", reply.Count)
	}
	if len(reply.List) != 0 {
		t.Fatalf("empty reply should have no bars, got %d", len(reply.List))
	}
}

func TestGetSecurityQuotesBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetSecurityQuotes(&GetSecurityQuotesRequest{
		StockList: []Stock{{Market: 1, Code: "600000"}},
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_SECURITYQUOTES {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint8(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("600000")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(7)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(1234))
	buf.Write(encodePrice(-10))
	buf.Write(encodePrice(-5))
	buf.Write(encodePrice(20))
	buf.Write(encodePrice(-30))
	buf.Write(encodePrice(100))
	buf.Write(encodePrice(15))
	buf.Write(encodePrice(10000))
	buf.Write(encodePrice(500))
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(123456.5)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(300))
	buf.Write(encodePrice(400))
	buf.Write(encodePrice(50))
	buf.Write(encodePrice(60))
	for i := 0; i < 5; i++ {
		buf.Write(encodePrice(-(i + 1)))
		buf.Write(encodePrice(i + 1))
		buf.Write(encodePrice(100 + i))
		buf.Write(encodePrice(200 + i))
	}
	if err := binary.Write(buf, binary.LittleEndian, int16(3)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, [4]byte{}); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, int16(25)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(9)); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if reply.Count != 1 {
		t.Fatalf("unexpected count: %d", reply.Count)
	}
	quote := reply.List[0]
	if quote.Code != "600000" {
		t.Fatalf("unexpected code: %q", quote.Code)
	}
	if math.Abs(quote.Close-12.34) > 0.001 || math.Abs(quote.PreClose-12.24) > 0.001 {
		t.Fatalf("unexpected prices: %+v", quote)
	}
	if math.Abs(quote.Open-12.29) > 0.001 || math.Abs(quote.High-12.54) > 0.001 || math.Abs(quote.Low-12.04) > 0.001 {
		t.Fatalf("unexpected OHLC: %+v", quote)
	}
	if quote.ServerTime != "00:00:00.000" {
		t.Fatalf("unexpected server time: %s", quote.ServerTime)
	}
	if math.Abs(quote.Bid1-12.33) > 0.001 || math.Abs(quote.Ask1-12.35) > 0.001 {
		t.Fatalf("unexpected level1: %+v", quote)
	}
	if quote.BidVol1 != 100 || quote.AskVol1 != 200 {
		t.Fatalf("unexpected level1 vol: %+v", quote)
	}
	if math.Abs(quote.Rate-0.25) > 0.001 {
		t.Fatalf("unexpected rate: %+v", quote)
	}
}

func TestSecurityQuoteServerTime(t *testing.T) {
	cases := []struct {
		market              byte
		code                string
		basePrice, timeDiff int
		want                string
	}{
		// 构造整点前后两笔不同价格的报价。
		{0, "000001", 1201, 13_594_500, "13:59:57.000"},
		{0, "000001", 1202, 13_998_799, "14:00:00.000"},
		// 实测的基准价和差值，预期时间来自 0x0547 的独立 HHMMSS 字段。
		{2, "920009", 2437, 14_997_564, "15:00:00.000"},
		{1, "600519", 153980, 15_146_221, "15:30:02.000"},
		{1, "510880", 3455, 152_999_553, "15:30:03.000"},
		{1, "900901", 505, 150_000_487, "15:00:01.000"},
		{1, "113052", 1_111_310, 1_498_918_642, "15:00:03.000"},
		// 上午的三位、四位报价，以及缺失或越界的时间。
		{1, "510880", 3455, 9_30_00_000 - 3455, "09:30:00.000"},
		{1, "113052", 1_111_310, 9_30_00_0000 - 1_111_310, "09:30:00.000"},
		{0, "000001", 1201, 0, "00:00:00.000"},
		{1, "520800", 0, 1000, "00:00:00.000"},
		{0, "000001", 1201, 24_00_00_00 - 1201, "00:00:00.000"},
		{0, "000001", 1201, 9_60_00_00 - 1201, "00:00:00.000"},
		{0, "000001", 1201, 9_30_60_00 - 1201, "00:00:00.000"},
	}
	for _, tc := range cases {
		data := []byte{0, 0, 1, 0, tc.market}
		data = append(data, tc.code...)
		data = append(data, 0, 0) // 活跃度
		data = append(data, encodePrice(tc.basePrice)...)
		data = append(data, 0, 0, 0, 0) // 昨收、开、高、低差值
		data = append(data, encodePrice(tc.timeDiff)...)
		data = append(data, make([]byte, 41)...) // 其余量价、五档及尾部字段

		msg := NewGetSecurityQuotes(nil)
		if err := msg.ParseResponse(&RespHeader{}, data); err != nil {
			t.Fatal(err)
		}
		if got := msg.Response().List[0].ServerTime; got != tc.want {
			t.Errorf("%s base=%d delta=%d: ServerTime = %s, want %s", tc.code, tc.basePrice, tc.timeDiff, got, tc.want)
		}
	}
}

func TestGetIndexMomentumBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetIndexMomentum(&GetIndexMomentumRequest{
		Market: 1,
		Code:   [6]byte{'0', '0', '0', '0', '0', '1'},
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_INDEXMOMENTUM {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(3)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(1))
	buf.Write(encodePrice(2))
	buf.Write(encodePrice(-1))

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if reply.Count != 3 {
		t.Fatalf("unexpected count: %d", reply.Count)
	}
	want := []int{1, 3, 2}
	for i, value := range want {
		if reply.Values[i] != value {
			t.Fatalf("unexpected values: %+v", reply.Values)
		}
	}
}

func TestChartSamplingCountFromPriceHeader(t *testing.T) {
	// 偏移 34 与 40 的值不一定相同。只有偏移 40 的点数控制本次价格序列。
	for _, tc := range []struct{ first, count, available, want uint16 }{
		{1, 3, 3, 3}, {61, 2, 4, 2}, {61, 3, 2, 2}, {61, 0, 0, 0},
	} {
		data := make([]byte, 42+4*tc.available)
		binary.LittleEndian.PutUint16(data[34:], tc.first)
		binary.LittleEndian.PutUint16(data[40:], tc.count)
		msg := NewGetChartSampling(nil)
		if err := msg.ParseResponse(&RespHeader{}, data); err != nil {
			t.Fatal(err)
		}
		if got := msg.Response(); got.Count != tc.want || len(got.Prices) != int(tc.want) {
			t.Errorf("%+v: count=%d prices=%d", tc, got.Count, len(got.Prices))
		}
	}
}

func TestGetChartSamplingBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetChartSampling(&GetChartSamplingRequest{
		Market: 1,
		Code:   [6]byte{'0', '0', '0', '0', '0', '1'},
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_CHARTSAMPLING {
		t.Fatalf("unexpected method: %#x", header.Method)
	}
	// 图表抽样请求的长度字段包含末尾的一个保留零字节。
	if len(raw) != 49 || binary.LittleEndian.Uint16(raw[6:8]) != 39 ||
		binary.LittleEndian.Uint16(raw[8:10]) != 39 || raw[48] != 0 {
		t.Fatalf("unexpected sampling frame %x", raw)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("000001")); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write(make([]byte, 26)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(2)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(12.34)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(2)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(12.35)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(12.36)); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if reply.Market != 1 || reply.Code != "000001" || reply.Count != 2 {
		t.Fatalf("unexpected reply: %+v", reply)
	}
	if math.Abs(reply.PreClose-12.34) > 0.001 || math.Abs(reply.Prices[0]-12.35) > 0.001 || math.Abs(reply.Prices[1]-12.36) > 0.001 {
		t.Fatalf("unexpected prices: %+v", reply)
	}
}

func TestGetAuctionBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetAuction(&GetAuctionRequest{
		Market: 1,
		Code:   [6]byte{'6', '0', '0', '0', '0', '0'},
		Start:  2,
		Count:  3,
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_AUCTION {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	var req GetAuctionRequest
	if err := binary.Read(bytes.NewReader(raw[12:]), binary.LittleEndian, &req); err != nil {
		t.Fatalf("read request failed: %v", err)
	}
	if req.Mode != 3 || req.Start != 2 || req.Count != 3 {
		t.Fatalf("unexpected request: %+v", req)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(9*60+25)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(12.34)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(1000)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(200)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint8(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint8(30)); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	item := msg.Response().List[0]
	if item.Time != "09:25:30" || math.Abs(item.Price-12.34) > 0.001 || item.Matched != 1000 || item.Unmatched != 200 {
		t.Fatalf("unexpected auction item: %+v", item)
	}
}

func TestGetUnusualBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetUnusual(&GetUnusualRequest{
		Market: 1,
		Start:  10,
		Count:  20,
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_UNUSUAL {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	record := new(bytes.Buffer)
	if err := binary.Write(record, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := record.Write([]byte("600000")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(record, binary.LittleEndian, uint8(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(record, binary.LittleEndian, uint8(0x04)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(record, binary.LittleEndian, uint8(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(record, binary.LittleEndian, uint16(12)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(record, binary.LittleEndian, uint16(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(record, binary.LittleEndian, uint8(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(record, binary.LittleEndian, math.Float32bits(0.0123)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(record, binary.LittleEndian, math.Float32bits(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(record, binary.LittleEndian, math.Float32bits(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(record, binary.LittleEndian, uint8(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(record, binary.LittleEndian, uint8(9)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(record, binary.LittleEndian, uint16(3015)); err != nil {
		t.Fatal(err)
	}
	if record.Len() != 32 {
		t.Fatalf("unexpected record size: %d", record.Len())
	}
	if _, err := buf.Write(record.Bytes()); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	item := msg.Response().List[0]
	if item.Code != "600000" || item.Time != "09:30:15" || item.Desc != "加速拉升" || item.Value != "1.23%" || item.UnusualType != 0x04 {
		t.Fatalf("unexpected unusual item: %+v", item)
	}
}

func TestUnusualUnsignedV4(t *testing.T) {
	// 同一条大单托盘记录在主站和 MAC 上共用 <B2fI 负载。末四字节若按 float32 解码会得到 NaN。
	data := []byte{
		1, 0,
		1, 0, '6', '0', '0', '0', '0', '0', 0, 0x10, 0, 12, 0, 0, 0,
		1, 0, 0, 0xa0, 0x3f, 0, 0, 0x48, 0x41, 0xff, 0xff, 0xff, 0xff,
		7, 9, 0xc7, 0x0b,
	}
	const want = "4294967295.00/12.50"
	main := NewGetUnusual(nil)
	if err := main.ParseResponse(&RespHeader{}, data); err != nil {
		t.Fatal(err)
	}
	if got := main.Response().List[0]; got.Desc != "大单托盘" || got.Value != want ||
		got.V1 != 1 || got.V2 != 1.25 || got.V3 != 12.5 || got.V4 != 4294967295 || got.Flag != 7 {
		t.Errorf("unexpected main record: %+v", got)
	}
	mac := NewMACMarketMonitor(nil)
	if err := mac.ParseResponse(&RespHeader{}, data); err != nil {
		t.Fatal(err)
	}
	if got := mac.Response().List[0]; got.Desc != "大单托盘" || got.Value != want ||
		got.V1 != 1 || got.V2 != 1.25 || got.V3 != 12.5 || got.V4 != 4294967295 || got.Flag != 7 {
		t.Errorf("unexpected MAC record: %+v", got)
	}
}

func TestUnusualLimitSubtype(t *testing.T) {
	data := make([]byte, 34)
	data[0] = 1
	record := data[2:]
	record[9] = 0x14
	record[15], record[16] = 1, 2
	binary.LittleEndian.PutUint32(record[17:21], math.Float32bits(12.5))
	binary.LittleEndian.PutUint32(record[21:25], math.Float32bits(100))
	copy(record[25:28], []byte{1, 2, 3})
	msg := NewMACMarketMonitor(nil)
	if err := msg.ParseResponse(&RespHeader{}, data); err != nil {
		t.Fatal(err)
	}
	got := msg.Response().List[0]
	// 末尾四字节与第二个浮点数的最后一字节重叠。
	if got.Desc != "封跌停板" || got.Value != "12.50/100.00" || got.V2 != 12.5 || got.V3 != 100 || got.V4 != 0x03020142 {
		t.Errorf("unexpected limit record: %+v", got)
	}
}

func TestGetUnusualTruncatedResponse(t *testing.T) {
	for _, data := range [][]byte{nil, {1}, {1, 0, 0}} {
		if err := NewGetUnusual(nil).ParseResponse(&RespHeader{}, data); err == nil {
			t.Errorf("expected truncated response error for %x", data)
		}
	}
}

func TestGetHistoryOrdersBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetHistoryOrders(&GetHistoryOrdersRequest{
		Date:   20240531,
		Market: 1,
		Code:   [6]byte{'6', '0', '0', '0', '0', '0'},
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_HISTORYORDERS {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(12.34)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(1234))
	buf.Write(encodePrice(7))
	buf.Write(encodePrice(100))

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if reply.Count != 1 || math.Abs(reply.PreClose-12.34) > 0.001 {
		t.Fatalf("unexpected reply: %+v", reply)
	}
	item := reply.List[0]
	if math.Abs(item.Price-12.34) > 0.001 || item.Unknown != 7 || item.Vol != 100 {
		t.Fatalf("unexpected history order: %+v", item)
	}
}

func TestGetTopBoardBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetTopBoard(&GetTopBoardRequest{
		Category: 6,
		Size:     1,
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_TOPBOARD {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint8(1)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 9; i++ {
		if err := binary.Write(buf, binary.LittleEndian, uint8(1)); err != nil {
			t.Fatal(err)
		}
		if _, err := buf.Write([]byte("600000")); err != nil {
			t.Fatal(err)
		}
		if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(12.34)); err != nil {
			t.Fatal(err)
		}
		if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(1.23)); err != nil {
			t.Fatal(err)
		}
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if reply.Size != 1 || len(reply.Increase) != 1 || len(reply.Turnover) != 1 {
		t.Fatalf("unexpected reply sizes: %+v", reply)
	}
	if reply.Increase[0].Code != "600000" || math.Abs(reply.Increase[0].Price-12.34) > 0.001 || math.Abs(reply.Increase[0].Value-1.23) > 0.001 {
		t.Fatalf("unexpected board item: %+v", reply.Increase[0])
	}
}

func TestGetIndexInfoBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetIndexInfo(&GetIndexInfoRequest{
		Market: 1,
		Code:   [6]byte{'0', '0', '0', '0', '0', '1'},
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_INDEXINFO {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint32(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint8(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("000001")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(7)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(1234))
	buf.Write(encodePrice(-10))
	buf.Write(encodePrice(5))
	buf.Write(encodePrice(20))
	buf.Write(encodePrice(-30))
	buf.Write(encodePrice(15_30_58_00 - 1234))
	buf.Write(encodePrice(15))
	buf.Write(encodePrice(10000))
	buf.Write(encodePrice(500))
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(123456.5)); err != nil {
		t.Fatal(err)
	}
	extras := []int{1, 2, 60, 3, 4, 5, 88, 99, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	for _, value := range extras {
		buf.Write(encodePrice(value))
	}
	buf.Write(encodePrice(1234))
	buf.Write(encodePrice(7))
	buf.Write(encodePrice(100))

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if reply.OrderCount != 1 || reply.Code != "000001" || reply.Active != 7 {
		t.Fatalf("unexpected reply: %+v", reply)
	}
	if reply.ServerTime != "15:30:58.000" {
		t.Fatalf("unexpected index time: %s", reply.ServerTime)
	}
	if math.Abs(reply.Close-12.34) > 0.001 || math.Abs(reply.PreClose-12.24) > 0.001 || math.Abs(reply.Diff-0.10) > 0.001 {
		t.Fatalf("unexpected price fields: %+v", reply)
	}
	if math.Abs(reply.Open-12.39) > 0.001 || math.Abs(reply.High-12.54) > 0.001 || math.Abs(reply.Low-12.04) > 0.001 {
		t.Fatalf("unexpected ohl fields: %+v", reply)
	}
	if reply.OpenAmount != 60 || reply.UpCount != 88 || reply.DownCount != 99 || len(reply.Orders) != 1 {
		t.Fatalf("unexpected counts/orders: %+v", reply)
	}
	if math.Abs(reply.Orders[0].Price-12.34) > 0.001 || reply.Orders[0].Unknown != 7 || reply.Orders[0].Vol != 100 {
		t.Fatalf("unexpected order: %+v", reply.Orders[0])
	}
}

func TestGetQuotesListBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetQuotesList(&GetQuotesListRequest{
		Category:    6,
		SortType:    6,
		Start:       1,
		Count:       2,
		SortReverse: 1,
		Filter:      4,
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_QUOTESLIST {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(5)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint8(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("600000")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(7)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(1234))
	buf.Write(encodePrice(-10))
	buf.Write(encodePrice(5))
	buf.Write(encodePrice(20))
	buf.Write(encodePrice(-30))
	buf.Write(encodePrice(9_30_00_01 - 1234))
	buf.Write(encodePrice(15))
	buf.Write(encodePrice(10000))
	buf.Write(encodePrice(500))
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(123456.5)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(300))
	buf.Write(encodePrice(400))
	buf.Write(encodePrice(50))
	buf.Write(encodePrice(60))
	buf.Write(encodePrice(-1))
	buf.Write(encodePrice(1))
	buf.Write(encodePrice(100))
	buf.Write(encodePrice(200))
	if err := binary.Write(buf, binary.LittleEndian, uint16(3)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, int16(25)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, int16(123)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(456.5)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, int16(78)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write(make([]byte, 10)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(4.5)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(5.5)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write(make([]byte, 24)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(9)); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if reply.Block != 5 || reply.Count != 1 {
		t.Fatalf("unexpected reply: %+v", reply)
	}
	item := reply.List[0]
	if item.ServerTime != "09:30:00.000" {
		t.Fatalf("unexpected list time: %s", item.ServerTime)
	}
	if item.Code != "600000" || math.Abs(item.Close-12.34) > 0.001 || math.Abs(item.PreClose-12.24) > 0.001 {
		t.Fatalf("unexpected item prices: %+v", item)
	}
	if math.Abs(item.RiseSpeed-0.25) > 0.001 || math.Abs(item.ShortTurnover-1.23) > 0.001 || math.Abs(item.OpeningRush-0.78) > 0.001 {
		t.Fatalf("unexpected item rates: %+v", item)
	}
	if math.Abs(item.Min2Amount-456.5) > 0.001 || math.Abs(item.VolRiseSpeed-4.5) > 0.001 || math.Abs(item.Depth-5.5) > 0.001 {
		t.Fatalf("unexpected float tails: %+v", item)
	}
}

func TestGetQuotesBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetQuotes(&GetQuotesRequest{
		Stocks: []Stock{{Market: 1, Code: "600000"}},
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_QUOTES {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	if binary.LittleEndian.Uint16(raw[12:14]) != 5 || binary.LittleEndian.Uint16(raw[20:22]) != 1 {
		t.Fatalf("unexpected request payload")
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint8(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("600000")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(7)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(1234))
	buf.Write(encodePrice(-10))
	buf.Write(encodePrice(5))
	buf.Write(encodePrice(20))
	buf.Write(encodePrice(-30))
	buf.Write(encodePrice(11_30_00_01 - 1234))
	buf.Write(encodePrice(15))
	buf.Write(encodePrice(10000))
	buf.Write(encodePrice(500))
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(123456.5)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(300))
	buf.Write(encodePrice(400))
	buf.Write(encodePrice(50))
	buf.Write(encodePrice(60))
	buf.Write(encodePrice(-1))
	buf.Write(encodePrice(1))
	buf.Write(encodePrice(100))
	buf.Write(encodePrice(200))
	if err := binary.Write(buf, binary.LittleEndian, uint16(3)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, int16(25)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, int16(123)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(456.5)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, int16(78)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write(make([]byte, 10)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(4.5)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(5.5)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write(make([]byte, 24)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(9)); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}
	if msg.Response().Count != 1 || msg.Response().List[0].Code != "600000" {
		t.Fatalf("unexpected reply: %+v", msg.Response())
	}
	if got := msg.Response().List[0].ServerTime; got != "11:30:00.000" {
		t.Fatalf("unexpected quote time: %s", got)
	}
}

func TestGetVolumeProfileBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetVolumeProfile(&GetVolumeProfileRequest{
		Market: 1,
		Code:   [6]byte{'6', '0', '0', '0', '0', '0'},
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_VOLUMEPROFILE {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(2)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint8(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("600000")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(7)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(1234))
	buf.Write(encodePrice(-10))
	buf.Write(encodePrice(5))
	buf.Write(encodePrice(20))
	buf.Write(encodePrice(-30))
	buf.Write(encodePrice(13_00_00_01 - 1234))
	buf.Write(encodePrice(15))
	buf.Write(encodePrice(10000))
	buf.Write(encodePrice(500))
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(123456.5)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(300))
	buf.Write(encodePrice(400))
	buf.Write(encodePrice(50))
	buf.Write(encodePrice(60))
	for i := 0; i < 3; i++ {
		buf.Write(encodePrice(i + 1))
		buf.Write(encodePrice(i + 2))
		buf.Write(encodePrice(100 + i))
		buf.Write(encodePrice(200 + i))
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(42)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(1234))
	buf.Write(encodePrice(100))
	buf.Write(encodePrice(40))
	buf.Write(encodePrice(60))
	buf.Write(encodePrice(2))
	buf.Write(encodePrice(50))
	buf.Write(encodePrice(20))
	buf.Write(encodePrice(30))

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}
	reply := msg.Response()
	if reply.Count != 2 || reply.Code != "600000" || len(reply.VolProfiles) != 2 {
		t.Fatalf("unexpected reply: %+v", reply)
	}
	if reply.ServerTime != "13:00:00.000" {
		t.Fatalf("unexpected profile time: %s", reply.ServerTime)
	}
	if math.Abs(reply.Close-12.34) > 0.001 || math.Abs(reply.VolProfiles[0].Price-12.34) > 0.001 || math.Abs(reply.VolProfiles[1].Price-12.36) > 0.001 {
		t.Fatalf("unexpected profile prices: %+v", reply)
	}
}

func TestGetVolumeProfileParseWrappedNegativeProfilePriceDelta(t *testing.T) {
	msg := NewGetVolumeProfile(&GetVolumeProfileRequest{
		Market: 0,
		Code:   [6]byte{'0', '0', '0', '0', '0', '1'},
	})

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(3)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint8(0)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("000001")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(1101))
	buf.Write(encodePrice(8))
	buf.Write(encodePrice(8))
	buf.Write(encodePrice(10))
	buf.Write(encodePrice(-2))
	buf.Write(encodePrice(15329800))
	buf.Write(encodePrice(-1101))
	buf.Write(encodePrice(722530))
	buf.Write(encodePrice(6940))
	if err := binary.Write(buf, binary.LittleEndian, math.Float32bits(372331008.0)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodePrice(436619))
	buf.Write(encodePrice(285911))
	buf.Write(encodePrice(0))
	buf.Write(encodePrice(29843))
	for i := 0; i < 3; i++ {
		buf.Write(encodePrice(-i))
		buf.Write(encodePrice(i + 1))
		buf.Write(encodePrice(1000 + i))
		buf.Write(encodePrice(2000 + i))
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(2710)); err != nil {
		t.Fatal(err)
	}
	buf.Write(encodeVolumeProfilePriceDelta(1109))
	buf.Write(encodePrice(24655))
	buf.Write(encodePrice(10957))
	buf.Write(encodePrice(10564))
	buf.Write(encodeVolumeProfilePriceDelta(-1))
	buf.Write(encodePrice(30183))
	buf.Write(encodePrice(16897))
	buf.Write(encodePrice(13286))
	buf.Write(encodeVolumeProfilePriceDelta(-5))
	buf.Write(encodePrice(87186))
	buf.Write(encodePrice(30489))
	buf.Write(encodePrice(56697))

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if len(reply.VolProfiles) != 3 {
		t.Fatalf("unexpected profile count: %+v", reply.VolProfiles)
	}
	if math.Abs(reply.VolProfiles[0].Price-11.09) > 0.001 {
		t.Fatalf("unexpected first profile price: %+v", reply.VolProfiles[0])
	}
	if math.Abs(reply.VolProfiles[1].Price-11.08) > 0.001 {
		t.Fatalf("unexpected second profile price: %+v", reply.VolProfiles[1])
	}
	if math.Abs(reply.VolProfiles[2].Price-11.03) > 0.001 {
		t.Fatalf("unexpected third profile price: %+v", reply.VolProfiles[2])
	}
}

func TestGetCompanyCategoryBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetCompanyCategory(&GetCompanyCategoryRequest{
		Market: 1,
		Code:   [6]byte{'6', '0', '0', '0', '0', '0'},
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_COMPANYCATEGORY {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	name := [64]byte{'F', '1', '0'}
	file := [80]byte{'t', 'e', 's', 't', '.', 't', 'x', 't'}
	if err := binary.Write(buf, binary.LittleEndian, name); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, file); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(12)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(34)); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}
	reply := msg.Response()
	if reply.Count != 1 || reply.Categories[0].Name != "F10" || reply.Categories[0].Filename != "test.txt" {
		t.Fatalf("unexpected reply: %+v", reply)
	}
}

func TestGetCompanyCategoryTrimsFixedStringGarbage(t *testing.T) {
	msg := NewGetCompanyCategory(nil)

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}

	// 每条记录固定 152 字节：前 64 字节分类名称、后 80 字节文件名；
	// 两段均在 NUL 之后写入垃圾字节，验证定长解码器按 NUL 截断并去除尾部填充。
	name := make([]byte, 64)
	copy(name, []byte{0xd7, 0xca, 0xbd, 0xf0, 0xb6, 0xaf, 0xcf, 0xf2})
	name[8] = 0x00
	copy(name[9:], []byte{0xff, 0xfe, '8'})

	file := make([]byte, 80)
	copy(file, []byte("000001.txt"))
	file[10] = 0x00
	copy(file[11:], []byte{0x80, 0x81, 'O', 0xa4})

	if _, err := buf.Write(name); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write(file); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(12)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(34)); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}

	reply := msg.Response()
	if got := reply.Categories[0].Name; got != "资金动向" {
		t.Fatalf("unexpected category name: %q", got)
	}
	if got := reply.Categories[0].Filename; got != "000001.txt" {
		t.Fatalf("unexpected category filename: %q", got)
	}
}

func TestGetCompanyContentBuildRequestAndParseResponse(t *testing.T) {
	req := GetCompanyContentRequest{
		Market: 1,
		Code:   [6]byte{'6', '0', '0', '0', '0', '0'},
		Start:  12,
		Length: 4,
	}
	copy(req.Filename[:], "test.txt")
	msg := NewGetCompanyContent(&req)

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_COMPANYCONTENT {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("600000")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(4)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("ABCD")); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}
	if msg.Response().Content != "ABCD" || msg.Response().Code != "600000" {
		t.Fatalf("unexpected reply: %+v", msg.Response())
	}
}

func TestGetFinanceInfoBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetFinanceInfo(&GetFinanceInfoRequest{
		Market: 1,
		Code:   [6]byte{'6', '0', '0', '0', '0', '0'},
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_FINANCEINFO {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint8(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("600000")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, float32(123.45)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(2)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(3)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(20240531)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(20100101)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		if err := binary.Write(buf, binary.LittleEndian, float32(i+1)); err != nil {
			t.Fatal(err)
		}
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}
	reply := msg.Response()
	if reply.Code != "600000" || reply.Province != 2 || reply.Industry != 3 || math.Abs(float64(reply.FloatShares-123.45)) > 0.001 {
		t.Fatalf("unexpected finance reply: %+v", reply)
	}
	if reply.TotalShares != 1 || reply.Reserved2 != 30 {
		t.Fatalf("unexpected float mapping: %+v", reply)
	}
}

func TestGetXDXRInfoBuildRequestAndParseResponse(t *testing.T) {
	msg := NewGetXDXRInfo(&GetXDXRInfoRequest{
		Market: 1,
		Code:   [6]byte{'6', '0', '0', '0', '0', '0'},
	})

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_XDXRINFO {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint8(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(0)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("600000")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint16(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint8(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("600000")); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint8(0)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint32(20240531)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, uint8(1)); err != nil {
		t.Fatal(err)
	}
	for _, value := range []float32{1.1, 2.2, 3.3, 4.4} {
		if err := binary.Write(buf, binary.LittleEndian, value); err != nil {
			t.Fatal(err)
		}
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}
	reply := msg.Response()
	if reply.Code != "600000" || reply.Count != 1 || reply.List[0].Name != "除权除息" {
		t.Fatalf("unexpected xdxr reply: %+v", reply)
	}
	if reply.List[0].Fenhong == nil || math.Abs(float64(*reply.List[0].Fenhong-1.1)) > 0.001 {
		t.Fatalf("unexpected xdxr data: %+v", reply.List[0])
	}
}

func TestGetFileMetaBuildRequestAndParseResponse(t *testing.T) {
	req := GetFileMetaRequest{}
	copy(req.Filename[:], "block.dat")
	msg := NewGetFileMeta(&req)

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_BLOCKINFOMETA {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint32(123)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, byte(1)); err != nil {
		t.Fatal(err)
	}
	hash := [32]byte{'h', 'a', 's', 'h'}
	if err := binary.Write(buf, binary.LittleEndian, hash); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buf, binary.LittleEndian, byte(2)); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}
	if msg.Response().Size != 123 || msg.Response().Unknown1 != 1 || msg.Response().Unknown2 != 2 {
		t.Fatalf("unexpected meta reply: %+v", msg.Response())
	}
}

func TestDownloadFileBuildRequestAndParseResponse(t *testing.T) {
	req := DownloadFileRequest{Start: 10, Size: 20}
	copy(req.Filename[:], "block.dat")
	msg := NewDownloadFile(&req)

	raw := mustBuildRequest(t, msg)
	header := readReqHeader(t, raw)
	if header.Method != KMSG_BLOCKINFO {
		t.Fatalf("unexpected method: %#x", header.Method)
	}

	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.LittleEndian, uint32(4)); err != nil {
		t.Fatal(err)
	}
	if _, err := buf.Write([]byte("DATA")); err != nil {
		t.Fatal(err)
	}

	if err := msg.ParseResponse(&RespHeader{}, buf.Bytes()); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}
	if msg.Response().Size != 4 || string(msg.Response().Data) != "DATA" {
		t.Fatalf("unexpected download reply: %+v", msg.Response())
	}
}

func TestBaseUnitUsesHundredForShenZhenIndexPrefix(t *testing.T) {
	cases := []struct {
		code string  // 证券代码
		want float64 // 报价基准单位：100 为百分位（两位小数），1000 为千分位（三位小数）
	}{
		{code: "000001", want: 100},
		{code: "600000", want: 100},
		{code: "300750", want: 100},
		{code: "688001", want: 100},
		{code: "399001", want: 100},
		{code: "399006", want: 100},
		{code: "510300", want: 1000},
	}
	for _, tc := range cases {
		if got := baseUnit(tc.code); got != tc.want {
			t.Fatalf("baseUnit(%q) = %v, want %v", tc.code, got, tc.want)
		}
	}
}

func TestParseYMDRejectsInvalidDates(t *testing.T) {
	valid, err := parseYMD(20240531)
	if err != nil {
		t.Fatalf("parseYMD(20240531) failed: %v", err)
	}
	if valid.Year() != 2024 || valid.Month() != 5 || valid.Day() != 31 {
		t.Fatalf("unexpected valid date: %v", valid)
	}

	for _, raw := range []uint32{0, 18991231, 21010101, 20240010, 20241301, 20240230, 20240431, 99999999} {
		got, err := parseYMD(raw)
		if err == nil {
			t.Fatalf("parseYMD(%d) = %v, nil; want error", raw, got)
		}
		if !got.IsZero() {
			t.Fatalf("parseYMD(%d) returned non-zero time on error: %v", raw, got)
		}
	}
}

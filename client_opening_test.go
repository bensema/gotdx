package gotdx

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
	"time"

	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

// 模拟 000001 的前收、09:31 原始分钟线及两日的 09:25 首笔，覆盖两种 K 线编码。
func openingTestClient(t *testing.T, late bool) *Client {
	t.Helper()
	regular, err := hex.DecodeString("0200bbb4840384bd0184bd0184bd0184bd0100409c4800546c4abeb43b029cbc0192bc019cbc0188bc0130aaa24a5314754c")
	if err != nil {
		t.Fatal(err)
	}
	offset, err := hex.DecodeString("0200bbb4840384bd0100000000409c4800546c4abeb43b02684a005430aaa24a5314754c")
	if err != nil {
		t.Fatal(err)
	}
	addr, stop := fakeMACServer(t, func(method uint16, payload []byte) []byte {
		switch method {
		case proto.KMSG_CMD1:
			return fakeHello1Body()
		case proto.KMSG_HEARTBEAT:
			data := make([]byte, 10)
			binary.LittleEndian.PutUint32(data[6:], 20261214)
			return data
		case proto.KMSG_SECURITYBARS:
			return regular
		case proto.KMSG_SECURITYBARS_OFFSET:
			return offset
		case proto.KMSG_TRANSACTIONDATA:
			trade := []byte{1, 0, 53, 2, 182, 18, 164, 130, 2, 1, 2, 0}
			if late {
				binary.LittleEndian.PutUint16(trade[2:], 572)
			}
			return trade
		case proto.KMSG_HISTORYTRANSACTIONDATA:
			if binary.LittleEndian.Uint32(payload) != 20261211 {
				return make([]byte, 6)
			}
			return []byte{1, 0, 0, 0, 0, 0, 53, 2, 186, 18, 135, 146, 1, 2, 0}
		case proto.KMSG_FINANCEINFO:
			return make([]byte, 256)
		}
		return nil
	})
	t.Cleanup(stop)
	c := New(WithTCPAddress(addr), WithTCPAddressPool(), WithPoolSize(1), WithTimeoutSec(2))
	if _, err := c.Connect(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Disconnect() })
	return c
}

func TestStockKLine930Split(t *testing.T) {
	c := openingTestClient(t, false)
	const cat = types.KLINE_TYPE_1MIN
	for _, method := range []string{"stock", "offset", "full"} {
		t.Run(method, func(t *testing.T) {
			var bars []proto.SecurityBar
			var err error
			switch method {
			case "stock":
				bars, err = c.StockKLine(cat, 0, "000001", 0, 1, 1, 0)
			case "offset":
				bars, err = c.StockKLineOffset(cat, 0, "000001", 0, 1, 1, 0)
			case "full":
				bars, err = c.StockFullKLine(cat, 0, "000001", 1, 0, func(bar proto.SecurityBar) bool { return bar.Minute == 31 })
			}
			if err != nil || len(bars) != 2 {
				t.Fatalf("bars=%+v err=%v", bars, err)
			}
			opening, next := bars[0], bars[1]
			if opening.Minute != 30 || opening.Close != 12.06 || opening.PreClose != 12.10 || opening.Vol != 1654800 || opening.Amount != 19956888 {
				t.Errorf("09:30 %+v", opening)
			}
			if next.Minute != 31 || next.PreClose != opening.Close || next.Close != 12.05 || next.RisePrice != next.GetRisePrice() || next.RiseRate != next.GetRiseRate() {
				t.Errorf("09:31 %+v", next)
			}
			if opening.Vol+next.Vol != 5330200 || opening.Amount+next.Amount != 64246092 {
				t.Errorf("split changed totals: %v shares, %v yuan", opening.Vol+next.Vol, opening.Amount+next.Amount)
			}
			reply := &proto.GetSecurityBarsReply{Count: 2, List: bars}
			c.StockKLine930(cat, 0, "000001", reply)
			if reply.Count != 2 || len(reply.List) != 2 || reply.List[0] != opening || reply.List[1] != next {
				t.Errorf("second pass changed results: %+v", reply)
			}
		})
	}
}

func TestStockKLine930History(t *testing.T) {
	c := openingTestClient(t, false)
	ref := proto.SecurityBar{DateTime: time.Date(2026, 12, 11, 9, 31, 0, 0, time.Local), Open: 12.10, Low: 12.08, High: 12.12, Close: 12.08, PreClose: 12.09, Vol: 3918000, Amount: 47423908}
	reply := &proto.GetSecurityBarsReply{Count: 1, List: []proto.SecurityBar{ref}}
	c.StockKLine930(types.KLINE_TYPE_EXHQ_1MIN, 0, "000001", reply)
	if reply.Count != 2 || len(reply.List) != 2 || reply.List[0].Vol != 935100 || reply.List[0].Close != 12.10 || reply.List[1].Vol != 2982900 || reply.List[1].Amount+reply.List[0].Amount != ref.Amount {
		t.Fatalf("history: %+v", reply)
	}
}

func TestStockKLine930NoOpeningTrade(t *testing.T) {
	c := openingTestClient(t, true)
	bars, err := c.StockKLine(types.KLINE_TYPE_1MIN, 0, "000001", 0, 1, 1, 0)
	if err != nil || len(bars) != 1 || bars[0].Minute != 31 || bars[0].Vol != 5330200 {
		t.Fatalf("late first trade bars=%+v err=%v", bars, err)
	}
}

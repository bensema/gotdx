package proto_test

import (
	"os"
	"testing"
	"time"

	"github.com/bensema/gotdx"
	"github.com/bensema/gotdx/types"
)

// 按同一主站请求对照通用 K 线与指数 K 线，避免盘中跨请求恰逢新一根时比较最新时间。
func TestIndexClockIntegration(t *testing.T) {
	if os.Getenv("GOTDX_INTEGRATION") != "1" {
		t.Skip("requires GOTDX_INTEGRATION=1")
	}
	client := gotdx.New(gotdx.WithPoolSize(1))
	defer client.Disconnect()
	if _, err := client.Connect(); err != nil {
		t.Fatal(err)
	}
	for _, sym := range []struct {
		market uint8
		code   string
	}{{1, "999999"}, {0, "399001"}} {
		for _, p := range []uint16{types.KLINE_TYPE_1MIN, types.KLINE_TYPE_SECONDS, types.KLINE_TYPE_DAILY} {
			count := uint16(10)
			if p == types.KLINE_TYPE_1MIN {
				count = 240
			}
			generic, err := client.GetKLine(p, sym.market, sym.code, 0, count, 1, 0)
			if err != nil {
				t.Fatal(err)
			}
			idx, err := client.GetIndexBars(p, sym.market, sym.code, 0, count)
			if err != nil {
				t.Fatal(err)
			}
			if len(generic.List) == 0 || len(idx.List) == 0 {
				t.Fatalf("%s period %d empty", sym.code, p)
			}
			ref := make(map[time.Time]bool)
			for _, bar := range idx.List {
				if bar.DateTime.Year() < 1992 || bar.DateTime.Year() > time.Now().Year()+1 || bar.DateTime.Hour() != bar.Hour || bar.DateTime.Minute() != bar.Minute {
					t.Fatalf("%s index time %+v", sym.code, bar)
				}
				ref[bar.DateTime] = true
			}
			matched := 0
			for i, bar := range generic.List {
				if ref[bar.DateTime] {
					matched++
				}
				if bar.DateTime.Year() < 1992 || bar.DateTime.Year() > time.Now().Year()+1 || i > 0 && !bar.DateTime.After(generic.List[i-1].DateTime) {
					t.Fatalf("%s period %d disorder at %d: %+v", sym.code, p, i, bar)
				}
			}
			if matched == 0 || matched < len(generic.List)-1 || matched < len(idx.List)-1 {
				t.Fatalf("%s period %d only %d timestamps match (generic=%d index=%d)", sym.code, p, matched, len(generic.List), len(idx.List))
			}
			t.Logf("%s period %d %s - %s, %d/%d times match", sym.code, p, generic.List[0].DateTime, generic.List[len(generic.List)-1].DateTime, matched, len(generic.List))
		}
	}
}

package gotdx

import (
	"encoding/binary"
	"testing"

	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

func TestMACDownloadFullFileSegments(t *testing.T) {
	const chunk = types.DefaultDownloadSize
	addr, stop := fakeMACServer(t, func(method uint16, payload []byte) []byte {
		if method != proto.KMSG_MACFILEDOWNLOAD {
			return nil
		}
		index := binary.LittleEndian.Uint32(payload)
		offset := binary.LittleEndian.Uint32(payload[4:])
		if offset >= chunk*2+1 {
			return make([]byte, 8)
		}
		size := min(uint32(chunk), chunk*2+1-offset)
		data := make([]byte, 8+size)
		binary.LittleEndian.PutUint32(data, index)
		binary.LittleEndian.PutUint32(data[4:], size)
		data[8] = byte(index)
		return data
	})
	defer stop()
	c := newMACHeartbeatTestClient(t, addr)
	for _, start := range []uint32{0, 4} {
		data, err := c.MACDownloadFullFile("StockInfo.dat", start, 2*chunk+1)
		if err != nil || len(data) != 2*chunk+1 {
			t.Fatalf("len=%d error=%v", len(data), err)
		}
		for i := 0; i < 3; i++ {
			if got, want := data[i*chunk], byte(max(start, 1))+byte(i); got != want {
				t.Errorf("segment %d got index %d, want %d", i, got, want)
			}
		}
	}
}

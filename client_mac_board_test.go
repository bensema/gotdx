package gotdx

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/bensema/gotdx/proto"
)

func TestMACBoardFilterAcrossPages(t *testing.T) {
	requests := make(chan []byte, 8)
	addr, stop := fakeMACServer(t, func(method uint16, payload []byte) []byte {
		if method != proto.KMSG_MACBOARDMEMBERS || len(payload) != 43 {
			return nil
		}
		requests <- payload
		size := int(binary.LittleEndian.Uint16(payload[19:21]))
		rowSize := 68
		if payload[23] != 0 {
			rowSize = 196
		}
		body := make([]byte, 26+size*rowSize)
		copy(body[:16], payload[23:39])
		binary.LittleEndian.PutUint32(body[20:24], 100)
		binary.LittleEndian.PutUint16(body[24:26], uint16(size))
		return body
	})
	defer stop()
	client := newMACHeartbeatTestClient(t, addr)
	filters := []MACFilterType{MACFilterST, MACFilterBJ, MACFilterST}
	members, err := client.MACBoardMembersWithFilter("880761", 81, uint16(MACSortChange10DPct), 2, filters...)
	if err != nil || len(members) != 81 {
		t.Fatalf("members=%d err=%v", len(members), err)
	}
	quotes, err := client.MACBoardMembersQuotesWithFilter("880761", 81, uint16(MACSortChange10DPct), 2, filters...)
	if err != nil || len(quotes) != 81 {
		t.Fatalf("quotes=%d err=%v", len(quotes), err)
	}
	if len(requests) != 4 {
		t.Fatalf("got %d requests, want 4", len(requests))
	}
	for i := range 4 {
		body := <-requests
		start, size := uint32(0), uint16(80)
		if i%2 == 1 {
			start, size = 80, 1
		}
		var fields [20]byte
		if i >= 2 {
			fields = DefaultMACBoardMembersQuotesFieldBitmap()
		}
		if binary.LittleEndian.Uint16(body[13:15]) != 0xd2 || binary.LittleEndian.Uint32(body[15:19]) != start ||
			binary.LittleEndian.Uint16(body[19:21]) != size || body[21] != 2 || body[22] != 0 ||
			!bytes.Equal(body[23:39], fields[:16]) || !bytes.Equal(body[39:], []byte{0, 0x24, 0, 1}) {
			t.Errorf("request %d = %x", i, body)
		}
	}
}

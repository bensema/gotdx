package proto

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

// GetUnusual 表示一次获取主力监控事件明细协议的完整流程对象。
//
// 监控事件覆盖盘中异动、大单、涨跌停等类型。零值不可直接使用，必须通过
// NewGetUnusual 构造；对象绑定单次查询流程，不支持多协程并发复用。
type GetUnusual struct {
	reqHeader  *ReqHeader
	respHeader *RespHeader
	request    *GetUnusualRequest
	reply      *GetUnusualReply
}

// GetUnusualRequest 是 GetUnusual 异动监控列表查询使用的请求参数。
type GetUnusualRequest struct {
	Market uint16 // 市场代码，`uint16`。
	Start  uint32 // 起始偏移，`uint32`。
	Count  uint32 // 请求条数，`uint32`；为 0 时默认拉取 600 条。
}

// GetUnusualReply 是 GetUnusual 异动监控列表查询解析完成后的响应数据。
type GetUnusualReply struct {
	Count uint16        // 返回条数，`uint16`。
	List  []UnusualData // 异动事件明细列表，长度与 `Count` 一致。
}

// UnusualData 表示一条主力监控异动事件，包含证券、时间、类型与展示描述。
type UnusualData struct {
	Index       uint16  // 事件序号，2 字节`uint16`。
	Market      uint16  // 市场代码，2 字节`uint16`。
	Code        string  // 6 字节定长证券代码，按 `GBK` 还原。
	Time        string  // 异动时间，格式为时:分:秒，由小时与打包的分秒拆分。
	Desc        string  // 异动描述中文文字，按事件类型映射得到。
	Value       string  // 异动展示数值文字，按事件类型格式化得到。
	UnusualType uint8   // 异动类型原始编码，1 字节无符号整数。
	V1          uint8   // 方向或子类型标志。
	V2          float64 // 异动负载中的第一个单精度浮点数。
	V3          float64 // 异动负载中的第二个单精度浮点数。
	V4          uint32  // 异动负载末尾的无符号整数。
	Flag        uint8   // 负载之后的标志字节。
}

// NewGetUnusual 构造主力监控异动查询对象。
//
// 参数 `req` 指定市场 `Market`、起始偏移 `Start` 与请求条数 `Count`；`Count` 为 0
// 时默认拉取 600 条；`req` 为 `nil` 时使用空请求参数。返回的对象可直接调用
// `BuildRequest` 与 `ParseResponse`。
func NewGetUnusual(req *GetUnusualRequest) *GetUnusual {
	obj := new(GetUnusual)
	obj.reqHeader = new(ReqHeader)
	obj.respHeader = new(RespHeader)
	obj.request = new(GetUnusualRequest)
	obj.reply = new(GetUnusualReply)

	obj.reqHeader.Zip = 0x0c
	obj.reqHeader.SeqID = seqID()
	obj.reqHeader.PacketType = 0x00
	obj.reqHeader.Method = KMSG_UNUSUAL
	if req != nil {
		obj.applyRequest(req)
	}
	return obj
}

func (obj *GetUnusual) applyRequest(req *GetUnusualRequest) {
	// 未指定条数时默认拉取 600 条监控事件。
	if req.Count == 0 {
		req.Count = 600
	}
	obj.request = req
}

// BuildRequest 将请求头与请求参数编码为完整协议报文。
//
// 返回的字节切片可直接写入连接；`PkgLen1` 与 `PkgLen2` 双写为同一负载长度，
// 缓冲区写入失败时返回错误。
func (obj *GetUnusual) BuildRequest() ([]byte, error) {
	// 包头长度双写为 0x0c，请求参数由整体写出。
	obj.reqHeader.PkgLen1 = 0x0c
	obj.reqHeader.PkgLen2 = 0x0c

	buf := new(bytes.Buffer)
	err := binary.Write(buf, binary.LittleEndian, obj.reqHeader)
	err = binary.Write(buf, binary.LittleEndian, obj.request)
	return buf.Bytes(), err
}

// ParseResponse 按固定条目长度解析服务端返回的异动事件报文并填充响应对象。
//
// 参数 `header` 为服务端响应头，`data` 为响应负载字节；记录越界时返回
// `io.ErrUnexpectedEOF`。
func (obj *GetUnusual) ParseResponse(header *RespHeader, data []byte) error {
	obj.respHeader = header

	// 头部 2 字节：事件条数。
	if len(data) < 2 {
		return io.ErrUnexpectedEOF
	}
	obj.reply.Count = binary.LittleEndian.Uint16(data[:2])

	for i := uint16(0); i < obj.reply.Count; i++ {
		// 第 i 条记录起始位置：跳过头部 2 字节后每条定长 32 字节。
		base := int(i)*32 + 2
		if base+32 > len(data) {
			return io.ErrUnexpectedEOF
		}

		obj.reply.List = append(obj.reply.List, decodeUnusualRecord(data[base:base+32]))
	}

	return nil
}

// Response 返回已解析完成的异动监控响应数据；未调用 `ParseResponse` 时返回空响应对象。
func (obj *GetUnusual) Response() *GetUnusualReply {
	return obj.reply
}

// decodeUnusualRecord 解码主站和 MAC 共用的 32 字节异动记录，调用方已检查长度。
func decodeUnusualRecord(record []byte) UnusualData {
	minuteSec := binary.LittleEndian.Uint16(record[30:32])
	item := UnusualData{
		Index:       binary.LittleEndian.Uint16(record[11:13]),
		Market:      binary.LittleEndian.Uint16(record[:2]),
		Code:        Utf8ToGbk(record[2:8]),
		Time:        formatMarketHMS(int(record[29]), int(minuteSec/100), int(minuteSec%100)),
		UnusualType: record[9],
		V1:          record[15],
		V4:          binary.LittleEndian.Uint32(record[24:28]),
		Flag:        record[28],
	}
	// 涨跌停记录多一个子类型字节，其两个浮点数各后移一字节。V4 仍取负载末四字节。
	offset := 16
	if item.UnusualType == 0x14 {
		offset++
	}
	item.V2 = float64(math.Float32frombits(binary.LittleEndian.Uint32(record[offset : offset+4])))
	item.V3 = float64(math.Float32frombits(binary.LittleEndian.Uint32(record[offset+4 : offset+8])))
	item.Desc, item.Value = item.formatUnusual(record[16])
	return item
}

// formatUnusual 返回中文描述与展示数值，subType 仅用于涨跌停事件。
func (item *UnusualData) formatUnusual(subType byte) (string, string) {
	v1, v2, v3 := item.V1, item.V2, item.V3
	switch item.UnusualType {
	case 0x03:
		if v1 == 0x00 {
			return "主力买入", fmt.Sprintf("%.2f/%.2f", v2, v3)
		}
		return "主力卖出", fmt.Sprintf("%.2f/%.2f", v2, v3)
	case 0x04:
		return "加速拉升", fmt.Sprintf("%.2f%%", v2*100)
	case 0x05:
		return "加速下跌", ""
	case 0x06:
		return "低位反弹", fmt.Sprintf("%.2f%%", v2*100)
	case 0x07:
		return "高位回落", fmt.Sprintf("%.2f%%", v2*100)
	case 0x08:
		return "撑杆跳高", fmt.Sprintf("%.2f%%", v2*100)
	case 0x09:
		return "平台跳水", fmt.Sprintf("%.2f%%", v2*100)
	case 0x0a:
		if v2 < 0 {
			return "单笔冲跌", fmt.Sprintf("%.2f%%", v2*100)
		}
		return "单笔冲涨", fmt.Sprintf("%.2f%%", v2*100)
	case 0x0b:
		if v3 == 0 {
			return "区间放量平", fmt.Sprintf("%.1f倍", v2)
		}
		if v3 < 0 {
			return "区间放量跌", fmt.Sprintf("%.1f倍%.2f%%", v2, v3*100)
		}
		return "区间放量涨", fmt.Sprintf("%.1f倍%.2f%%", v2, v3*100)
	case 0x0c:
		return "区间缩量", ""
	case 0x10:
		return "大单托盘", fmt.Sprintf("%.2f/%.2f", float64(item.V4), v3)
	case 0x11:
		return "大单压盘", fmt.Sprintf("%.2f/%.2f", v2, v3)
	case 0x12:
		return "大单锁盘", ""
	case 0x13:
		return "竞价试买", fmt.Sprintf("%.2f/%.2f", v2, v3)
	case 0x14:
		// 首字节非零表示下跌方向，决定文案中涨与跌的措辞。
		direction := "涨"
		if v1 != 0x00 {
			direction = "跌"
		}
		desc := ""
		switch subType {
		case 0x01:
			desc = "逼近" + direction + "停"
		case 0x02:
			desc = "封" + direction + "停板"
		case 0x04:
			desc = "封" + direction + "大减"
		case 0x05:
			desc = "打开" + direction + "停"
		}
		return desc, fmt.Sprintf("%.2f/%.2f", v2, v3)
	case 0x15:
		desc := "尾盘打压"
		switch v1 {
		case 0x00:
			desc = "尾盘??"
		case 0x01:
			desc = "尾盘对倒"
		case 0x02:
			desc = "尾盘拉升"
		}
		return desc, fmt.Sprintf("%.2f%%/%.2f", v2*100, v3)
	case 0x16:
		if v2 < 0 {
			return "盘中弱势", fmt.Sprintf("%.2f%%", v2*100)
		}
		return "盘中强势", fmt.Sprintf("%.2f%%", v2*100)
	case 0x1d:
		return "急速拉升", fmt.Sprintf("%.2f%%", v2*100)
	case 0x1e:
		return "急速下跌", fmt.Sprintf("%.2f%%", v2*100)
	default:
		return "", ""
	}
}

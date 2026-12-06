package notify

import (
	"fmt"
	"strconv"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	larkMethodControl int32 = 0
	larkMethodData    int32 = 1

	larkPartialTTL = 60 * time.Second
)

// larkHeader is pbbp2.Header (key=1, value=2).
type larkHeader struct {
	Key   string
	Value string
}

// larkFrame is pbbp2.Frame used over the Feishu WebSocket long connection.
// Field numbers match larksuite/oapi-sdk-go ws/pbbp2.proto.
type larkFrame struct {
	SeqID           uint64
	LogID           uint64
	Service         int32
	Method          int32
	Headers         []larkHeader
	PayloadEncoding string
	PayloadType     string
	Payload         []byte
	LogIDNew        string
}

func (f *larkFrame) header(key string) string {
	for _, h := range f.Headers {
		if h.Key == key {
			return h.Value
		}
	}
	return ""
}

func (f *larkFrame) setHeader(key, value string) {
	for i := range f.Headers {
		if f.Headers[i].Key == key {
			f.Headers[i].Value = value
			return
		}
	}
	f.Headers = append(f.Headers, larkHeader{Key: key, Value: value})
}

func (f *larkFrame) cloneHeaders() []larkHeader {
	out := make([]larkHeader, len(f.Headers))
	copy(out, f.Headers)
	return out
}

func (f *larkFrame) marshal() []byte {
	// Fields 1-4 are required in pbbp2.proto (proto2), so always emit them.
	var b []byte
	b = protowire.AppendTag(b, 1, protowire.VarintType)
	b = protowire.AppendVarint(b, f.SeqID)
	b = protowire.AppendTag(b, 2, protowire.VarintType)
	b = protowire.AppendVarint(b, f.LogID)
	b = protowire.AppendTag(b, 3, protowire.VarintType)
	b = protowire.AppendVarint(b, uint64(int64(f.Service)))
	b = protowire.AppendTag(b, 4, protowire.VarintType)
	b = protowire.AppendVarint(b, uint64(int64(f.Method)))
	for _, h := range f.Headers {
		var hb []byte
		hb = protowire.AppendTag(hb, 1, protowire.BytesType)
		hb = protowire.AppendString(hb, h.Key)
		hb = protowire.AppendTag(hb, 2, protowire.BytesType)
		hb = protowire.AppendString(hb, h.Value)
		b = protowire.AppendTag(b, 5, protowire.BytesType)
		b = protowire.AppendBytes(b, hb)
	}
	if f.PayloadEncoding != "" {
		b = protowire.AppendTag(b, 6, protowire.BytesType)
		b = protowire.AppendString(b, f.PayloadEncoding)
	}
	if f.PayloadType != "" {
		b = protowire.AppendTag(b, 7, protowire.BytesType)
		b = protowire.AppendString(b, f.PayloadType)
	}
	if len(f.Payload) > 0 {
		b = protowire.AppendTag(b, 8, protowire.BytesType)
		b = protowire.AppendBytes(b, f.Payload)
	}
	if f.LogIDNew != "" {
		b = protowire.AppendTag(b, 9, protowire.BytesType)
		b = protowire.AppendString(b, f.LogIDNew)
	}
	return b
}

func unmarshalLarkFrame(b []byte) (larkFrame, error) {
	var f larkFrame
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return f, fmt.Errorf("pbbp2 tag: %w", protowire.ParseError(n))
		}
		b = b[n:]

		var vn int
		switch {
		case num == 1 && typ == protowire.VarintType:
			f.SeqID, vn = protowire.ConsumeVarint(b)
		case num == 2 && typ == protowire.VarintType:
			f.LogID, vn = protowire.ConsumeVarint(b)
		case num == 3 && typ == protowire.VarintType:
			var v uint64
			v, vn = protowire.ConsumeVarint(b)
			f.Service = int32(v)
		case num == 4 && typ == protowire.VarintType:
			var v uint64
			v, vn = protowire.ConsumeVarint(b)
			f.Method = int32(v)
		case num == 5 && typ == protowire.BytesType:
			var raw []byte
			raw, vn = protowire.ConsumeBytes(b)
			if vn >= 0 {
				h, err := unmarshalLarkHeader(raw)
				if err != nil {
					return f, err
				}
				f.Headers = append(f.Headers, h)
			}
		case num == 6 && typ == protowire.BytesType:
			f.PayloadEncoding, vn = protowire.ConsumeString(b)
		case num == 7 && typ == protowire.BytesType:
			f.PayloadType, vn = protowire.ConsumeString(b)
		case num == 8 && typ == protowire.BytesType:
			var raw []byte
			raw, vn = protowire.ConsumeBytes(b)
			if vn >= 0 {
				f.Payload = append([]byte(nil), raw...)
			}
		case num == 9 && typ == protowire.BytesType:
			f.LogIDNew, vn = protowire.ConsumeString(b)
		default:
			vn = protowire.ConsumeFieldValue(num, typ, b)
		}
		if vn < 0 {
			return f, fmt.Errorf("pbbp2 field %d: %w", num, protowire.ParseError(vn))
		}
		b = b[vn:]
	}
	return f, nil
}

func unmarshalLarkHeader(b []byte) (larkHeader, error) {
	var h larkHeader
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return h, fmt.Errorf("pbbp2 header tag: %w", protowire.ParseError(n))
		}
		b = b[n:]

		var vn int
		switch {
		case num == 1 && typ == protowire.BytesType:
			h.Key, vn = protowire.ConsumeString(b)
		case num == 2 && typ == protowire.BytesType:
			h.Value, vn = protowire.ConsumeString(b)
		default:
			vn = protowire.ConsumeFieldValue(num, typ, b)
		}
		if vn < 0 {
			return h, fmt.Errorf("pbbp2 header field %d: %w", num, protowire.ParseError(vn))
		}
		b = b[vn:]
	}
	return h, nil
}

// larkAssembler reassembles multi-part Feishu WS data frames by message_id,
// sum, and seq headers. It is owned by a single connection's read loop.
type larkAssembler struct {
	parts map[string]*larkPartial
}

type larkPartial struct {
	chunks  [][]byte
	got     int
	created time.Time
}

func (a *larkAssembler) push(f *larkFrame, now time.Time) ([]byte, bool) {
	sum, err := strconv.Atoi(f.header("sum"))
	if err != nil || sum <= 1 {
		return f.Payload, true
	}
	seq, err := strconv.Atoi(f.header("seq"))
	if err != nil || seq < 0 || seq >= sum {
		return nil, false
	}
	msgID := f.header("message_id")
	if msgID == "" {
		return nil, false
	}
	if a.parts == nil {
		a.parts = make(map[string]*larkPartial)
	}
	for id, p := range a.parts {
		if now.Sub(p.created) > larkPartialTTL {
			delete(a.parts, id)
		}
	}
	p := a.parts[msgID]
	if p == nil || len(p.chunks) != sum {
		p = &larkPartial{chunks: make([][]byte, sum), created: now}
		a.parts[msgID] = p
	}
	if p.chunks[seq] == nil {
		p.got++
	}
	p.chunks[seq] = append([]byte(nil), f.Payload...)
	if p.got < sum {
		return nil, false
	}
	delete(a.parts, msgID)
	var size int
	for _, c := range p.chunks {
		size += len(c)
	}
	out := make([]byte, 0, size)
	for _, c := range p.chunks {
		out = append(out, c...)
	}
	return out, true
}

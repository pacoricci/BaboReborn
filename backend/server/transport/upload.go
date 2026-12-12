package transport

import (
	"encoding/binary"
	"errors"
	"math"
	"unicode/utf8"

	"baboreborn/backend/server/match"
	"baboreborn/backend/server/replication"
)

const (
	uploadInput   = 1
	uploadReceipt = 2
)

var errInvalidUpload = errors.New("invalid binary player message")

// Mirror frontend/src/network/upload.ts. This only decodes framing. The room
// still validates every generation, receipt and command exactly as for JSON.
func decodeUpload(data []byte) (Message, error) {
	r := uploadReader{data: data}
	msg := Message{Version: r.integer()}
	kind, generation := r.integer(), r.integer()
	switch kind {
	case uploadInput:
		count := r.integer()
		if r.invalid || count < 1 || count > match.MaxInputBatch {
			return Message{}, errInvalidUpload
		}
		msg.Type, msg.Generation = "input", generation
		msg.Inputs = make([]match.Command, count)
		for i := range msg.Inputs {
			c := &msg.Inputs[i]
			c.Seq, c.Life, c.Pickup = r.integer(), r.integer(), r.integer()
			flags := r.integer()
			if flags > 31 {
				return Message{}, errInvalidUpload
			}
			c.Fire, c.Secondary = flags&1 != 0, flags&2 != 0
			c.Grenade, c.Molotov = flags&4 != 0, flags&8 != 0
			c.X, c.Y = r.axis(), r.axis()
			c.Aim.X, c.Aim.Y = r.double(), r.double()
			if flags&16 != 0 {
				c.View = &match.ShotView{
					Round: r.integer(), From: r.integer(), To: r.integer(),
					Latest: r.integer(), Alpha: r.double(),
				}
			}
		}
	case uploadReceipt:
		msg.Type = "receipt"
		msg.Receipt = &replication.Receipt{
			Generation: generation, Sequence: r.integer(), EventThrough: r.integer(),
		}
		if size := r.integer(); size == 0 || size != len(r.data) || !utf8.Valid(r.data) {
			return Message{}, errInvalidUpload
		}
		msg.Receipt.Connection = string(r.data)
		r.data = nil
	default:
		return Message{}, errInvalidUpload
	}
	if r.invalid || len(r.data) != 0 {
		return Message{}, errInvalidUpload
	}
	return msg, nil
}

// Keep errors sticky so a truncated field cannot become a valid zero.
type uploadReader struct {
	data    []byte
	invalid bool
}

func (r *uploadReader) integer() int {
	value, n := binary.Uvarint(r.data)
	if n <= 0 || value > 1<<53-1 || value > math.MaxInt || n > 1 && r.data[n-1] == 0 {
		r.invalid = true
		return 0
	}
	r.data = r.data[n:]
	return int(value)
}

func (r *uploadReader) double() float64 {
	if len(r.data) < 8 {
		r.invalid = true
		return 0
	}
	value := math.Float64frombits(binary.LittleEndian.Uint64(r.data))
	r.data = r.data[8:]
	if math.IsNaN(value) || math.IsInf(value, 0) {
		r.invalid = true
	}
	return value
}

func (r *uploadReader) axis() float64 {
	switch code := r.integer(); code {
	case 0, 1, 2:
		return float64(code - 1)
	case 3:
		return r.double()
	default:
		r.invalid = true
		return 0
	}
}

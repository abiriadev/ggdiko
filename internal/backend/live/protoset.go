package live

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"

	"github.com/diamondburned/arikawa/v3/api"
	"github.com/diamondburned/arikawa/v3/utils/httputil"
)

// Discord keeps the newer settings of an account in Protocol Buffers, as
// one message of parts, each a message too. A client that changes a field
// sends the whole part it is in, which takes the place of the one before:
// so what this client does not know of must come back as it was. This reads
// and changes single fields, and leaves the bytes of the others alone.

// The sets of settings: what the client is set to, and what was used most
// and kept as a favorite.
const (
	protoPreloaded = 1
	protoFrecency  = 2
)

// protoField is a field of a message: its number, the bytes it is written
// in, and its value, which is a number or some bytes.
type protoField struct {
	num   int
	wire  []byte
	value uint64
	data  []byte
}

// protoFields reads the fields of a message in their order.
func protoFields(msg []byte) ([]protoField, error) {
	var out []protoField
	for len(msg) > 0 {
		key, n := binary.Uvarint(msg)
		if n <= 0 || key>>3 == 0 || key>>3 > 1<<29 {
			return nil, errors.New("settings: not a message")
		}
		f, end := protoField{num: int(key >> 3)}, n
		switch key & 7 {
		case 0:
			v, n := binary.Uvarint(msg[end:])
			if n <= 0 {
				return nil, errors.New("settings: a number is cut short")
			}
			f.value, end = v, end+n
		case 1, 5:
			size := 8
			if key&7 == 5 {
				size = 4
			}
			if len(msg) < end+size {
				return nil, errors.New("settings: a field is cut short")
			}
			f.data, end = msg[end:end+size], end+size
		case 2:
			size, n := binary.Uvarint(msg[end:])
			if n <= 0 || size > uint64(len(msg)-end-n) {
				return nil, errors.New("settings: a field is cut short")
			}
			end += n
			f.data, end = msg[end:end+int(size)], end+int(size)
		default:
			return nil, fmt.Errorf("settings: a field of kind %d", key&7)
		}
		f.wire, msg = msg[:end], msg[end:]
		out = append(out, f)
	}
	return out, nil
}

// protoPart is the message in a field of another, or nil. A field written
// more than once counts as its last.
func protoPart(msg []byte, num int) []byte {
	fields, err := protoFields(msg)
	if err != nil {
		return nil
	}
	for _, f := range slices.Backward(fields) {
		if f.num == num {
			return f.data
		}
	}
	return nil
}

// protoNumber is the number in a field, and whether it is there at all.
func protoNumber(msg []byte, num int) (uint64, bool) {
	fields, err := protoFields(msg)
	if err != nil {
		return 0, false
	}
	for _, f := range slices.Backward(fields) {
		if f.num == num {
			return f.value, true
		}
	}
	return 0, false
}

// protoBool is the value of a field that holds a yes or a no in a message
// of its own, which is how Discord tells a no from nothing said; unsaid is
// what the latter means.
func protoBool(msg []byte, num int, unsaid bool) bool {
	fields, err := protoFields(msg)
	if err != nil {
		return unsaid
	}
	for _, f := range slices.Backward(fields) {
		if f.num == num {
			v, _ := protoNumber(f.data, 1)
			return v != 0
		}
	}
	return unsaid
}

// numberField and dataField write a field.
func numberField(num int, v uint64) []byte {
	return binary.AppendUvarint(binary.AppendUvarint(nil, uint64(num)<<3), v)
}

func dataField(num int, data []byte) []byte {
	out := binary.AppendUvarint(nil, uint64(num)<<3|2)
	return append(binary.AppendUvarint(out, uint64(len(data))), data...)
}

// boolField writes a yes or a no in a message of its own.
func boolField(num int, v bool) []byte {
	if v {
		return dataField(num, numberField(1, 1))
	}
	return dataField(num, nil)
}

// withField is a message with a field written anew, in its place among the
// others, or taken out if wire is nil.
func withField(msg []byte, num int, wire []byte) ([]byte, error) {
	fields, err := protoFields(msg)
	if err != nil {
		return nil, err
	}
	var out []byte
	put := false
	for _, f := range fields {
		if f.num >= num && !put {
			out, put = append(out, wire...), true
		}
		if f.num != num {
			out = append(out, f.wire...)
		}
	}
	if !put {
		out = append(out, wire...)
	}
	return out, nil
}

// protoSettings asks for one of the sets.
func (s *Session) protoSettings(ctx context.Context, set int) ([]byte, error) {
	var got struct {
		Settings string `json:"settings"`
	}
	if err := s.state.Client.WithContext(ctx).RequestJSON(&got, "GET", protoPath(set)); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(got.Settings)
}

func protoPath(set int) string { return fmt.Sprintf("%s/settings-proto/%d", api.EndpointMe, set) }

// changeProto changes parts of a set: each of change is given a part as it
// is now and returns what it is to be.
func (s *Session) changeProto(ctx context.Context, set int, change map[int]func(part []byte) ([]byte, error)) error {
	if len(change) == 0 {
		return nil
	}
	// What is between the reading and the writing would be undone.
	s.saving.Lock()
	defer s.saving.Unlock()
	now, err := s.protoSettings(ctx, set)
	if err != nil {
		return err
	}
	var out []byte
	nums := make([]int, 0, len(change))
	for num := range change {
		nums = append(nums, num)
	}
	slices.Sort(nums)
	for _, num := range nums {
		part, err := change[num](protoPart(now, num))
		if err != nil {
			return err
		}
		out = append(out, dataField(num, part)...)
	}
	return s.state.Client.WithContext(ctx).FastRequest("PATCH", protoPath(set),
		httputil.WithJSONBody(map[string]string{"settings": base64.StdEncoding.EncodeToString(out)}))
}

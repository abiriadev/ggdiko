package voice

import (
	"encoding/binary"
	"slices"

	daveframe "github.com/thomas-vilte/dave-go/frame"
)

// H.264 as a call carries it: a picture is a row of units, each after a
// start code. DAVE encrypts the picture as a whole and leaves in the clear
// what is needed to cut it into packets; the packets are those of RFC 6184.

const (
	// The payload types this client names for H.264 and for packets sent
	// again. The numbers are the client's to choose.
	h264Payload = 101
	rtxPayload  = 102
	// packetLimit is the most bytes of H.264 in one packet.
	packetLimit = 1200

	unitSlice = 1
	unitIDR   = 5
	unitSTAPA = 24
	unitFUA   = 28
)

var startCode = []byte{0, 0, 0, 1}

// nextStart finds the first start code at or after from: where it begins
// and where the unit after it does. A zero before the three bytes belongs
// to it.
func nextStart(b []byte, from int) (at, unit int, ok bool) {
	for i := from; i+3 <= len(b); i++ {
		if b[i] == 0 && b[i+1] == 0 && b[i+2] == 1 {
			if i > from && b[i-1] == 0 {
				return i - 1, i + 3, true
			}
			return i, i + 3, true
		}
	}
	return 0, 0, false
}

// sliceClear is how many bytes of a slice after its first stay in the
// clear: those that hold the three numbers its header begins with, as
// libdave counts them. Zero means the slice cannot be read.
func sliceClear(payload []byte) int {
	bit, zeros, parsed := 0, 0, 0
	for bit < len(payload)*8 && parsed < 3 {
		at, in := bit/8, bit%8
		// A byte that only keeps a start code from appearing is skipped.
		if in == 0 && at >= 2 && payload[at] == 3 && payload[at-1] == 0 && payload[at-2] == 0 {
			bit += 8
			continue
		}
		if payload[at]&(1<<(7-in)) == 0 {
			zeros++
			bit++
			if zeros >= 32 {
				return 0
			}
		} else {
			parsed++
			bit += 1 + zeros
			zeros = 0
		}
	}
	return bit/8 + 1
}

// layH264 lays a picture out as DAVE has it: every start code four bytes
// long. It returns the picture, the parts of it that stay in the clear,
// and where each unit begins. Not ok is a picture that cannot be read.
func layH264(picture []byte) (out []byte, clear []daveframe.Range, units []int, ok bool) {
	at, unit, found := nextStart(picture, 0)
	if !found || slices.ContainsFunc(picture[:at], func(b byte) bool { return b != 0 }) {
		return nil, nil, nil, false
	}
	out = make([]byte, 0, len(picture)+16)
	mark := func(from, to int) {
		if n := len(clear); n > 0 && clear[n-1].Offset+clear[n-1].Length == from {
			clear[n-1].Length += to - from
		} else if to > from {
			clear = append(clear, daveframe.Range{Offset: from, Length: to - from})
		}
	}
	for found {
		end := len(picture)
		next, nextUnit, more := nextStart(picture, unit)
		if more {
			end = next
		}
		nal := picture[unit:end]
		if len(nal) == 0 {
			return nil, nil, nil, false
		}
		open := len(nal)
		if kind := nal[0] & 0x1f; kind == unitSlice || kind == unitIDR {
			n := sliceClear(nal[1:])
			if n == 0 || n > len(nal)-1 {
				return nil, nil, nil, false
			}
			open = 1 + n
		}
		from := len(out)
		out = append(out, startCode...)
		units = append(units, len(out))
		out = append(out, nal...)
		mark(from, from+len(startCode)+open)
		unit, found = nextUnit, more
	}
	return out, clear, units, true
}

// hasStart reports whether a start code is in b.
func hasStart(b []byte) bool {
	_, _, ok := nextStart(b, 0)
	return ok
}

// validH264 reports whether an encrypted picture can be cut into packets
// as the one it was made of: no start code came to be in what was
// encrypted, nor in what DAVE added at the end. clear is of the picture
// before it was encrypted.
func validH264(encrypted []byte, clear []daveframe.Range) bool {
	const pad = 2
	section := 0
	for _, r := range clear {
		if section != r.Offset {
			if hasStart(encrypted[max(0, section-pad):min(r.Offset+pad, len(encrypted))]) {
				return false
			}
		}
		section = r.Offset + r.Length
	}
	return section >= len(encrypted) || !hasStart(encrypted[max(0, section-pad):])
}

// payloads cuts a picture laid out by layH264, encrypted or not, into the
// payloads of its packets. units says where each unit begins; the last
// runs to the end.
func payloads(picture []byte, units []int) [][]byte {
	var out [][]byte
	for i, at := range units {
		end := len(picture)
		if i+1 < len(units) {
			end = units[i+1] - len(startCode)
		}
		nal := picture[at:end]
		if len(nal) <= packetLimit {
			out = append(out, nal)
			continue
		}
		// In pieces, each after two bytes that say which unit it is of
		// and whether it is the first or the last piece.
		head, rest := nal[0], nal[1:]
		for first := true; len(rest) > 0; first = false {
			n := min(len(rest), packetLimit-2)
			piece := make([]byte, 2, 2+n)
			piece[0] = head&0xe0 | unitFUA
			piece[1] = head & 0x1f
			if first {
				piece[1] |= 0x80
			}
			if n == len(rest) {
				piece[1] |= 0x40
			}
			out = append(out, append(piece, rest[:n]...))
			rest = rest[n:]
		}
	}
	return out
}

// isKey reports whether a picture can be decoded without the ones before.
func isKey(picture []byte) bool {
	for _, unit, ok := nextStart(picture, 0); ok && unit < len(picture); _, unit, ok = nextStart(picture, unit) {
		if picture[unit]&0x1f == unitIDR {
			return true
		}
	}
	return false
}

// assembler puts the packets of one sender's video back into pictures.
type assembler struct {
	began  bool
	stamp  uint32 // of the picture being gathered
	parts  map[uint16][]byte
	last   uint16 // the packet that ends the picture
	ended  bool
	next   uint16 // the packet after the last picture given
	synced bool   // next is known
	broken bool   // a picture was lost: only a key picture helps
}

// most is how many packets of one picture are kept.
const most = 4096

// add takes a packet. It returns the picture the packet completes, if it
// does, and whether a picture was lost, so that a key picture is needed.
func (a *assembler) add(sequence uint16, stamp uint32, marker bool, payload []byte) (picture []byte, lost bool) {
	if a.began && stamp != a.stamp {
		if int32(stamp-a.stamp) < 0 {
			return nil, false // of a picture given up
		}
		// The picture before never became whole.
		if len(a.parts) > 0 {
			lost, a.broken, a.synced = true, true, false
		}
		a.began = false
	}
	if !a.began {
		a.began, a.stamp, a.ended = true, stamp, false
		a.parts = map[uint16][]byte{}
	}
	if a.synced && int16(sequence-a.next) < 0 {
		return nil, lost // of a picture given already
	}
	if len(a.parts) >= most {
		a.parts = map[uint16][]byte{}
		a.broken, a.synced, lost = true, false, true
	}
	a.parts[sequence] = slices.Clone(payload)
	if marker {
		a.ended, a.last = true, sequence
	}
	if !a.ended {
		return nil, lost
	}
	first := a.next
	if !a.synced {
		// Where the picture begins is not known: at the earliest packet
		// there is, if that begins a unit.
		first = a.last
		for s := range a.parts {
			if int16(s-first) < 0 {
				first = s
			}
		}
		if p := a.parts[first]; len(p) < 2 || p[0]&0x1f == unitFUA && p[1]&0x80 == 0 {
			return nil, lost
		}
	}
	var out []byte
	for s := first; ; s++ {
		p, ok := a.parts[s]
		if !ok {
			return nil, lost // not all here yet
		}
		if out, ok = appendUnits(out, p); !ok {
			a.parts = map[uint16][]byte{}
			a.broken, a.synced = true, false
			return nil, true
		}
		if s == a.last {
			break
		}
	}
	a.parts, a.ended = map[uint16][]byte{}, false
	a.next, a.synced = a.last+1, true
	if a.broken {
		if !isKey(out) {
			return nil, true
		}
		a.broken = false
	}
	return out, lost
}

// appendUnits adds what one packet carries to a picture.
func appendUnits(out, payload []byte) ([]byte, bool) {
	if len(payload) == 0 {
		return out, false
	}
	switch kind := payload[0] & 0x1f; {
	case kind >= 1 && kind <= 23:
		return append(append(out, startCode...), payload...), true
	case kind == unitSTAPA:
		for rest := payload[1:]; len(rest) > 0; {
			if len(rest) < 2 {
				return out, false
			}
			n := int(binary.BigEndian.Uint16(rest))
			if n == 0 || 2+n > len(rest) {
				return out, false
			}
			out = append(append(out, startCode...), rest[2:2+n]...)
			rest = rest[2+n:]
		}
		return out, true
	case kind == unitFUA:
		if len(payload) < 2 {
			return out, false
		}
		if payload[1]&0x80 != 0 {
			out = append(append(out, startCode...), payload[0]&0xe0|payload[1]&0x1f)
		}
		return append(out, payload[2:]...), true
	}
	return out, false
}

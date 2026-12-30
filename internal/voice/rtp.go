package voice

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"fmt"

	"golang.org/x/crypto/chacha20poly1305"
)

// The ways Discord has the packets between a client and its voice server
// encrypted. Both leave the RTP header readable, and carry at the end of
// the packet the counter that the nonce is made of.
const (
	modeAES     = "aead_aes256_gcm_rtpsize"
	modeXChaCha = "aead_xchacha20_poly1305_rtpsize"
)

const (
	rtpHeader   = 12
	opusPayload = 0x78 // the payload type of Opus
	nonceLen    = 4    // of the counter at a packet's end
	// SamplesPerFrame is how far the RTP timestamp moves with each packet
	// of 20 ms.
	SamplesPerFrame = 960
)

// silence is the Opus frame for no sound. Five of them end a stretch of
// speech, so that the far end does not stretch its last sound.
var silence = []byte{0xf8, 0xff, 0xfe}

var errShort = errors.New("voice: packet too short")

// pickMode is the best of the modes a server offers.
func pickMode(offered []string) (string, error) {
	for _, want := range []string{modeAES, modeXChaCha} {
		for _, m := range offered {
			if m == want {
				return m, nil
			}
		}
	}
	return "", fmt.Errorf("voice: no known encryption among %v", offered)
}

// sealer encrypts and decrypts the packets of one connection.
type sealer struct {
	aead cipher.AEAD
	sent uint32 // the counter of the last packet sent
}

func newSealer(mode string, key []byte) (*sealer, error) {
	var aead cipher.AEAD
	var err error
	switch mode {
	case modeAES:
		var block cipher.Block
		if block, err = aes.NewCipher(key); err == nil {
			aead, err = cipher.NewGCM(block)
		}
	case modeXChaCha:
		aead, err = chacha20poly1305.NewX(key)
	default:
		err = fmt.Errorf("voice: unknown encryption %q", mode)
	}
	if err != nil {
		return nil, err
	}
	return &sealer{aead: aead}, nil
}

// nonce is the one made of a counter: the counter, then zeros.
func (s *sealer) nonce(counter []byte) []byte {
	n := make([]byte, s.aead.NonceSize())
	copy(n, counter)
	return n
}

// seal makes the packet that carries payload. It is not safe for use by
// several goroutines.
func (s *sealer) seal(sequence uint16, timestamp, ssrc uint32, payload []byte) []byte {
	out := make([]byte, rtpHeader, rtpHeader+len(payload)+s.aead.Overhead()+nonceLen)
	out[0], out[1] = 0x80, opusPayload
	binary.BigEndian.PutUint16(out[2:], sequence)
	binary.BigEndian.PutUint32(out[4:], timestamp)
	binary.BigEndian.PutUint32(out[8:], ssrc)
	s.sent++
	var counter [nonceLen]byte
	binary.BigEndian.PutUint32(counter[:], s.sent)
	out = s.aead.Seal(out, s.nonce(counter[:]), payload, out[:rtpHeader])
	return append(out, counter[:]...)
}

// received is a packet taken apart.
type received struct {
	sequence  uint16
	timestamp uint32
	ssrc      uint32
	payload   []byte
}

// isRTCP reports whether a packet is one about the connection, not of
// sound: a report of what was sent or received, or feedback.
func isRTCP(packet []byte) bool {
	return len(packet) >= 2 && packet[1] >= 200 && packet[1] <= 206
}

// open takes apart a packet of sound. The header's extension is read in
// two parts: its first four bytes are in the open, what it holds is
// encrypted before the payload.
func (s *sealer) open(packet []byte) (received, error) {
	if len(packet) < rtpHeader+nonceLen+s.aead.Overhead() || packet[0]>>6 != 2 {
		return received{}, errShort
	}
	header := rtpHeader + 4*int(packet[0]&0x0f)
	extended := packet[0]&0x10 != 0
	if extended {
		header += 4
	}
	end := len(packet) - nonceLen
	if header > end-s.aead.Overhead() {
		return received{}, errShort
	}
	plain, err := s.aead.Open(nil, s.nonce(packet[end:]), packet[header:end], packet[:header])
	if err != nil {
		return received{}, fmt.Errorf("voice: decrypt: %w", err)
	}
	if extended {
		skip := 4 * int(binary.BigEndian.Uint16(packet[header-2:]))
		if skip > len(plain) {
			return received{}, errShort
		}
		plain = plain[skip:]
	}
	if packet[0]&0x20 != 0 { // padded: the last byte says by how much
		if len(plain) == 0 || int(plain[len(plain)-1]) > len(plain) {
			return received{}, errShort
		}
		plain = plain[:len(plain)-int(plain[len(plain)-1])]
	}
	return received{
		sequence:  binary.BigEndian.Uint16(packet[2:]),
		timestamp: binary.BigEndian.Uint32(packet[4:]),
		ssrc:      binary.BigEndian.Uint32(packet[8:]),
		payload:   plain,
	}, nil
}

// The packet with which a client learns its address as the voice server
// sees it, which it then tells the gateway.
const (
	discoveryLen      = 74
	discoveryRequest  = 1
	discoveryResponse = 2
)

func discoveryPacket(ssrc uint32) []byte {
	out := make([]byte, discoveryLen)
	binary.BigEndian.PutUint16(out, discoveryRequest)
	binary.BigEndian.PutUint16(out[2:], discoveryLen-4)
	binary.BigEndian.PutUint32(out[4:], ssrc)
	return out
}

func readDiscovery(packet []byte) (address string, port uint16, err error) {
	if len(packet) < discoveryLen || binary.BigEndian.Uint16(packet) != discoveryResponse {
		return "", 0, errors.New("voice: not an answer to the address question")
	}
	text := packet[8:72]
	for i, b := range text {
		if b == 0 {
			text = text[:i]
			break
		}
	}
	return string(text), binary.BigEndian.Uint16(packet[72:]), nil
}

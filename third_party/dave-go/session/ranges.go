package session

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/thomas-vilte/dave-go/frame"
)

// ErrTooManyAttempts says that no nonce gave a frame its caller took.
var ErrTooManyAttempts = errors.New("dave: no nonce gave a valid frame")

// maxRangeAttempts is how many nonces EncryptRanges tries, as libdave does.
const maxRangeAttempts = 10

// EncryptRanges encrypts a frame of which the ranges stay in the clear, as
// the frames of video codecs do, and writes it into dst. The ranges are in
// order and do not overlap.
//
// valid, when not nil, looks at the encrypted frame and may refuse it, as
// H.264 does for a frame in which a start code came to be. The frame is
// then encrypted again with the next nonce, up to ten times: each attempt
// uses a nonce up, so none is used twice.
//
// Without keys the frame is copied as it is, as Encrypt does.
func (s *Session) EncryptRanges(plaintext []byte, ranges []frame.Range, dst []byte, valid func(encrypted []byte) bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ratchet := s.selectSendRatchetLocked()
	if ratchet == nil {
		if s.strictEncrypt && s.sendProtocolVersion != 0 {
			s.stats.EncryptFailures++
			return 0, ErrMissingKeyRatchet
		}
		s.stats.PassthroughFrames++
		return copyPassthrough(dst, plaintext)
	}
	for range maxRangeAttempts {
		_, truncated, generation := s.sendCounter.Next()
		key, err := ratchet.GetKey(generation)
		if err != nil {
			s.stats.EncryptFailures++
			return 0, err
		}
		ratchet.Commit(generation)
		if !bytes.Equal(s.sendCipherKey, key) {
			c, err := frame.NewGCM8(key)
			if err != nil {
				s.stats.EncryptFailures++
				return 0, fmt.Errorf("cipher creation: %w", err)
			}
			s.sendCipher = c
			s.sendCipherKey = append(s.sendCipherKey[:0], key...)
		}
		n, err := frame.EncryptWithCipherInto(dst, frame.EncryptWithCipherParams{
			Plaintext: plaintext, Cipher: s.sendCipher, TruncatedNonce: truncated, UnencryptedRanges: ranges,
		})
		if err != nil {
			s.stats.EncryptFailures++
			return 0, err
		}
		if valid == nil || valid(dst[:n]) {
			return n, nil
		}
	}
	s.stats.EncryptFailures++
	return 0, ErrTooManyAttempts
}

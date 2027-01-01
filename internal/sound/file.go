package sound

import (
	"bytes"
	"errors"

	"github.com/ggstaxx/ggau"
	"github.com/ggstaxx/ggau/codec/aac"
	"github.com/ggstaxx/ggau/codec/flac"
	"github.com/ggstaxx/ggau/codec/mp3"
	"github.com/ggstaxx/ggau/codec/opus"
	"github.com/ggstaxx/ggau/codec/vorbis"
	"github.com/ggstaxx/ggau/codec/wav"
)

// ErrFormat is of a file that is no sound, or one in a format that is not
// known.
var ErrFormat = errors.New("not a sound that can be played")

// OpenFile reads the sound in a file, whose kind is told by how it begins.
func OpenFile(data []byte) (ggau.Source, error) {
	r := bytes.NewReader(data)
	switch {
	case bytes.HasPrefix(data, []byte("OggS")):
		// The name of what is in it follows the head of the first page.
		if bytes.Contains(data[:min(len(data), 128)], []byte("OpusHead")) {
			return opened(opus.NewReader(r))
		}
		return opened(vorbis.NewReader(r))
	case bytes.HasPrefix(data, []byte("fLaC")):
		return opened(flac.NewReader(r))
	case bytes.HasPrefix(data, []byte("RIFF")), bytes.HasPrefix(data, []byte("RF64")):
		return opened(wav.NewReader(r))
	case len(data) > 8 && string(data[4:8]) == "ftyp", len(data) > 1 && data[0] == 0xff && data[1]&0xf6 == 0xf0:
		return opened(aac.NewReader(r))
	case bytes.HasPrefix(data, []byte("ID3")), len(data) > 1 && data[0] == 0xff && data[1]&0xe0 == 0xe0:
		return opened(mp3.NewReader(r))
	}
	return nil, ErrFormat
}

// opened is what a reader of some kind gives, as a source: nil where there
// is none.
func opened[R ggau.Source](r R, err error) (ggau.Source, error) {
	if err != nil {
		return nil, err
	}
	return r, nil
}

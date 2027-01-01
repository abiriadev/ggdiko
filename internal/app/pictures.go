package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"

	"github.com/ironpark/ggui"
	"github.com/ironpark/ggui/platform"

	"github.com/abiriadev/ggdiko/internal/backend"
)

const (
	iconSide   = 512 // pixels of a server's icon
	customSide = 128 // and of a custom emoji, whose file may take up
	customSize = 256 << 10
	// maxPictureSide bounds what is decoded.
	maxPictureSide = 12000
)

// choosePicture asks for a picture with the system's dialog, has prepare
// make of it what Discord takes, and hands that over with the file's name.
func (m *Model) choosePicture(u ggui.UI, title string, prepare func([]byte) ([]byte, error), then func(ggui.UI, string, []byte)) {
	dialogs, s := ggui.CurrentHost().Dialogs(), m.session
	m.port.Post(func(u ggui.UI) {
		u.Async(struct{}{}, func(context.Context, struct{}) (backend.Upload, error) {
			path, err := dialogs.OpenFile(platform.FileDialog{Title: title, Filters: []platform.FileFilter{
				{Name: "Pictures", Extensions: []string{"png", "jpg", "jpeg", "gif", "webp"}},
			}})
			if errors.Is(err, platform.ErrCanceled) {
				return backend.Upload{}, nil
			}
			if err != nil {
				return backend.Upload{}, err
			}
			file, err := readUpload(path)
			if err != nil {
				return backend.Upload{}, err
			}
			file.Data, err = prepare(file.Data)
			return file, err
		}, func(u ggui.UI, file backend.Upload, err error) {
			switch {
			case m.session != s:
			case err != nil:
				m.complain(u, "That picture cannot be used", err)
			case len(file.Data) > 0:
				then(u, strings.TrimSuffix(file.Name, filepath.Ext(file.Name)), file.Data)
			}
		})
	})
}

func readPicture(data []byte) (image.Image, string, error) {
	size, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, "", errors.New("it is not a PNG, JPEG, GIF or WebP picture")
	}
	if size.Width > maxPictureSide || size.Height > maxPictureSide {
		return nil, "", errors.New("it is too large")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, kind, err
}

// scaled draws a part of a picture w by h pixels large, as a PNG.
func scaled(img image.Image, part image.Rectangle, w, h int) ([]byte, error) {
	out := image.NewNRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	draw.CatmullRom.Scale(out, out.Bounds(), img, part, draw.Src, nil)
	var buf bytes.Buffer
	err := png.Encode(&buf, out)
	return buf.Bytes(), err
}

// iconPicture is the middle of a picture as a square, for an icon.
func iconPicture(data []byte) ([]byte, error) {
	img, _, err := readPicture(data)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	at := b.Min.Add(image.Pt((b.Dx()-side)/2, (b.Dy()-side)/2))
	to := min(side, iconSide)
	return scaled(img, image.Rectangle{Min: at, Max: at.Add(image.Pt(side, side))}, to, to)
}

// emojiPicture makes a picture small enough for an emoji. One that may
// move is left as it is.
func emojiPicture(data []byte) ([]byte, error) {
	img, kind, err := readPicture(data)
	if err != nil {
		return nil, err
	}
	if kind == "gif" {
		if len(data) > customSize {
			return nil, errors.New("a GIF for an emoji can take up to 256 KB")
		}
		return data, nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > customSide {
		w, h = w*customSide/long, h*customSide/long
	}
	return scaled(img, b, w, h)
}

// coverPicture makes of a picture what the cover of an event takes: one
// that is not wider than 1600, whole.
func coverPicture(data []byte) ([]byte, error) {
	img, _, err := readPicture(data)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	if b.Dx() <= 1600 {
		return data, nil
	}
	return scaled(img, b, 1600, b.Dy()*1600/b.Dx())
}

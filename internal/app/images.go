package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif" // the formats Discord's CDN serves on request
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"time"

	_ "golang.org/x/image/webp"
)

// maxImageBytes bounds what one picture may take to download.
const maxImageBytes = 8 << 20

var imageClient = &http.Client{Timeout: 30 * time.Second}

// loadImage fetches and decodes the picture at url. It is the loader of
// every remote image the client shows.
func loadImage(ctx context.Context, url string) (image.Image, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := imageClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("load image: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes))
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

package apiapp

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"path/filepath"
	"strings"
)

func attachmentNameMatches(name, mime string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	switch mime {
	case "image/jpeg":
		return ext == ".jpeg" || ext == ".jpg"
	case "image/png":
		return ext == ".png"
	case "application/pdf":
		return ext == ".pdf"
	}
	return false
}

func decodeEvidence(src io.ReadSeeker) (image.Image, error) {
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	config, _, err := image.DecodeConfig(src)
	if err != nil {
		return nil, err
	}
	if config.Width < 1 || config.Height < 1 || config.Width > 16000 || config.Height > 16000 || int64(config.Width)*int64(config.Height) > 24_000_000 {
		return nil, errors.New("dimensi foto terlalu besar")
	}
	if _, err = src.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(src)
	return img, err
}

// The client requests thumbnails only after the enclosing handler authorizes
// the request. Bound input bytes and decoded pixels for historical files too.
func serveThumbnail(w http.ResponseWriter, src io.Reader) {
	const limit = 8 << 20
	data, err := io.ReadAll(io.LimitReader(src, limit+1))
	if err != nil || len(data) > limit {
		fail(w, 422, "Foto tidak dapat dipratinjau")
		return
	}
	img, err := decodeEvidence(bytes.NewReader(data))
	if err != nil {
		fail(w, 422, "Foto tidak dapat dipratinjau")
		return
	}
	bounds := img.Bounds()
	longest := max(bounds.Dx(), bounds.Dy())
	size := min(280, longest)
	width, height := max(1, bounds.Dx()*size/longest), max(1, bounds.Dy()*size/longest)
	thumb := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			thumb.Set(x, y, img.At(bounds.Min.X+x*bounds.Dx()/width, bounds.Min.Y+y*bounds.Dy()/height))
		}
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, no-store")
	_ = jpeg.Encode(w, thumb, &jpeg.Options{Quality: 80})
}

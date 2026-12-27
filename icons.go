package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/mimetype"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	iconRoutePrefix    = "/bot-icons/"
	iconThumbnailSize  = 128
	iconThumbnailQuery = "thumb"
)

// iconStore serves bot and script logo files to the webview.
// Logos are registered by path and fetched from the asset server on demand.
type iconStore struct {
	mu         sync.RWMutex
	paths      map[string]string
	thumbnails map[string]iconThumbnail
	decodeSem  chan struct{}
}

type iconThumbnail struct {
	modTime     time.Time
	fileSize    int64
	contentType string
	data        []byte
}

func newIconStore() *iconStore {
	return &iconStore{
		paths:      make(map[string]string),
		thumbnails: make(map[string]iconThumbnail),
		decodeSem:  make(chan struct{}, 1),
	}
}

func iconID(path string) string {
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:16])
}

// register makes path available at a stable URL. It does not read the file.
func (s *iconStore) register(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("icon path is not a regular file")
	}

	id := iconID(path)
	s.mu.Lock()
	s.paths[id] = path
	s.mu.Unlock()
	return iconRoutePrefix + id, nil
}

// middleware serves registered icons and forwards all other requests to next.
func (s *iconStore) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, iconRoutePrefix) {
			next.ServeHTTP(w, r)
			return
		}
		s.serve(w, r)
	})
}

func (s *iconStore) serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}

	id := strings.TrimPrefix(r.URL.Path, iconRoutePrefix)
	s.mu.RLock()
	path, ok := s.paths[id]
	s.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}

	if r.URL.Query().Get("size") == iconThumbnailQuery {
		s.serveThumbnail(w, r, id, path)
		return
	}
	s.serveFile(w, r, path)
}

func setIconHeaders(w http.ResponseWriter, info os.FileInfo, contentType, variant string) {
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", fmt.Sprintf(`"%x-%x-%s"`, info.ModTime().UnixNano(), info.Size(), variant))
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func (s *iconStore) serveFile(w http.ResponseWriter, r *http.Request, path string) {
	file, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}

	contentType := ""
	if detected, err := mimetype.DetectReader(file); err == nil {
		contentType = detected.String()
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	setIconHeaders(w, info, contentType, "")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (s *iconStore) serveThumbnail(w http.ResponseWriter, r *http.Request, id, path string) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}

	thumb, ok := s.thumbnail(id, path, info)
	if !ok {
		// Small images and formats that cannot be decoded (for example SVG)
		// are already suitable to display as icons.
		s.serveFile(w, r, path)
		return
	}

	setIconHeaders(w, info, thumb.contentType, "thumb")
	http.ServeContent(w, r, info.Name(), info.ModTime(), bytes.NewReader(thumb.data))
}

func (s *iconStore) thumbnail(id, path string, info os.FileInfo) (iconThumbnail, bool) {
	s.mu.RLock()
	cached, ok := s.thumbnails[id]
	s.mu.RUnlock()
	if ok && cached.modTime.Equal(info.ModTime()) && cached.fileSize == info.Size() {
		return cached, true
	}

	s.decodeSem <- struct{}{}
	defer func() { <-s.decodeSem }()

	s.mu.RLock()
	cached, ok = s.thumbnails[id]
	s.mu.RUnlock()
	if ok && cached.modTime.Equal(info.ModTime()) && cached.fileSize == info.Size() {
		return cached, true
	}

	return s.makeThumbnail(id, path, info)
}

func (s *iconStore) makeThumbnail(id, path string, info os.FileInfo) (iconThumbnail, bool) {
	file, err := os.Open(path)
	if err != nil {
		return iconThumbnail{}, false
	}
	defer file.Close()

	config, _, err := image.DecodeConfig(file)
	if err != nil || (config.Width <= iconThumbnailSize && config.Height <= iconThumbnailSize) {
		return iconThumbnail{}, false
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return iconThumbnail{}, false
	}
	src, _, err := image.Decode(file)
	if err != nil {
		return iconThumbnail{}, false
	}

	width, height := config.Width, config.Height
	if width >= height {
		width = iconThumbnailSize
		height = max(1, config.Height*iconThumbnailSize/config.Width)
	} else {
		height = iconThumbnailSize
		width = max(1, config.Width*iconThumbnailSize/config.Height)
	}

	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)

	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buf, dst); err != nil {
		return iconThumbnail{}, false
	}

	thumb := iconThumbnail{
		modTime:     info.ModTime(),
		fileSize:    info.Size(),
		contentType: "image/png",
		data:        buf.Bytes(),
	}
	s.mu.Lock()
	s.thumbnails[id] = thumb
	s.mu.Unlock()
	return thumb, true
}

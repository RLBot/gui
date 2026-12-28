package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/mimetype"
	_ "golang.org/x/image/webp"
)

const (
	iconRoutePrefix    = "/bot-icons/"
	iconThumbnailSize  = 128
	iconThumbnailQuery = "thumb"
	iconDecodeMax      = 4
)

// iconStore serves bot and script logo files to the webview.
// Logos are registered by path, prewarmed in the background, and served by the
// asset server with a bounded number of concurrent image decodes.
type iconStore struct {
	mu         sync.RWMutex
	paths      map[string]string
	thumbnails map[string]iconThumbnail
	building   map[string]chan struct{}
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
		building:   make(map[string]chan struct{}),
		decodeSem:  make(chan struct{}, max(1, min(runtime.GOMAXPROCS(0), iconDecodeMax))),
	}
}

func iconID(path string, info os.FileInfo) string {
	versioned := fmt.Sprintf("%s|%d|%d", path, info.ModTime().UnixNano(), info.Size())
	sum := sha256.Sum256([]byte(versioned))
	return hex.EncodeToString(sum[:16])
}

// register makes path available at a versioned URL and starts building its
// thumbnail in the background. It does not wait for the thumbnail.
func (s *iconStore) register(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("icon path is not a regular file")
	}

	id := iconID(path, info)
	s.mu.Lock()
	s.paths[id] = path
	s.mu.Unlock()

	s.prewarmThumbnail(id, path, info)
	return iconRoutePrefix + id, nil
}

// registerLogo resolves the logo path from conf and returns its icon URL.
// It returns an empty URL when the logo cannot be registered.
func (a *App) registerLogo(conf BotConfig) string {
	logoFile := filepath.Join(conf.Settings.RootDir, "logo.png")
	if conf.Settings.LogoFile != "" {
		logoFile = filepath.Join(conf.Settings.RootDir, conf.Settings.LogoFile)
	}

	icon, err := a.icons.register(logoFile)
	if err != nil {
		// Warn only when the logo file was explicitly set.
		if conf.Settings.LogoFile != "" {
			println("WARN: failed to read logo file at " + conf.Settings.LogoFile + " for " + conf.Settings.Name)
		}
		return ""
	}
	return icon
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
	// The URL contains the file modification time and size, so it can be
	// cached until the file changes.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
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

	thumb := s.thumbnail(id, path, info)
	if len(thumb.data) == 0 {
		// Small images and formats that cannot be decoded (for example SVG)
		// are already suitable to display as icons.
		s.serveFile(w, r, path)
		return
	}

	setIconHeaders(w, info, thumb.contentType, "thumb")
	http.ServeContent(w, r, info.Name(), info.ModTime(), bytes.NewReader(thumb.data))
}

func (s *iconStore) cachedThumbnail(id string, info os.FileInfo) (iconThumbnail, bool) {
	s.mu.RLock()
	cached, ok := s.thumbnails[id]
	s.mu.RUnlock()
	if ok && cached.modTime.Equal(info.ModTime()) && cached.fileSize == info.Size() {
		return cached, true
	}
	return iconThumbnail{}, false
}

// claimThumbnail marks id as building. The caller must call finishThumbnail
// when it owns the claim. Other callers receive the channel that closes when
// the active build finishes.
func (s *iconStore) claimThumbnail(id string) (bool, chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if done, ok := s.building[id]; ok {
		return false, done
	}
	done := make(chan struct{})
	s.building[id] = done
	return true, done
}

func (s *iconStore) finishThumbnail(id string, done chan struct{}) {
	s.mu.Lock()
	delete(s.building, id)
	s.mu.Unlock()
	close(done)
}

// prewarmThumbnail starts a background thumbnail build so that the request
// from the webview can use the cached result.
func (s *iconStore) prewarmThumbnail(id, path string, info os.FileInfo) {
	if _, ok := s.cachedThumbnail(id, info); ok {
		return
	}
	owner, done := s.claimThumbnail(id)
	if !owner {
		return
	}
	go func() {
		defer s.finishThumbnail(id, done)
		if _, ok := s.cachedThumbnail(id, info); ok {
			return
		}
		s.buildThumbnail(id, path, info)
	}()
}

func (s *iconStore) thumbnail(id, path string, info os.FileInfo) iconThumbnail {
	if cached, ok := s.cachedThumbnail(id, info); ok {
		return cached
	}

	owner, done := s.claimThumbnail(id)
	if !owner {
		<-done
		cached, _ := s.cachedThumbnail(id, info)
		return cached
	}
	defer s.finishThumbnail(id, done)

	if cached, ok := s.cachedThumbnail(id, info); ok {
		return cached
	}
	return s.buildThumbnail(id, path, info)
}

// buildThumbnail builds and caches the thumbnail while the caller owns the
// build claim for id.
func (s *iconStore) buildThumbnail(id, path string, info os.FileInfo) iconThumbnail {
	thumb, ok := s.makeThumbnail(path, info)
	if !ok {
		return iconThumbnail{}
	}
	s.mu.Lock()
	s.thumbnails[id] = thumb
	s.mu.Unlock()
	return thumb
}

// makeThumbnail returns a cached thumbnail and true when the result should be
// cached. An entry with empty data means that the original file is served.
func (s *iconStore) makeThumbnail(path string, info os.FileInfo) (iconThumbnail, bool) {
	s.decodeSem <- struct{}{}
	defer func() { <-s.decodeSem }()

	fallback := iconThumbnail{modTime: info.ModTime(), fileSize: info.Size()}

	file, err := os.Open(path)
	if err != nil {
		return iconThumbnail{}, false
	}
	defer file.Close()

	config, _, err := image.DecodeConfig(file)
	if err != nil || (config.Width <= iconThumbnailSize && config.Height <= iconThumbnailSize) {
		return fallback, true
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return fallback, true
	}
	src, _, err := image.Decode(file)
	if err != nil {
		return fallback, true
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
	downscaleIcon(dst, src)

	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buf, dst); err != nil {
		return fallback, true
	}

	return iconThumbnail{
		modTime:     info.ModTime(),
		fileSize:    info.Size(),
		contentType: "image/png",
		data:        buf.Bytes(),
	}, true
}

var iconScaleBufferPool = sync.Pool{}

// downscaleIcon writes an area-averaged copy of src into dst. dst must be no
// larger than src in either dimension.
func downscaleIcon(dst *image.RGBA, src image.Image) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	db := dst.Bounds()
	dw, dh := db.Dx(), db.Dy()

	xBins := iconBins(dw, sw)
	yBins := iconBins(dh, sh)

	need := dw * sh * 4
	tmp, _ := iconScaleBufferPool.Get().([]byte)
	if cap(tmp) < need {
		tmp = make([]byte, need)
	}
	tmp = tmp[:need]
	defer func() {
		if cap(tmp) <= 8<<20 {
			iconScaleBufferPool.Put(tmp[:0])
		}
	}()

	switch s := src.(type) {
	case *image.RGBA:
		scaleIconRowsRGBA(tmp, s, xBins, dw, sh)
	case *image.NRGBA:
		scaleIconRowsNRGBA(tmp, s, xBins, dw, sh)
	default:
		conv := image.NewRGBA(image.Rect(0, 0, sw, sh))
		draw.Draw(conv, conv.Bounds(), src, sb.Min, draw.Src)
		scaleIconRowsRGBA(tmp, conv, xBins, dw, sh)
	}

	scaleIconColumns(dst, tmp, yBins, dw, dh)
}

// iconBins maps each destination index to a half-open source interval.
func iconBins(dst, src int) []int {
	bins := make([]int, dst+1)
	for i := 0; i < dst; i++ {
		bins[i] = i * src / dst
	}
	bins[dst] = src
	return bins
}

func scaleIconRowsRGBA(tmp []byte, src *image.RGBA, xBins []int, dw, sh int) {
	for y := 0; y < sh; y++ {
		srow := src.Pix[y*src.Stride:]
		trow := tmp[y*dw*4:]
		for x := 0; x < dw; x++ {
			x0, x1 := xBins[x], xBins[x+1]
			n := x1 - x0
			var r, g, b, a int
			for i := x0; i < x1; i++ {
				p := srow[i*4:]
				r += int(p[0])
				g += int(p[1])
				b += int(p[2])
				a += int(p[3])
			}
			o := trow[x*4:]
			o[0] = uint8((r + n/2) / n)
			o[1] = uint8((g + n/2) / n)
			o[2] = uint8((b + n/2) / n)
			o[3] = uint8((a + n/2) / n)
		}
	}
}

func scaleIconRowsNRGBA(tmp []byte, src *image.NRGBA, xBins []int, dw, sh int) {
	for y := 0; y < sh; y++ {
		srow := src.Pix[y*src.Stride:]
		trow := tmp[y*dw*4:]
		for x := 0; x < dw; x++ {
			x0, x1 := xBins[x], xBins[x+1]
			n := x1 - x0
			var r, g, b, a int
			for i := x0; i < x1; i++ {
				p := srow[i*4:]
				pa := int(p[3])
				r += int(p[0]) * pa
				g += int(p[1]) * pa
				b += int(p[2]) * pa
				a += pa
			}
			den := n * 255
			o := trow[x*4:]
			o[0] = uint8((r + den/2) / den)
			o[1] = uint8((g + den/2) / den)
			o[2] = uint8((b + den/2) / den)
			o[3] = uint8((a + n/2) / n)
		}
	}
}

func scaleIconColumns(dst *image.RGBA, tmp []byte, yBins []int, dw, dh int) {
	for y := 0; y < dh; y++ {
		y0, y1 := yBins[y], yBins[y+1]
		n := y1 - y0
		drow := dst.Pix[y*dst.Stride:]
		for x := 0; x < dw; x++ {
			var r, g, b, a int
			for sy := y0; sy < y1; sy++ {
				p := tmp[(sy*dw+x)*4:]
				r += int(p[0])
				g += int(p[1])
				b += int(p[2])
				a += int(p[3])
			}
			o := drow[x*4:]
			o[0] = uint8((r + n/2) / n)
			o[1] = uint8((g + n/2) / n)
			o[2] = uint8((b + n/2) / n)
			o[3] = uint8((a + n/2) / n)
		}
	}
}

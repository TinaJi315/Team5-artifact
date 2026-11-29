package server

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
)

const maxImageBytes = 10 << 20

var imageExt = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

// saveImage stores an uploaded image under a random name and returns its public path (/uploads/...).
// The type is decided from the file's bytes, not its name or the browser's claim.
func (s *Server) saveImage(f multipart.File) (string, error) {
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	ext, ok := imageExt[http.DetectContentType(head[:n])]
	if !ok {
		return "", badRequest("images must be JPEG, PNG or WebP")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	name := hex.EncodeToString(b) + ext
	out, err := os.OpenFile(filepath.Join(s.cfg.UploadDir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	defer out.Close()
	written, err := io.Copy(out, io.LimitReader(f, maxImageBytes+1))
	if err == nil && written > maxImageBytes {
		err = badRequest("images must be 10 MB or smaller")
	}
	if err != nil {
		out.Close()
		os.Remove(out.Name())
		return "", err
	}
	return "/uploads/" + name, nil
}

// uploadsHandler serves stored files without directory listings.
func uploadsHandler(dir string) http.Handler {
	fsrv := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "" || r.URL.Path[len(r.URL.Path)-1] == '/' {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		fsrv.ServeHTTP(w, r)
	})
}

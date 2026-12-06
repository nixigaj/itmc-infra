package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"itmc.se/server/internal/db"
)

const maxUploadBytes = 15 << 20 // 15 MiB

var allowedImageExtToMIME = map[string]string{
	".jxl":  "image/jxl",
	".avif": "image/avif",
	".svg":  "image/svg+xml",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
}

var unsafeSlugChars = regexp.MustCompile(`[^a-z0-9_-]+`)

func (s *Server) handleGetHome(w http.ResponseWriter, r *http.Request) {
	md := s.store.GetHomeMarkdown()
	writeJSON(w, http.StatusOK, map[string]any{
		"html": s.md.Render(md),
	})
}

func (s *Server) handleServeUpload(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	if filename == "" || strings.Contains(filename, "/") || strings.Contains(filename, "\\") || strings.Contains(filename, "..") {
		http.NotFound(w, r)
		return
	}

	ext := strings.ToLower(filepath.Ext(filename))
	mimeType, ok := allowedImageExtToMIME[ext]
	if !ok {
		http.NotFound(w, r)
		return
	}

	fullPath := filepath.Join(s.uploadsDir, filepath.Base(filename))
	f, err := os.Open(fullPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	stat, err := f.Stat()
	if err != nil || stat.IsDir() {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if ext == ".svg" {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	}
	http.ServeContent(w, r, stat.Name(), stat.ModTime(), f)
}

func (s *Server) handleAdminGetContent(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	md := s.store.GetHomeMarkdown()
	uploads, err := s.store.ListUploads()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte hämta uppladdade bilder")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"markdown": md,
		"html":     s.md.Render(md),
		"uploads":  uploads,
	})
}

func (s *Server) handleAdminSaveContent(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	var body struct {
		Markdown string `json:"markdown"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Ogiltig förfrågan")
		return
	}
	if err := s.store.SetHomeMarkdown(body.Markdown); err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte spara startsidan")
		return
	}
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "UPDATE_HOME_MARKDOWN", "", "", fmt.Sprintf("%d tecken", len(body.Markdown)))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"html": s.md.Render(body.Markdown),
	})
}

func (s *Server) handleAdminPreviewContent(w http.ResponseWriter, r *http.Request, _ *db.Session) {
	var body struct {
		Markdown string `json:"markdown"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "Ogiltig förfrågan")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"html": s.md.Render(body.Markdown),
	})
}

func (s *Server) handleAdminUploadImage(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+4096)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeError(w, http.StatusBadRequest, "Filen är för stor (max 15 MB) eller ogiltig uppladdning")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "Ingen fil bifogades")
		return
	}
	defer file.Close()

	origName := filepath.Base(strings.TrimSpace(header.Filename))
	ext := strings.ToLower(filepath.Ext(origName))
	mimeType, ok := allowedImageExtToMIME[ext]
	if !ok {
		writeError(w, http.StatusBadRequest, "Filformatet stöds inte. Tillåtna format: jxl, avif, svg, jpg, jpeg, png, gif, webp")
		return
	}

	if err := os.MkdirAll(s.uploadsDir, 0o750); err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte skapa uppladdningskatalog")
		return
	}

	id, err := db.RandomID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte generera fil-ID")
		return
	}

	stem := strings.TrimSuffix(origName, filepath.Ext(origName))
	slug := strings.Trim(unsafeSlugChars.ReplaceAllString(strings.ToLower(stem), "-"), "-_")
	if len(slug) > 32 {
		slug = slug[:32]
	}
	if slug == "" {
		slug = "image"
	}
	storedName := fmt.Sprintf("%s-%s%s", id[:10], slug, ext)
	dstPath := filepath.Join(s.uploadsDir, storedName)

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Kunde inte spara filen")
		return
	}

	written, err := io.Copy(dst, io.LimitReader(file, maxUploadBytes+1))
	closeErr := dst.Close()
	if err != nil || closeErr != nil {
		_ = os.Remove(dstPath)
		writeError(w, http.StatusInternalServerError, "Kunde inte skriva filen till disk")
		return
	}
	if written == 0 || written > maxUploadBytes {
		_ = os.Remove(dstPath)
		writeError(w, http.StatusBadRequest, "Filen måste vara mellan 1 byte och 15 MB")
		return
	}

	rec, err := s.store.CreateUpload(id, storedName, origName, mimeType, written)
	if err != nil {
		_ = os.Remove(dstPath)
		writeError(w, http.StatusInternalServerError, "Kunde inte spara filmetadata i databasen")
		return
	}

	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "UPLOAD_IMAGE", rec.ID, rec.Filename, origName)
	writeJSON(w, http.StatusCreated, map[string]any{"upload": rec})
}

func (s *Server) handleAdminDeleteUpload(w http.ResponseWriter, r *http.Request, sess *db.Session) {
	id := r.PathValue("id")
	rec, err := s.store.DeleteUpload(id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusNotFound, "Bilden hittades inte")
			return
		}
		writeError(w, http.StatusInternalServerError, "Kunde inte ta bort bilden")
		return
	}

	_ = os.Remove(filepath.Join(s.uploadsDir, filepath.Base(rec.Filename)))
	_ = s.store.AddAudit("admin", sess.CredentialID, "Admin", "DELETE_IMAGE", rec.ID, rec.Filename, rec.OriginalName)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

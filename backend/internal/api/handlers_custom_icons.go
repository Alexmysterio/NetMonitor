package api

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func customIconsDir() string {
	if dir := strings.TrimSpace(os.Getenv("CUSTOM_ICONS_DIR")); dir != "" {
		return dir
	}
	return "/usr/share/nginx/html/custom-icons"
}

func validateUploadedSVG(data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("el archivo SVG está vacío")
	}
	if len(data) > 2<<20 {
		return fmt.Errorf("el SVG supera el máximo de 2 MB")
	}
	lower := strings.ToLower(string(data))
	if !strings.Contains(lower, "<svg") || !strings.Contains(lower, "</svg>") {
		return fmt.Errorf("el archivo no parece un SVG válido")
	}
	for _, forbidden := range []string{
		"<script", "</script", "<foreignobject", "<iframe", "<object", "<embed",
		"<!entity", "javascript:", "data:text/html",
		"onload=", "onerror=", "onclick=", "onmouseover=", "onfocus=", "onanimationstart=",
	} {
		if strings.Contains(lower, forbidden) {
			return fmt.Errorf("el SVG contiene contenido no permitido")
		}
	}
	return nil
}

func (s *Server) uploadCustomIcon(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "archivo demasiado grande o formulario inválido")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "falta el archivo SVG")
		return
	}
	defer file.Close()
	if !strings.EqualFold(filepath.Ext(header.Filename), ".svg") {
		writeError(w, http.StatusBadRequest, "el icono debe ser un archivo .svg")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, (2<<20)+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := validateUploadedSVG(data); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	dir := customIconsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	base := slugify(strings.TrimSuffix(filepath.Base(header.Filename), filepath.Ext(header.Filename)))
	if base == "" {
		base = "icon"
	}
	if len(base) > 48 {
		base = strings.TrimRight(base[:48], "-")
	}
	filename := fmt.Sprintf("type-%s-%d.svg", base, time.Now().UnixNano())
	if err := os.WriteFile(filepath.Join(dir, filename), data, 0o644); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"success": true, "data": map[string]any{
		"icon": "/custom-icons/" + filename, "filename": filename,
	}})
}

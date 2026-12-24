package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/netmonitor/netmonitor/internal/secure"
)

func (s *Server) listDeviceTypeCredentials(w http.ResponseWriter, r *http.Request) {
	typeID := chi.URLParam(r, "id")
	var exists bool
	if err := s.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM device_types WHERE id=$1)`, typeID).Scan(&exists); err != nil || !exists {
		writeError(w, http.StatusNotFound, "tipo no encontrado")
		return
	}
	out := []map[string]any{}
	for _, kind := range []string{"winbox", "web", "ssh"} {
		var username, encrypted, path, notes string
		var port int
		var useTLS, insecureTLS bool
		err := s.pool.QueryRow(r.Context(), `
			SELECT username, password, port, use_tls, insecure_tls, path, notes
			FROM device_type_credentials
			WHERE device_type_id=$1 AND kind=$2
		`, typeID, kind).Scan(&username, &encrypted, &port, &useTLS, &insecureTLS, &path, &notes)
		if errors.Is(err, pgx.ErrNoRows) {
			out = append(out, map[string]any{
				"kind": kind, "configured": false, "username": "", "port": defaultToolPort(kind, false),
				"use_tls": false, "insecure_tls": false, "path": "", "notes": "", "has_password": false,
			})
			continue
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if port <= 0 {
			port = defaultToolPort(kind, useTLS)
		}
		out = append(out, map[string]any{
			"kind": kind, "configured": true, "username": username, "port": port,
			"use_tls": useTLS, "insecure_tls": insecureTLS, "path": path, "notes": notes,
			"has_password": encrypted != "",
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": out})
}

func (s *Server) upsertDeviceTypeCredential(w http.ResponseWriter, r *http.Request) {
	typeID := chi.URLParam(r, "id")
	kind := strings.TrimSpace(chi.URLParam(r, "kind"))
	if !validCredentialKind(kind) {
		writeError(w, http.StatusBadRequest, "tipo de credencial no válido")
		return
	}
	var exists bool
	if err := s.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM device_types WHERE id=$1)`, typeID).Scan(&exists); err != nil || !exists {
		writeError(w, http.StatusNotFound, "tipo no encontrado")
		return
	}
	var req deviceCredentialRequest
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "cuerpo inválido")
		return
	}
	if req.Port < 0 || req.Port > 65535 {
		writeError(w, http.StatusBadRequest, "puerto no válido")
		return
	}
	path := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(req.Path, "\r", ""), "\n", ""))
	if path != "" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	notes := strings.TrimSpace(req.Notes)
	username := strings.TrimSpace(req.Username)

	var existing string
	hasExisting := false
	err := s.pool.QueryRow(r.Context(), `
		SELECT password FROM device_type_credentials WHERE device_type_id=$1 AND kind=$2
	`, typeID, kind).Scan(&existing)
	if err == nil {
		hasExisting = true
	} else if !errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	var encrypted string
	switch {
	case req.ClearPassword:
		encrypted = ""
	case req.Password != "":
		encrypted, err = secure.Encrypt(req.Password)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	case hasExisting:
		encrypted = existing
	}
	_, err = s.pool.Exec(r.Context(), `
		INSERT INTO device_type_credentials (device_type_id, kind, username, password, port, use_tls,
			insecure_tls, path, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (device_type_id, kind) DO UPDATE SET
			username=EXCLUDED.username, password=EXCLUDED.password, port=EXCLUDED.port,
			use_tls=EXCLUDED.use_tls, insecure_tls=EXCLUDED.insecure_tls,
			path=EXCLUDED.path, notes=EXCLUDED.notes, updated_at=NOW()
	`, typeID, kind, username, encrypted, req.Port, req.UseTLS, req.InsecureTLS, path, notes)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) deleteDeviceTypeCredential(w http.ResponseWriter, r *http.Request) {
	typeID := chi.URLParam(r, "id")
	kind := strings.TrimSpace(chi.URLParam(r, "kind"))
	if !validCredentialKind(kind) {
		writeError(w, http.StatusBadRequest, "tipo de credencial no válido")
		return
	}
	tag, err := s.pool.Exec(r.Context(), `
		DELETE FROM device_type_credentials WHERE device_type_id=$1 AND kind=$2
	`, typeID, kind)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "credencial genérica no encontrada")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/netmonitor/netmonitor/internal/auth"
)

func hashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Server) apiKeyUser(ctx context.Context, raw string) (auth.User, bool) {
	if raw == "" {
		return auth.User{}, false
	}
	var id, name, role, ownerID string
	var enabled, restrictMaps, restrictGroups, restrictDevices bool
	var allowedProbeTypes []string
	err := s.pool.QueryRow(ctx, `
		SELECT a.id, a.name, a.role, a.is_enabled, COALESCE(a.owner_user_id::text,''),
		       COALESCE(u.restrict_maps,false), COALESCE(u.restrict_groups,false),
		       COALESCE(u.restrict_devices,false), COALESCE(u.allowed_probe_types,'{}')
		FROM api_keys a LEFT JOIN users u ON u.id=a.owner_user_id
		WHERE a.key_hash=$1
	`, hashAPIKey(raw)).Scan(&id, &name, &role, &enabled, &ownerID, &restrictMaps, &restrictGroups, &restrictDevices, &allowedProbeTypes)
	if err != nil || !enabled {
		return auth.User{}, false
	}
	_, _ = s.pool.Exec(ctx, `
		UPDATE api_keys SET last_used_at=NOW()
		WHERE id=$1 AND (last_used_at IS NULL OR last_used_at < NOW() - interval '1 minute')
	`, id)
	u := auth.User{Username: "api:" + name, Role: role}
	if ownerID != "" && role != "admin" {
		u.ID = ownerID
		u.RestrictMaps = restrictMaps
		u.RestrictGroups = restrictGroups
		u.RestrictDevices = restrictDevices
		u.AllowedProbeTypes = allowedProbeTypes
	}
	return u, true
}

func (s *Server) listAPIKeys(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `
		SELECT a.id, a.name, a.role, a.is_enabled, a.last_used_at, a.created_at,
		       COALESCE(a.owner_user_id::text,''), COALESCE(u.username,'')
		FROM api_keys a LEFT JOIN users u ON u.id=a.owner_user_id
		ORDER BY a.created_at DESC
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, role, ownerID, ownerUsername string
		var enabled bool
		var last *time.Time
		var created time.Time
		if rows.Scan(&id, &name, &role, &enabled, &last, &created, &ownerID, &ownerUsername) == nil {
			out = append(out, map[string]any{"id": id, "name": name, "role": role,
				"is_enabled": enabled, "last_used_at": last, "created_at": created,
				"owner_user_id": ownerID, "owner_username": ownerUsername})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": out})
}

func (s *Server) createAPIKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Role        string `json:"role"`
		OwnerUserID string `json:"owner_user_id"`
	}
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	if req.Role == "" {
		req.Role = "viewer"
	}
	if req.Role != "admin" && req.Role != "operator" && req.Role != "viewer" {
		writeError(w, http.StatusBadRequest, "role debe ser admin, operator o viewer")
		return
	}
	var owner any
	if ownerID := strings.TrimSpace(req.OwnerUserID); ownerID != "" {
		var exists bool
		if err := s.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, ownerID).Scan(&exists); err != nil || !exists {
			writeError(w, http.StatusBadRequest, "usuario propietario no encontrado")
			return
		}
		owner = ownerID
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	token := "nm_" + base64.RawURLEncoding.EncodeToString(buf)
	var id string
	err := s.pool.QueryRow(r.Context(), `
		INSERT INTO api_keys (name, key_hash, role, owner_user_id) VALUES ($1,$2,$3,$4) RETURNING id
	`, strings.TrimSpace(req.Name), hashAPIKey(token), req.Role, owner).Scan(&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"success": true, "data": map[string]any{"id": id, "token": token}})
}

func (s *Server) updateAPIKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Role        *string `json:"role"`
		Enabled     *bool   `json:"is_enabled"`
		OwnerUserID *string `json:"owner_user_id"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.Role != nil && *req.Role != "admin" && *req.Role != "operator" && *req.Role != "viewer" {
		writeError(w, http.StatusBadRequest, "role debe ser admin, operator o viewer")
		return
	}
	var ownerArg any
	if req.OwnerUserID != nil {
		ownerID := strings.TrimSpace(*req.OwnerUserID)
		if ownerID != "" {
			var exists bool
			if err := s.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, ownerID).Scan(&exists); err != nil || !exists {
				writeError(w, http.StatusBadRequest, "usuario propietario no encontrado")
				return
			}
		}
		ownerArg = ownerID
	}
	tag, err := s.pool.Exec(r.Context(), `
		UPDATE api_keys SET role=COALESCE($2,role), is_enabled=COALESCE($3,is_enabled),
		       owner_user_id=CASE WHEN $4::text IS NULL THEN owner_user_id ELSE NULLIF($4,'')::uuid END
		WHERE id=$1
	`, chi.URLParam(r, "id"), req.Role, req.Enabled, ownerArg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "API key no encontrada")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) deleteAPIKey(w http.ResponseWriter, r *http.Request) {
	tag, err := s.pool.Exec(r.Context(), `DELETE FROM api_keys WHERE id=$1`, chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "API key no encontrada")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

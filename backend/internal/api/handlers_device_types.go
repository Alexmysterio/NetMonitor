package api

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

func (s *Server) listDeviceTypes(w http.ResponseWriter, r *http.Request) {
	rows, err := s.pool.Query(r.Context(), `
		SELECT dt.id, dt.name, dt.label, dt.icon, dt.shape, dt.color, dt.description, dt.is_builtin,
		       COALESCE(dt.probe_ids,'{}'), COALESCE(dt.snmp_profile_id::text,''), COALESCE(sp.name,'')
		FROM device_types dt
		LEFT JOIN snmp_profiles sp ON sp.id = dt.snmp_profile_id
		ORDER BY dt.is_builtin DESC, dt.label
	`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, label, icon, shape, color, description, profileID, profileName string
		var builtin bool
		var probeIDs []string
		if rows.Scan(&id, &name, &label, &icon, &shape, &color, &description, &builtin, &probeIDs, &profileID, &profileName) == nil {
			out = append(out, map[string]any{"id": id, "name": name, "label": label, "icon": icon,
				"shape": shape, "color": color, "description": description, "is_builtin": builtin, "probe_ids": probeIDs,
				"snmp_profile_id": profileID, "snmp_profile_name": profileName})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": out})
}

type deviceTypeRequest struct {
	Name          string   `json:"name"`
	Label         string   `json:"label"`
	Icon          string   `json:"icon"`
	Shape         string   `json:"shape"`
	Color         string   `json:"color"`
	Description   string   `json:"description"`
	ProbeIDs      []string `json:"probe_ids"`
	SNMPProfileID *string  `json:"snmp_profile_id"`
}

func (s *Server) validateTypeSNMPProfile(w http.ResponseWriter, r *http.Request, id *string) (string, bool) {
	if id == nil {
		return "", true
	}
	value := strings.TrimSpace(*id)
	if value == "" {
		return "", true
	}
	var exists bool
	if err := s.pool.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM snmp_profiles WHERE id=$1)`, value).Scan(&exists); err != nil || !exists {
		writeError(w, http.StatusBadRequest, "perfil SNMP no encontrado")
		return "", false
	}
	return value, true
}

func (s *Server) createDeviceType(w http.ResponseWriter, r *http.Request) {
	var req deviceTypeRequest
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Label) == "" {
		writeError(w, http.StatusBadRequest, "name and label are required")
		return
	}
	if req.Shape == "" {
		req.Shape = "rounded_rect"
	}
	if req.Color == "" {
		req.Color = "#2563eb"
	}
	if req.ProbeIDs == nil {
		req.ProbeIDs = []string{}
	}
	profileID, ok := s.validateTypeSNMPProfile(w, r, req.SNMPProfileID)
	if !ok {
		return
	}
	var profileArg any
	if profileID != "" {
		profileArg = profileID
	}
	var id string
	err := s.pool.QueryRow(r.Context(), `
		INSERT INTO device_types (name, label, icon, shape, color, description, probe_ids, snmp_profile_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id
	`, slugify(req.Name), strings.TrimSpace(req.Label), req.Icon, req.Shape, req.Color, req.Description, req.ProbeIDs, profileArg).Scan(&id)
	if err != nil {
		writeError(w, http.StatusConflict, "el tipo ya existe o no es válido")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"success": true, "data": map[string]any{"id": id}})
}

func (s *Server) updateDeviceType(w http.ResponseWriter, r *http.Request) {
	var req deviceTypeRequest
	if err := decodeBody(r, &req); err != nil || strings.TrimSpace(req.Label) == "" {
		writeError(w, http.StatusBadRequest, "label is required")
		return
	}
	if req.Shape == "" {
		req.Shape = "rounded_rect"
	}
	if req.Color == "" {
		req.Color = "#2563eb"
	}
	if req.ProbeIDs == nil {
		req.ProbeIDs = []string{}
	}
	profileID, ok := s.validateTypeSNMPProfile(w, r, req.SNMPProfileID)
	if !ok {
		return
	}
	var profileArg any
	if profileID != "" {
		profileArg = profileID
	}
	updateProfile := req.SNMPProfileID != nil
	tag, err := s.pool.Exec(r.Context(), `
		UPDATE device_types SET label=$2, icon=$3, shape=$4, color=$5, description=$6, probe_ids=$7,
		       snmp_profile_id=CASE WHEN $8::boolean THEN $9::uuid ELSE snmp_profile_id END
		WHERE id=$1
	`, chi.URLParam(r, "id"), strings.TrimSpace(req.Label), req.Icon, req.Shape, req.Color, req.Description, req.ProbeIDs, updateProfile, profileArg)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "tipo no encontrado")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

func (s *Server) deleteDeviceType(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var name string
	if err := s.pool.QueryRow(r.Context(), `SELECT name FROM device_types WHERE id=$1`, id).Scan(&name); err != nil {
		writeError(w, http.StatusNotFound, "tipo no encontrado")
		return
	}
	var used int
	_ = s.pool.QueryRow(r.Context(), `SELECT count(*) FROM devices WHERE device_type=$1`, name).Scan(&used)
	if used > 0 {
		writeError(w, http.StatusConflict, "el tipo está en uso por dispositivos")
		return
	}
	if _, err := s.pool.Exec(r.Context(), `DELETE FROM device_types WHERE id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true})
}

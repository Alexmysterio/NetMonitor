package api

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"

	"github.com/netmonitor/netmonitor/internal/auth"
	"github.com/netmonitor/netmonitor/internal/reports"
)

type slaRow struct {
	DeviceID     string  `json:"device_id"`
	DeviceName   string  `json:"device_name"`
	Incidents    int     `json:"incidents"`
	Downtime     float64 `json:"downtime_sec"`
	Availability float64 `json:"availability_pct"`
}

// slaReport is kept for backwards compatibility. It delegates to the same
// reports.Service used by /reports/devices so both endpoints calculate
// availability and downtime identically.
func (s *Server) slaReport(w http.ResponseWriter, r *http.Request) {
	from, to, err := reports.ParseRange(r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, _ := auth.UserFrom(r.Context())
	rows, err := s.reportServiceFor(r.Context(), user).Devices(r.Context(), from, to, r.URL.Query().Get("map_id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]slaRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, slaRow{
			DeviceID: row.DeviceID, DeviceName: row.DeviceName, Incidents: row.Incidents,
			Downtime: row.DowntimeSec, Availability: row.AvailabilityPct,
		})
	}
	w.Header().Set("Deprecation", "true")
	w.Header().Set("X-NetMonitor-Deprecated", "Usa /api/v1/reports/devices")
	if r.URL.Query().Get("format") == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=sla.csv")
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"device_id", "device", "incidents", "downtime_sec", "availability_pct", "from", "to"})
		for _, row := range out {
			_ = cw.Write([]string{row.DeviceID, row.DeviceName, strconv.Itoa(row.Incidents),
				fmt.Sprintf("%.0f", row.Downtime), fmt.Sprintf("%.3f", row.Availability),
				from.Format("2006-01-02T15:04:05Z07:00"), to.Format("2006-01-02T15:04:05Z07:00")})
		}
		cw.Flush()
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "data": map[string]any{
		"from": from, "to": to, "devices": out,
	}})
}

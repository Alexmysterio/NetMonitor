package api

import (
	"context"
	"log"
	"time"
)

// startRetentionLoop periodically prunes historical rows according to the
// configured retention windows. A value of 0 disables cleanup for that table.
func (s *Server) startRetentionLoop(ctx context.Context) {
	go func() {
		s.runRetention(ctx)
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.runRetention(ctx)
			}
		}
	}()
}

func (s *Server) runRetention(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	jobs := []struct {
		table string
		days  int
		query string
	}{
		{"events", s.cfg.EventRetentionDays, `DELETE FROM events WHERE at < NOW() - ($1::int * interval '1 day')`},
		{"snmp_traps", s.cfg.TrapRetentionDays, `DELETE FROM snmp_traps WHERE at < NOW() - ($1::int * interval '1 day')`},
		{"audit_logs", s.cfg.AuditRetentionDays, `DELETE FROM audit_logs WHERE at < NOW() - ($1::int * interval '1 day')`},
	}
	for _, job := range jobs {
		if job.days <= 0 {
			continue
		}
		if _, err := s.pool.Exec(ctx, job.query, job.days); err != nil {
			log.Printf("retention %s: %v", job.table, err)
		}
	}
}

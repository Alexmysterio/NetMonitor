package api

import (
	"context"
	"encoding/json"
	"log"
	"time"
)

// recoverOrphanRouterOSJobs runs once when the core starts. RouterOS job
// execution is in-process, so any job still marked running was interrupted by
// a crash or restart and would otherwise stay "Ejecutando" forever.
func (s *Server) recoverOrphanRouterOSJobs(parent context.Context) {
	if s.pool == nil {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		log.Printf("routeros recovery: %v", err)
		return
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		UPDATE routeros_jobs
		SET status='failed', finished_at=NOW(), updated_at=NOW()
		WHERE status='running'
		RETURNING id::text
	`)
	if err != nil {
		log.Printf("routeros recovery: %v", err)
		return
	}
	var jobIDs []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			jobIDs = append(jobIDs, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		log.Printf("routeros recovery: %v", err)
		return
	}

	const interrupted = "Interrumpido por reinicio del core"
	if len(jobIDs) > 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE routeros_job_targets
			SET status='failed', finished_at=NOW(),
			    error=CASE WHEN error='' THEN $2 ELSE error END
			WHERE job_id = ANY($1::uuid[]) AND status IN ('pending','running')
		`, jobIDs, interrupted); err != nil {
			log.Printf("routeros recovery targets: %v", err)
			return
		}
		for _, id := range jobIDs {
			var success, total int
			if err := tx.QueryRow(ctx, `
				SELECT count(*) FILTER (WHERE status='success'), count(*)
				FROM routeros_job_targets WHERE job_id=$1
			`, id).Scan(&success, &total); err != nil {
				continue
			}
			stats, _ := json.Marshal(map[string]any{
				"success": success, "failed": total - success, "total": total,
				"finished_at": time.Now().UTC(), "interrupted": true,
			})
			_, _ = tx.Exec(ctx, `UPDATE routeros_jobs SET stats=$2::jsonb WHERE id=$1`, id, string(stats))
		}
	}
	// Also fail stray running targets left behind by older versions or a job
	// whose status was already finalized.
	_, _ = tx.Exec(ctx, `
		UPDATE routeros_job_targets
		SET status='failed', finished_at=NOW(),
		    error=CASE WHEN error='' THEN $1 ELSE error END
		WHERE status='running'
	`, interrupted)
	_, _ = tx.Exec(ctx, `
		DELETE FROM routeros_device_locks l
		USING routeros_jobs j
		WHERE l.job_id=j.id AND j.status <> 'running'
	`)
	if err := tx.Commit(ctx); err != nil {
		log.Printf("routeros recovery commit: %v", err)
		return
	}
	if len(jobIDs) > 0 {
		log.Printf("routeros recovery: %d trabajo(s) en ejecución marcados como fallidos tras el reinicio", len(jobIDs))
	}
}

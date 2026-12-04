package api

import (
	"context"
	"log/slog"
	"time"
)

// StartVolunteerJobs runs the daily backup scheduler only for a started school server.
func (s *APIService) StartVolunteerJobs() {
	if s.volunteer == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.volunteerCancel = cancel
	s.volunteerJobs.Go(func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		var lastAttempt, lastCleanup time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				service := s.volunteer
				if !service.backupOp.TryLock() {
					continue
				}
				func() {
					defer service.backupOp.Unlock()
					if now.Sub(lastCleanup) >= 10*time.Minute {
						lastCleanup = now
						if err := service.backups.CleanupImports(now); err != nil {
							slog.Warn("could not clean expired backup uploads", "error", err)
						}
					}
					if now.Sub(lastAttempt) < 5*time.Minute || !service.backups.AutomaticDue(now) {
						return
					}
					lastAttempt = now
					service.dataMu.Lock()
					defer service.dataMu.Unlock()
					backupCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
					defer cancel()
					_, err := service.backups.Create(backupCtx, "automatic")
					if ctx.Err() == nil {
						service.recordBackupResult("automatic", err)
					}
				}()
			}
		}
	})
}

// StopVolunteerJobs cancels backups before the database and HTTP process close.
func (s *APIService) StopVolunteerJobs() {
	if s.volunteerCancel != nil {
		s.volunteerCancel()
	}
	s.volunteerJobs.Wait()
}

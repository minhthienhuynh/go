package service

import (
	"time"

	"plancomparison/models"
)

func buildSyncResult(payload models.DatabasePayload, snap *models.PlanSnapshot, syncErr *string) models.SyncResult {
	var (
		fetchedAt  string
		rolledBack bool
	)
	if snap != nil {
		if !snap.FetchedAt.IsZero() {
			fetchedAt = snap.FetchedAt.UTC().Format(time.RFC3339)
		}
		rolledBack = snap.RolledBack
	}
	return models.SyncResult{
		Database:   payload,
		FetchedAt:  fetchedAt,
		RolledBack: rolledBack,
		SyncError:  syncErr,
	}
}

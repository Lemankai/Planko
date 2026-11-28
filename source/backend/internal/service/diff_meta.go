package service

import (
	"context"

	"github.com/google/uuid"
	"taskboard/internal/domain/models"
	"taskboard/internal/domain/ports"
)

// enrichWithDiffMeta populates DiffMeta in-place for diff/markdown fields in values.
func enrichWithDiffMeta(ctx context.Context, cfRepo ports.CustomFieldRepository, taskID uuid.UUID, values []models.CustomFieldValue) {
	for i, v := range values {
		if v.FieldType != "diff" && v.FieldType != "markdown" {
			continue
		}
		valueID, err := cfRepo.GetValueIDByTaskAndField(ctx, taskID, v.FieldID)
		if err != nil {
			continue
		}
		count, current, latestContent, err := cfRepo.GetDiffVersionStats(ctx, valueID)
		if err != nil {
			continue
		}
		filesChanged, additions, deletions := DiffStats(latestContent)
		values[i].DiffMeta = &models.DiffMeta{
			VersionCount:   count,
			CurrentVersion: current,
			FilesChanged:   filesChanged,
			Additions:      additions,
			Deletions:      deletions,
		}
	}
}

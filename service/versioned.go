package service

import (
	"context"

	"github.com/rainbowmga/timetravel/entity"
)

// VersionedRecordService exposes record history (time travel) capabilities.
// Implementations should preserve /api/v1 behavior by having RecordService operate
// on the latest version.
type VersionedRecordService interface {
	// GetRecordVersion retrieves a record snapshot at an exact version.
	GetRecordVersion(ctx context.Context, id int, version int) (entity.VersionedRecord, error)

	// ListRecordVersions lists all versions available for a record (ascending).
	ListRecordVersions(ctx context.Context, id int) ([]entity.RecordVersion, error)

	// GetLatestRecordVersion retrieves the latest version snapshot for a record.
	GetLatestRecordVersion(ctx context.Context, id int) (entity.VersionedRecord, error)

	// UpdateLatestRecord applies updates to the latest version while preserving history.
	// It returns the newly created version snapshot.
	UpdateLatestRecord(ctx context.Context, id int, updates map[string]*string) (entity.VersionedRecord, error)
}


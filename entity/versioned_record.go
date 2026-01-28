package entity

import "time"

// VersionedRecord represents a snapshot of a record at a specific version.
type VersionedRecord struct {
	ID        int               `json:"id"`
	Version   int               `json:"version"`
	Data      map[string]string `json:"data"`
	CreatedAt time.Time         `json:"created_at"`
}

// RecordVersion represents metadata about an available version.
type RecordVersion struct {
	Version   int       `json:"version"`
	CreatedAt time.Time `json:"created_at"`
}


package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/rainbowmga/timetravel/entity"
)

// SQLiteRecordService is a SQLite-based implementation of RecordService.
type SQLiteRecordService struct {
	db *sql.DB
}

// NewSQLiteRecordService creates a new SQLiteRecordService instance.
// It initializes the database connection and creates the necessary tables.
func NewSQLiteRecordService(dbPath string) (*SQLiteRecordService, error) {
	// Ensure the directory exists
	dir := filepath.Dir(dbPath)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create database directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	service := &SQLiteRecordService{db: db}

	// Initialize the database schema
	if err := service.initSchema(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return service, nil
}

// initSchema creates the necessary database tables.
func (s *SQLiteRecordService) initSchema() error {
	query := `
	CREATE TABLE IF NOT EXISTS records (
		id INTEGER PRIMARY KEY,
		data TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS record_versions (
		record_id INTEGER NOT NULL,
		version INTEGER NOT NULL,
		data TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		PRIMARY KEY (record_id, version)
	);
	`

	if _, err := s.db.Exec(query); err != nil {
		return fmt.Errorf("failed to create tables: %w", err)
	}

	// Migrate any existing rows in records into version history (version=1),
	// but only if that record doesn't already have history.
	_, err := s.db.Exec(`
		INSERT INTO record_versions (record_id, version, data, created_at)
		SELECT r.id, 1, r.data, r.created_at
		FROM records r
		WHERE NOT EXISTS (
			SELECT 1 FROM record_versions rv WHERE rv.record_id = r.id
		);
	`)
	if err != nil {
		return fmt.Errorf("failed to migrate records to record_versions: %w", err)
	}

	return nil
}

// Close closes the database connection.
func (s *SQLiteRecordService) Close() error {
	return s.db.Close()
}

// GetRecord retrieves a record by ID.
func (s *SQLiteRecordService) GetRecord(ctx context.Context, id int) (entity.Record, error) {
	if id <= 0 {
		return entity.Record{}, ErrRecordIDInvalid
	}

	var dataJSON string
	err := s.db.QueryRowContext(ctx, "SELECT data FROM records WHERE id = ?", id).Scan(&dataJSON)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return entity.Record{}, ErrRecordDoesNotExist
		}
		return entity.Record{}, fmt.Errorf("failed to get record: %w", err)
	}

	var data map[string]string
	if err := json.Unmarshal([]byte(dataJSON), &data); err != nil {
		return entity.Record{}, fmt.Errorf("failed to unmarshal record data: %w", err)
	}

	return entity.Record{
		ID:   id,
		Data: data,
	}, nil
}

// CreateRecord inserts a new record.
func (s *SQLiteRecordService) CreateRecord(ctx context.Context, record entity.Record) error {
	id := record.ID
	if id <= 0 {
		return ErrRecordIDInvalid
	}

	// Check if record already exists
	var exists bool
	err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM records WHERE id = ?)", id).Scan(&exists)
	if err != nil {
		return fmt.Errorf("failed to check record existence: %w", err)
	}
	if exists {
		return ErrRecordAlreadyExists
	}

	// Serialize data to JSON
	dataJSON, err := json.Marshal(record.Data)
	if err != nil {
		return fmt.Errorf("failed to marshal record data: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Insert the latest snapshot
	_, err = tx.ExecContext(ctx,
		"INSERT INTO records (id, data, updated_at) VALUES (?, ?, CURRENT_TIMESTAMP)",
		id, dataJSON,
	)
	if err != nil {
		return fmt.Errorf("failed to create record: %w", err)
	}

	// Insert initial history version=1
	_, err = tx.ExecContext(ctx,
		"INSERT INTO record_versions (record_id, version, data, created_at) VALUES (?, 1, ?, CURRENT_TIMESTAMP)",
		id, dataJSON,
	)
	if err != nil {
		return fmt.Errorf("failed to create record version: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// UpdateRecord updates an existing record's data.
func (s *SQLiteRecordService) UpdateRecord(ctx context.Context, id int, updates map[string]*string) (entity.Record, error) {
	if id <= 0 {
		return entity.Record{}, ErrRecordIDInvalid
	}

	// Get the current record
	record, err := s.GetRecord(ctx, id)
	if err != nil {
		return entity.Record{}, err
	}

	// Apply updates
	for key, value := range updates {
		if value == nil {
			// Delete the key
			delete(record.Data, key)
		} else {
			// Update or add the key
			record.Data[key] = *value
		}
	}

	// Serialize updated data to JSON
	dataJSON, err := json.Marshal(record.Data)
	if err != nil {
		return entity.Record{}, fmt.Errorf("failed to marshal record data: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return entity.Record{}, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Determine next version
	var currentVersion int
	err = tx.QueryRowContext(ctx,
		"SELECT COALESCE(MAX(version), 0) FROM record_versions WHERE record_id = ?",
		id,
	).Scan(&currentVersion)
	if err != nil {
		return entity.Record{}, fmt.Errorf("failed to get current version: %w", err)
	}
	nextVersion := currentVersion + 1

	// Update latest snapshot
	_, err = tx.ExecContext(ctx,
		"UPDATE records SET data = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?",
		dataJSON, id,
	)
	if err != nil {
		return entity.Record{}, fmt.Errorf("failed to update record: %w", err)
	}

	// Insert history row
	_, err = tx.ExecContext(ctx,
		"INSERT INTO record_versions (record_id, version, data, created_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP)",
		id, nextVersion, dataJSON,
	)
	if err != nil {
		return entity.Record{}, fmt.Errorf("failed to insert record version: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return entity.Record{}, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return record, nil
}

// ---- VersionedRecordService implementation (api/v2) ----

func (s *SQLiteRecordService) GetRecordVersion(ctx context.Context, id int, version int) (entity.VersionedRecord, error) {
	if id <= 0 {
		return entity.VersionedRecord{}, ErrRecordIDInvalid
	}
	if version <= 0 {
		return entity.VersionedRecord{}, ErrRecordIDInvalid
	}

	var dataJSON string
	var createdAt time.Time
	err := s.db.QueryRowContext(ctx,
		"SELECT data, created_at FROM record_versions WHERE record_id = ? AND version = ?",
		id, version,
	).Scan(&dataJSON, &createdAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return entity.VersionedRecord{}, ErrRecordDoesNotExist
		}
		return entity.VersionedRecord{}, fmt.Errorf("failed to get record version: %w", err)
	}

	var data map[string]string
	if err := json.Unmarshal([]byte(dataJSON), &data); err != nil {
		return entity.VersionedRecord{}, fmt.Errorf("failed to unmarshal record data: %w", err)
	}

	return entity.VersionedRecord{ID: id, Version: version, Data: data, CreatedAt: createdAt}, nil
}

func (s *SQLiteRecordService) ListRecordVersions(ctx context.Context, id int) ([]entity.RecordVersion, error) {
	if id <= 0 {
		return nil, ErrRecordIDInvalid
	}

	rows, err := s.db.QueryContext(ctx,
		"SELECT version, created_at FROM record_versions WHERE record_id = ? ORDER BY version ASC",
		id,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to list record versions: %w", err)
	}
	defer rows.Close()

	versions := []entity.RecordVersion{}
	for rows.Next() {
		var v int
		var createdAt time.Time
		if err := rows.Scan(&v, &createdAt); err != nil {
			return nil, fmt.Errorf("failed to scan version row: %w", err)
		}
		versions = append(versions, entity.RecordVersion{Version: v, CreatedAt: createdAt})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate versions: %w", err)
	}

	if len(versions) == 0 {
		return nil, ErrRecordDoesNotExist
	}
	return versions, nil
}

func (s *SQLiteRecordService) GetLatestRecordVersion(ctx context.Context, id int) (entity.VersionedRecord, error) {
	if id <= 0 {
		return entity.VersionedRecord{}, ErrRecordIDInvalid
	}

	var version int
	err := s.db.QueryRowContext(ctx,
		"SELECT COALESCE(MAX(version), 0) FROM record_versions WHERE record_id = ?",
		id,
	).Scan(&version)
	if err != nil {
		return entity.VersionedRecord{}, fmt.Errorf("failed to get latest version: %w", err)
	}
	if version == 0 {
		return entity.VersionedRecord{}, ErrRecordDoesNotExist
	}
	return s.GetRecordVersion(ctx, id, version)
}

func (s *SQLiteRecordService) UpdateLatestRecord(ctx context.Context, id int, updates map[string]*string) (entity.VersionedRecord, error) {
	// Reuse v1 update behavior (creates a new version row).
	_, err := s.UpdateRecord(ctx, id, updates)
	if err != nil {
		return entity.VersionedRecord{}, err
	}
	return s.GetLatestRecordVersion(ctx, id)
}

package db

import (
	"context"
	"database/sql"

	"dm-gateway/internal/logging"
)

// TableStats represents statistics for a database table
type TableStats struct {
	TableName string `json:"table_name"`
	RowCount  int64  `json:"row_count"`
	UsedSpace string `json:"used_space,omitempty"` // Optional, if available
}

// GetTableStats retrieves statistics for all tables in the current schema
func GetTableStats(ctx context.Context) ([]TableStats, error) {
	// Query to get table names and estimated row counts
	// Note: This query is specific to Dameng Database.
	// USER_TABLES contains table information for the current user.
	query := `
		SELECT TABLE_NAME, NUM_ROWS 
		FROM USER_TABLES 
		ORDER BY TABLE_NAME
	`

	rows, err := Query(ctx, query)
	if err != nil {
		logging.Errorw("meta_get_table_stats_error", "error", err)
		return nil, err
	}
	defer rows.Close()

	var stats []TableStats
	for rows.Next() {
		var s TableStats
		var numRows sql.NullInt64
		if err := rows.Scan(&s.TableName, &numRows); err != nil {
			logging.Warnw("meta_scan_error", "error", err)
			continue
		}
		if numRows.Valid {
			s.RowCount = numRows.Int64
		}
		stats = append(stats, s)
	}

	return stats, nil
}

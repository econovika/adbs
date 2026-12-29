package readings

import (
	"context"
	"database/sql"
	"energosbyt/service/internal/models"
	"errors"
	"time"
)

func (d *Domain) AddMeterReading(ctx context.Context, realtyID uint64, req *models.PostReadingRequest) error {
	var prevCreatedAt time.Time
	selectQuery := `
		SELECT max(created_at) 
		FROM fact_meter_readings 
		WHERE realty_id = ? AND reading_date = ?
	`
	err := d.db.QueryRowContext(ctx, selectQuery, realtyID, req.ReadingDate).Scan(&prevCreatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	now := time.Now().UTC().Truncate(time.Second)
	if !prevCreatedAt.IsZero() && !now.After(prevCreatedAt.UTC()) {
		now = prevCreatedAt.UTC().Add(time.Second)
	}

	insertQuery := `
		INSERT INTO fact_meter_readings (realty_id, user_id, tariff_id, gauge_id, reading_date, day_kw, night_kw, created_at) 
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`
	_, err = d.db.ExecContext(
		ctx,
		insertQuery,
		realtyID,
		req.UserID,
		req.TariffID,
		req.GaugeID,
		req.ReadingDate,
		req.DayKW,
		req.NightKW,
		now.Format("2006-01-02 15:04:05"),
	)
	return err
}

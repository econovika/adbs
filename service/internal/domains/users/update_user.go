package users

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

func (d *Domain) UpdateUser(ctx context.Context, id uint64, fio *string, phone *string) error {
	u, err := d.GetUser(ctx, id)
	if err != nil {
		return err
	}
	if u == nil {
		return sql.ErrNoRows
	}

	newFIO := u.FIO
	if fio != nil {
		newFIO = *fio
	}

	newPhone := u.Phone
	newPhonePrev := u.PhonePrev
	if phone != nil && *phone != u.Phone {
		newPhonePrev = u.Phone
		newPhone = *phone
	}

	var prevUpdatedAt time.Time
	selectQuery := `SELECT max(updated_at) FROM dim_users WHERE id = ?`
	err = d.db.QueryRowContext(ctx, selectQuery, id).Scan(&prevUpdatedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	now := time.Now().UTC().Truncate(time.Second)
	if !prevUpdatedAt.IsZero() && !now.After(prevUpdatedAt.UTC()) {
		now = prevUpdatedAt.UTC().Add(time.Second)
	}
	updatedAtStr := now.Format("2006-01-02 15:04:05")

	createdAt := u.CreatedAt
	if createdAt == "" {
		createdAt = updatedAtStr
	}

	insertQuery := `INSERT INTO dim_users (id, fio, phone, phone_prev, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`
	_, err = d.db.ExecContext(ctx, insertQuery, u.ID, newFIO, newPhone, newPhonePrev, createdAt, updatedAtStr)
	return err
}

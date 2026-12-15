package payments

import (
	"context"
	"energosbyt/service/internal/models"
	"time"
)

func (d *Domain) GetPayments(ctx context.Context, realtyID uint64, limit, offset int) ([]models.Payment, int, error) {
	var total int
	err := d.db.QueryRowContext(ctx, `SELECT count() FROM fact_payments_dist WHERE realty_id = ?`, realtyID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := `
		SELECT price, invoice_deadline, created_at
		FROM fact_payments_dist
		WHERE realty_id = ?
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?`
	rows, err := d.db.QueryContext(ctx, query, realtyID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	payments := make([]models.Payment, 0)
	for rows.Next() {
		var p models.Payment
		var idl time.Time
		var ca time.Time
		if err := rows.Scan(&p.Price, &idl, &ca); err != nil {
			return nil, 0, err
		}
		p.InvoiceDeadline = idl.Format("2006-01-02")
		p.CreatedAt = ca.Format("2006-01-02 15:04:05")
		payments = append(payments, p)
	}
	return payments, total, nil
}

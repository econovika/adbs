package get_payments

import (
	"context"
	"energosbyt/service/internal/models"
)

type domain interface {
	GetRealty(ctx context.Context, id uint64) (*models.Realty, error)
	GetPayments(ctx context.Context, realtyID uint64, limit, offset int) ([]models.Payment, int, error)
}

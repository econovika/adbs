package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/twmb/franz-go/pkg/kgo"
	"log/slog"
	"math/rand"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"
)

type MeterReadingMsg struct {
	RealtyID    uint64 `json:"realty_id"`
	UserID      uint64 `json:"user_id"`
	TariffID    uint64 `json:"tariff_id"`
	GaugeID     uint64 `json:"gauge_id"`
	ReadingDate string `json:"reading_date"`
	DayKW       uint32 `json:"day_kw"`
	NightKW     uint32 `json:"night_kw"`
	CreatedAt   string `json:"created_at"`
}

type PaymentMsg struct {
	RealtyID        uint64 `json:"realty_id"`
	UserID          uint64 `json:"user_id"`
	Price           uint64 `json:"price"`
	InvoiceDeadline string `json:"invoice_deadline"`
	CreatedAt       string `json:"created_at"`
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	kafkaHost := getEnv("KAFKA_HOST", "localhost")
	kafkaPort := getEnv("KAFKA_PORT", "9092")
	broker := net.JoinHostPort(kafkaHost, kafkaPort)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	client, err := kgo.NewClient(
		kgo.SeedBrokers(broker),
		kgo.AllowAutoTopicCreation(),
		kgo.ProducerBatchCompression(kgo.NoCompression()),
	)
	if err != nil {
		logger.Error("failed to create kafka client", "broker", broker, "err", err)
		os.Exit(1)
	}
	defer client.Close()

	if err := client.Ping(ctx); err != nil {
		logger.Error("failed to ping kafka broker", "broker", broker, "err", err)
		os.Exit(1)
	}

	logger.Info("starting streamer producer", "broker", broker)

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	startDate := time.Date(2023, 11, 1, 0, 0, 0, 0, time.UTC)
	endDate := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	currentDate := startDate

	var batch []*kgo.Record

	flush := func() {
		if len(batch) == 0 {
			return
		}
		results := client.ProduceSync(ctx, batch...)
		if err := results.FirstErr(); err != nil {
			logger.Error("failed to produce batch", "count", len(batch), "err", err)
		}
		batch = batch[:0]
	}

	for !currentDate.After(endDate) {
		select {
		case <-ctx.Done():
			logger.Info("streamer producer stopping")
			flush()
			return
		default:
		}

		dateStr := currentDate.Format("2006-01-02")
		readCreatedStr := dateStr + " 08:00:00"

		// Daily meter readings for all 1000 properties
		for realtyID := uint64(1); realtyID <= 1000; realtyID++ {
			shard := int((realtyID-1)%3 + 1)
			topic := fmt.Sprintf("gauges_shard%d", shard)

			gaugeID := realtyID
			if realtyID <= 200 && currentDate.After(time.Date(2024, 11, 1, 0, 0, 0, 0, time.UTC)) {
				gaugeID = 1000 + realtyID
			}

			msg := MeterReadingMsg{
				RealtyID:    realtyID,
				UserID:      realtyID,
				TariffID:    1,
				GaugeID:     gaugeID,
				ReadingDate: dateStr,
				DayKW:       uint32(1000 + rng.Intn(500)),
				NightKW:     uint32(200 + rng.Intn(100)),
				CreatedAt:   readCreatedStr,
			}
			b, err := json.Marshal(msg)
			if err != nil {
				logger.Error("marshal gauge reading failed", "err", err)
				continue
			}
			batch = append(batch, &kgo.Record{Topic: topic, Value: b})

			if rng.Float32() < 0.02 {
				corrMsg := msg
				corrMsg.DayKW += 5
				corrMsg.NightKW += 2
				corrMsg.CreatedAt = dateStr + " 18:00:00"
				if cb, err := json.Marshal(corrMsg); err == nil {
					batch = append(batch, &kgo.Record{Topic: topic, Value: cb})
				}
			}
		}

		// Monthly payments check
		if currentDate.Day() == 15 {
			invoiceDeadlineStr := time.Date(currentDate.Year(), currentDate.Month(), 10, 0, 0, 0, 0, time.UTC).Format("2006-01-02")

			for realtyID := uint64(1); realtyID <= 1000; realtyID++ {
				shard := int((realtyID-1)%3 + 1)
				topic := fmt.Sprintf("payments_shard%d", shard)

				chance := rng.Float32()
				if chance < 0.15 {
					continue
				} else if chance < 0.35 {
					pay1 := PaymentMsg{
						RealtyID:        realtyID,
						UserID:          realtyID,
						Price:           uint64(20000 + rng.Intn(10000)),
						InvoiceDeadline: invoiceDeadlineStr,
						CreatedAt:       dateStr + " 10:00:00",
					}
					pay2 := PaymentMsg{
						RealtyID:        realtyID,
						UserID:          realtyID,
						Price:           uint64(20000 + rng.Intn(10000)),
						InvoiceDeadline: invoiceDeadlineStr,
						CreatedAt:       dateStr + " 16:00:00",
					}
					if b1, err := json.Marshal(pay1); err == nil {
						batch = append(batch, &kgo.Record{Topic: topic, Value: b1})
					}
					if b2, err := json.Marshal(pay2); err == nil {
						batch = append(batch, &kgo.Record{Topic: topic, Value: b2})
					}
				} else {
					pay := PaymentMsg{
						RealtyID:        realtyID,
						UserID:          realtyID,
						Price:           uint64(50000 + rng.Intn(25000)),
						InvoiceDeadline: invoiceDeadlineStr,
						CreatedAt:       dateStr + " 12:00:00",
					}
					if b, err := json.Marshal(pay); err == nil {
						batch = append(batch, &kgo.Record{Topic: topic, Value: b})
					}
				}
			}
		}

		flush()
		currentDate = currentDate.AddDate(0, 0, 1)
		time.Sleep(50 * time.Millisecond)
	}

	logger.Info("streamer producer finished generating period")
}

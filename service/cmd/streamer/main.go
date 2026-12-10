package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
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

// Simple batch producer using raw Kafka protocol or kafka-console-producer fallback
func produceBatch(broker string, topic string, lines []string) error {
	if len(lines) == 0 {
		return nil
	}
	// Try using docker compose exec or netcat/kafka tool
	var buf bytes.Buffer
	for _, l := range lines {
		buf.WriteString(l)
		buf.WriteString("\n")
	}

	cmdStr := fmt.Sprintf("docker compose exec -T energosbyt_kafka kafka-console-producer --bootstrap-server localhost:9092 --topic %s", topic)
	// If executed from outside Docker
	parts := strings.Fields(cmdStr)
	cmd := parts[0]
	args := parts[1:]

	execCmd := execCommand(cmd, args, buf.Bytes())
	return execCmd
}

func execCommand(cmd string, args []string, input []byte) error {
	// Fallback to internal pure tcp if docker compose is not accessible, or use os/exec
	importOSExec := func() error {
		p := execPath(cmd, args, input)
		return p
	}
	return importOSExec()
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	kafkaHost := getEnv("KAFKA_HOST", "localhost")
	kafkaPort := getEnv("KAFKA_PORT", "9092")
	broker := net.JoinHostPort(kafkaHost, kafkaPort)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	logger.Info("starting streamer producer", "broker", broker)

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	startDate := time.Date(2023, 11, 1, 0, 0, 0, 0, time.UTC)
	endDate := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)

	currentDate := startDate

	gaugeBuffers := make(map[int][]string)
	paymentBuffers := make(map[int][]string)

	flush := func() {
		var wg sync.WaitGroup
		for s := 1; s <= 3; s++ {
			if len(gaugeBuffers[s]) > 0 {
				shardNum := s
				lines := gaugeBuffers[s]
				gaugeBuffers[s] = nil
				wg.Add(1)
				go func() {
					defer wg.Done()
					_ = produceBatch(broker, fmt.Sprintf("gauges_shard%d", shardNum), lines)
				}()
			}
			if len(paymentBuffers[s]) > 0 {
				shardNum := s
				lines := paymentBuffers[s]
				paymentBuffers[s] = nil
				wg.Add(1)
				go func() {
					defer wg.Done()
					_ = produceBatch(broker, fmt.Sprintf("payments_shard%d", shardNum), lines)
				}()
			}
		}
		wg.Wait()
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
		readCreatedStr := currentDate.Format("2006-01-02") + " 08:00:00"

		// Daily meter readings for all 1000 properties
		for realtyID := uint64(1); realtyID <= 1000; realtyID++ {
			shard := int((realtyID-1)%3 + 1)
			gaugeID := realtyID
			if realtyID <= 200 && currentDate.After(time.Date(2024, 11, 1, 0, 0, 0, 0, time.UTC)) {
				gaugeID = 1000 + realtyID
			}

			dayKw := uint32(1000 + rng.Intn(500))
			nightKw := uint32(200 + rng.Intn(100))

			msg := MeterReadingMsg{
				RealtyID:    realtyID,
				UserID:      realtyID,
				TariffID:    1,
				GaugeID:     gaugeID,
				ReadingDate: dateStr,
				DayKW:       dayKw,
				NightKW:     nightKw,
				CreatedAt:   readCreatedStr,
			}
			b, _ := json.Marshal(msg)
			gaugeBuffers[shard] = append(gaugeBuffers[shard], string(b))

			// Add occasional correction
			if rng.Float32() < 0.02 {
				corrMsg := msg
				corrMsg.DayKW += 5
				corrMsg.NightKW += 2
				corrMsg.CreatedAt = currentDate.Format("2006-01-02") + " 18:00:00"
				cb, _ := json.Marshal(corrMsg)
				gaugeBuffers[shard] = append(gaugeBuffers[shard], string(cb))
			}
		}

		// Monthly payments check
		if currentDate.Day() == 15 {
			for realtyID := uint64(1); realtyID <= 1000; realtyID++ {
				shard := int((realtyID-1)%3 + 1)
				invoiceDeadlineDt := time.Date(currentDate.Year(), currentDate.Month(), 10, 0, 0, 0, 0, time.UTC)
				invoiceDeadlineStr := invoiceDeadlineDt.Format("2006-01-02")

				chance := rng.Float32()
				if chance < 0.15 {
					// Unpaid debt: no payment
					continue
				} else if chance < 0.35 {
					// Partial payment (2 payments)
					p1 := uint64(20000 + rng.Intn(10000))
					p2 := uint64(20000 + rng.Intn(10000))

					pay1 := PaymentMsg{
						RealtyID:        realtyID,
						UserID:          realtyID,
						Price:           p1,
						InvoiceDeadline: invoiceDeadlineStr,
						CreatedAt:       currentDate.Format("2006-01-02") + " 10:00:00",
					}
					pay2 := PaymentMsg{
						RealtyID:        realtyID,
						UserID:          realtyID,
						Price:           p2,
						InvoiceDeadline: invoiceDeadlineStr,
						CreatedAt:       currentDate.Format("2006-01-02") + " 16:00:00",
					}
					b1, _ := json.Marshal(pay1)
					b2, _ := json.Marshal(pay2)
					paymentBuffers[shard] = append(paymentBuffers[shard], string(b1), string(b2))
				} else {
					// Full payment
					pay := PaymentMsg{
						RealtyID:        realtyID,
						UserID:          realtyID,
						Price:           uint64(50000 + rng.Intn(25000)),
						InvoiceDeadline: invoiceDeadlineStr,
						CreatedAt:       currentDate.Format("2006-01-02") + " 12:00:00",
					}
					b, _ := json.Marshal(pay)
					paymentBuffers[shard] = append(paymentBuffers[shard], string(b))
				}
			}
		}

		flush()
		currentDate = currentDate.AddDate(0, 0, 1)
		time.Sleep(50 * time.Millisecond) // Accelerated time
	}

	logger.Info("streamer producer finished generating period")
}

package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

type Repository interface {
	SaveIncome(ctx context.Context, amount float64) error
	SaveOutcome(ctx context.Context, amount float64) error
}

type Worker struct {
	sqs      *sqs.Client
	queueURL string
	repo     Repository
}

func New(client *sqs.Client, queueURL string, repo Repository) *Worker {
	return &Worker{sqs: client, queueURL: queueURL, repo: repo}
}

type message struct {
	Type   string  `json:"type"`
	Amount float64 `json:"amount"`
}

func (w *Worker) Run(ctx context.Context) error {
	log.Printf("worker: polling %s", w.queueURL)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		out, err := w.sqs.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
			QueueUrl:            aws.String(w.queueURL),
			MaxNumberOfMessages: 10,
			WaitTimeSeconds:     10,
		})
		if err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				return ctx.Err()
			}
			log.Printf("worker: receive: %v", err)
			continue
		}

		for _, m := range out.Messages {
			var msg message
			if err := json.Unmarshal([]byte(*m.Body), &msg); err != nil {
				log.Printf("worker: bad message %q: %v", *m.Body, err)
				continue
			}

			if err := w.dispatch(ctx, msg); err != nil {
				log.Printf("worker: dispatch %s: %v", msg.Type, err)
				continue
			}

			if _, err := w.sqs.DeleteMessage(ctx, &sqs.DeleteMessageInput{
				QueueUrl:      aws.String(w.queueURL),
				ReceiptHandle: m.ReceiptHandle,
			}); err != nil {
				log.Printf("worker: delete: %v", err)
			}
		}
	}
}

func (w *Worker) dispatch(ctx context.Context, m message) error {
	switch m.Type {
	case "income":
		return w.handleIncome(ctx, m.Amount)
	case "outcome":
		return w.handleOutcome(ctx, m.Amount)
	default:
		return fmt.Errorf("unknown message type: %q", m.Type)
	}
}

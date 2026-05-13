package publisher

import (
	"context"
	"encoding/json"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"
)

type Publisher struct {
	sns      *sns.Client
	topicArn string
}

func New(client *sns.Client, topicArn string) *Publisher {
	return &Publisher{sns: client, topicArn: topicArn}
}

type message struct {
	Type   string  `json:"type"`
	Amount float64 `json:"amount"`
}

func (p *Publisher) PublishIncome(ctx context.Context, amount float64) error {
	return p.publish(ctx, message{Type: "income", Amount: amount})
}

func (p *Publisher) PublishOutcome(ctx context.Context, amount float64) error {
	return p.publish(ctx, message{Type: "outcome", Amount: amount})
}

func (p *Publisher) publish(ctx context.Context, m message) error {
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = p.sns.Publish(ctx, &sns.PublishInput{
		TopicArn: aws.String(p.topicArn),
		Message:  aws.String(string(body)),
	})
	return err
}

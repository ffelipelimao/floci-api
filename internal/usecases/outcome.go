package usecases

import "context"

type OutcomePublisher interface {
	PublishOutcome(ctx context.Context, amount float64) error
}

type Outcome struct {
	pub OutcomePublisher
}

func NewOutcome(pub OutcomePublisher) *Outcome {
	return &Outcome{pub: pub}
}

func (u *Outcome) Execute(ctx context.Context, amount float64) error {
	return u.pub.PublishOutcome(ctx, amount)
}

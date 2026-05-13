package usecases

import "context"

type IncomePublisher interface {
	PublishIncome(ctx context.Context, amount float64) error
}

type Income struct {
	pub IncomePublisher
}

func NewIncome(pub IncomePublisher) *Income {
	return &Income{pub: pub}
}

func (u *Income) Execute(ctx context.Context, amount float64) error {
	return u.pub.PublishIncome(ctx, amount)
}

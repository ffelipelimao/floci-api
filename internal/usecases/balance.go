package usecases

import "context"

type BalanceRepository interface {
	GetBalance(ctx context.Context) (float64, error)
}

type Balance struct {
	repo BalanceRepository
}

func NewBalance(repo BalanceRepository) *Balance {
	return &Balance{repo: repo}
}

func (u *Balance) Execute(ctx context.Context) (float64, error) {
	return u.repo.GetBalance(ctx)
}

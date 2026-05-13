package worker

import "context"

func (w *Worker) handleIncome(ctx context.Context, amount float64) error {
	return w.repo.SaveIncome(ctx, amount)
}

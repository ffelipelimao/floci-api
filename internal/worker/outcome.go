package worker

import "context"

func (w *Worker) handleOutcome(ctx context.Context, amount float64) error {
	return w.repo.SaveOutcome(ctx, amount)
}

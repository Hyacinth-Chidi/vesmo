package payments

import (
	"context"
	"log/slog"
	"time"
)

// Job intervals for the payments worker.
const (
	SweepEvery   = 5 * time.Minute
	ConsumeEvery = 5 * time.Minute
	VoidedEvery  = 6 * time.Hour
	ReportEvery  = 10 * time.Minute
)

// Worker runs the payment background jobs.
type Worker struct {
	Svc *Service
	Log *slog.Logger
}

type job struct {
	name  string
	every time.Duration
	fn    func(context.Context) error
}

func (w *Worker) jobs() []job {
	return []job{
		{"sweep pending payments", SweepEvery, w.Svc.SweepPending},
		{"consume play purchases", ConsumeEvery, w.Svc.ConsumePending},
		{"poll voided play purchases", VoidedEvery, w.Svc.PollVoided},
		{"report purchases to google", ReportEvery, w.Svc.ReportGoogle},
		{"fetch play orders", OrderEvery, w.Svc.FetchPlayOrders},
	}
}

// Run runs every job on its own ticker (first run immediately) until ctx ends.
func (w *Worker) Run(ctx context.Context) error {
	log := w.Log
	if log == nil {
		log = slog.Default()
	}
	jobs := w.jobs()
	done := make(chan struct{}, len(jobs))
	for _, j := range jobs {
		go func(j job) {
			defer func() { done <- struct{}{} }()
			t := time.NewTicker(j.every)
			defer t.Stop()
			for {
				if err := j.fn(ctx); err != nil && ctx.Err() == nil {
					log.ErrorContext(ctx, "payments: job failed", "job", j.name, "err", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-t.C:
				}
			}
		}(j)
	}
	for range jobs {
		<-done
	}
	return nil
}

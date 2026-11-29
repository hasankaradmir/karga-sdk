package api

import (
	"context"
	"slices"
	"time"
)

// PollEvents is WatchEvents over a Reader's Events: it sends the newest req.Limit operations
// (oldest first), then, every every, each one that began since and, once more, each one sent
// running when it has ended. It ends when ctx does (nil) or send or Events fails. A Backend can
// implement WatchEvents with it; MaxEvents bounds each look.
func PollEvents(ctx context.Context, r interface {
	Events(context.Context, EventsRequest) ([]Operation, error)
}, req EventsRequest, every time.Duration, send func(Operation) error) error {
	ops, err := r.Events(ctx, req)
	if err != nil {
		return err
	}
	running := map[int64]bool{}
	var last int64
	emit := func(ops []Operation) error {
		for _, op := range ops {
			if op.Status == OperationRunning {
				running[op.ID] = true
			} else {
				delete(running, op.ID)
			}
			last = max(last, op.ID)
			if err := send(op); err != nil {
				return err
			}
		}
		return nil
	}
	slices.Reverse(ops)
	if err := emit(ops); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(every):
		}
		// From the oldest one still running, so one look has both what began and what ended.
		after := last
		for id := range running {
			after = min(after, id-1)
		}
		more, err := r.Events(ctx, EventsRequest{Name: req.Name, AfterID: after, Limit: MaxEvents})
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		slices.Reverse(more)
		// Kept: what began since, and what was running and has ended.
		news := slices.DeleteFunc(more, func(op Operation) bool {
			ended := running[op.ID] && op.Status != OperationRunning
			return op.ID <= last && !ended
		})
		if err := emit(news); err != nil {
			return err
		}
	}
}

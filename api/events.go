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
	p := &pollState{running: map[int64]bool{}}
	slices.Reverse(ops)
	if err := p.emit(ops, send); err != nil {
		return err
	}
	for sleepCtx(ctx, every) {
		more, err := r.Events(ctx, EventsRequest{Name: req.Name, AfterID: p.after(), Limit: MaxEvents})
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		slices.Reverse(more)
		if err := p.emit(p.fresh(more), send); err != nil {
			return err
		}
	}
	return nil
}

// pollState is what PollEvents has sent: the operations sent running, and the newest id.
type pollState struct {
	running map[int64]bool
	last    int64
}

// emit sends ops, keeping track of those running and the newest id.
func (p *pollState) emit(ops []Operation, send func(Operation) error) error {
	for _, op := range ops {
		if op.Status == OperationRunning {
			p.running[op.ID] = true
		} else {
			delete(p.running, op.ID)
		}
		p.last = max(p.last, op.ID)
		if err := send(op); err != nil {
			return err
		}
	}
	return nil
}

// after is the id the next look starts after: from the oldest one still running, so one look has
// both what began and what ended.
func (p *pollState) after() int64 {
	after := p.last
	for id := range p.running {
		after = min(after, id-1)
	}
	return after
}

// fresh keeps of more what began since, and what was running and has ended.
func (p *pollState) fresh(more []Operation) []Operation {
	return slices.DeleteFunc(more, func(op Operation) bool {
		ended := p.running[op.ID] && op.Status != OperationRunning
		return op.ID <= p.last && !ended
	})
}

// sleepCtx waits d; it reports false when ctx ends first.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

package api

import (
	"context"
	"testing"
	"time"
)

type eventsFunc func(EventsRequest) ([]Operation, error)

func (f eventsFunc) Events(_ context.Context, req EventsRequest) ([]Operation, error) { return f(req) }

// PollEvents sends the newest first look oldest first, then what began since, and once more each
// one it sent running when it ends; it asks from the oldest one still running.
func TestPollEvents(t *testing.T) {
	op := func(id int64, st OperationStatus) Operation { return Operation{ID: id, Status: st} }
	turn := 0
	var asked []int64
	r := eventsFunc(func(req EventsRequest) ([]Operation, error) {
		turn++
		asked = append(asked, req.AfterID)
		switch turn {
		case 1:
			return []Operation{op(3, OperationSucceeded), op(2, OperationRunning), op(1, OperationSucceeded)}, nil
		case 2:
			return []Operation{op(5, OperationRunning), op(4, OperationSucceeded), op(3, OperationSucceeded), op(2, OperationRunning)}, nil
		default:
			return []Operation{op(5, OperationSucceeded), op(4, OperationSucceeded), op(3, OperationSucceeded), op(2, OperationFailed)}, nil
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var got []Operation
	err := PollEvents(ctx, r, EventsRequest{Limit: 3}, time.Millisecond, func(o Operation) error {
		got = append(got, o)
		if len(got) == 7 {
			cancel()
		}
		return nil
	})
	want := []Operation{op(1, OperationSucceeded), op(2, OperationRunning), op(3, OperationSucceeded), op(4, OperationSucceeded),
		op(5, OperationRunning), op(2, OperationFailed), op(5, OperationSucceeded)}
	if err != nil || len(got) != len(want) {
		t.Fatalf("got %v %v", got, err)
	}
	for i := range want {
		if got[i].ID != want[i].ID || got[i].Status != want[i].Status {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if asked[0] != 0 || asked[1] != 1 || asked[2] != 1 {
		t.Fatalf("asked after %v", asked)
	}
}

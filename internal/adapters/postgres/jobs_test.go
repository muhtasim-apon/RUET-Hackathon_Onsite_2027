package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"goldenhour/internal/adapters/postgres"
	"goldenhour/internal/adapters/postgres/pgtest"
)

const addJob = `INSERT INTO jobs (kind, group_key) VALUES ('work', $1)`

func TestDeadWorkersJobIsTakenAgain(t *testing.T) { // FA-06
	t.Parallel()
	ctx, db := context.Background(), pgtest.New(t)
	db.Exec(t, addJob, "a")
	dead, err := db.ClaimJob(ctx, time.Minute)
	if err != nil || dead == nil {
		t.Fatalf("claim: %v, %v", dead, err)
	}
	if again, _ := db.ClaimJob(ctx, time.Minute); again != nil {
		t.Fatal("a held job was given out twice")
	}
	db.Exec(t, `UPDATE jobs SET lease_until = now() - interval '1 second'`)
	next, err := db.ClaimJob(ctx, time.Minute)
	if err != nil || next == nil || next.Attempts != 2 {
		t.Fatalf("expired job was not taken again: %+v, %v", next, err)
	}
	if err := db.FinishJob(ctx, dead); !errors.Is(err, postgres.ErrLeaseLost) {
		t.Errorf("the old worker could still finish the job: %v", err)
	}
	if err := db.FinishJob(ctx, next); err != nil {
		t.Error(err)
	}
}

func TestOneGroupNeverOverlaps(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), pgtest.New(t)
	for i := range 12 {
		db.Exec(t, addJob, fmt.Sprintf("case-%d", i%3))
	}
	var mu sync.Mutex
	var claimed int
	var workers sync.WaitGroup
	for range 12 {
		workers.Go(func() {
			job, err := db.ClaimJob(ctx, time.Minute)
			if err != nil {
				t.Error(err)
			}
			if job != nil {
				mu.Lock()
				claimed++
				mu.Unlock()
			}
		})
	}
	workers.Wait()
	if claimed != 3 {
		t.Errorf("%d jobs ran at once, want one for each of 3 groups", claimed)
	}
}

func TestOpeningTwiceIsSafe(t *testing.T) {
	t.Parallel()
	db := pgtest.New(t)
	second, err := postgres.Open(context.Background(), db.URL)
	if err != nil {
		t.Fatal(err)
	}
	second.Close()
}

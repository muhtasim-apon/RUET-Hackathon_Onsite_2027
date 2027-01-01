package city_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"goldenhour/internal/adapters/city"
	"goldenhour/internal/fakecity"
)

func TestBurstStaysUnderTheRateLimit(t *testing.T) { // FA-07
	t.Parallel()
	fake := fakecity.New(t)
	fake.AddToInbox("R-1")
	client := city.NewClient(fake.URL, fake.Key)
	var callers sync.WaitGroup
	for range 25 {
		callers.Go(func() {
			if _, err := client.Inbox(context.Background(), "R-1", 0); err != nil {
				t.Error(err)
			}
		})
	}
	callers.Wait()
	if most := fake.BusiestSecond(); most > 10 {
		t.Errorf("%d requests in one second, the city allows 10", most)
	}
}

func TestSlowDownIsSentAgain(t *testing.T) {
	t.Parallel()
	fake := fakecity.New(t)
	fake.FailNext(fakecity.SlowDown)
	if err := city.NewClient(fake.URL, fake.Key).ConnectBank(context.Background(), "R-1", "BCB", "tok"); err != nil {
		t.Fatal(err)
	}
	if n := fake.Connected("R-1", "BCB"); n != 1 {
		t.Errorf("connected %d times, want 1", n)
	}
}

func TestFailuresAreToldApart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name             string
		err              error
		notDone, unknown bool
	}{
		{"bank down", &city.APIError{Status: 503, Code: "BANK_UNAVAILABLE"}, true, false},
		{"bank timeout", &city.APIError{Status: 504, Code: "BANK_TIMEOUT"}, false, true},
		{"strange server error", &city.APIError{Status: 502}, false, true},
		{"broken connection", errors.New("connection reset"), false, true},
		{"refused", &city.APIError{Status: 403, Code: "TOKEN_INVALID"}, false, false},
		{"success", nil, false, false},
	}
	for _, tt := range tests {
		if got := city.DidNotHappen(tt.err); got != tt.notDone {
			t.Errorf("%s: DidNotHappen = %v", tt.name, got)
		}
		if got := city.OutcomeUnknown(tt.err); got != tt.unknown {
			t.Errorf("%s: OutcomeUnknown = %v", tt.name, got)
		}
	}
}

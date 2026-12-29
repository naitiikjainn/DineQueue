package queue

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestConcurrentArrivals(t *testing.T) {
	for _, retry := range []bool{false, true} {
		t.Run(fmt.Sprintf("same_key=%t", retry), func(t *testing.T) {
			s := restaurant(t)
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			const requests = 50
			type result struct {
				party   Party
				created bool
				err     error
			}
			results := make(chan result, requests)
			start := make(chan struct{})
			for i := range requests {
				go func() {
					<-start
					key := fmt.Sprint(i)
					if retry {
						key = "same-request"
					}
					p, newVisit, err := s.Arrive(ctx, Arrival{"Riya", 2}, key)
					results <- result{p, newVisit, err}
				}()
			}
			close(start)
			visits := map[int64]bool{}
			created := 0
			for range requests {
				r := <-results
				if r.err != nil {
					t.Error(r.err)
					continue
				}
				visits[r.party.ID] = true
				if r.created {
					created++
				}
			}
			board, err := s.Board(ctx)
			if err != nil {
				t.Fatal(err)
			}
			seated := 0
			seen := map[int64]bool{}
			check := func(p Party) {
				if !visits[p.ID] || seen[p.ID] {
					t.Errorf("unexpected or duplicated party %d", p.ID)
				}
				seen[p.ID] = true
			}
			for _, table := range board.Tables {
				if table.Party != nil {
					check(*table.Party)
					seated++
				}
			}
			for _, p := range board.Waiting {
				check(p)
			}
			expected := requests
			if retry {
				expected = 1
			}
			if created != expected || len(visits) != expected || len(seen) != expected || seated != min(expected, 6) {
				t.Fatalf("created=%d unique=%d active=%d seated=%d", created, len(visits), len(seen), seated)
			}
			t.Logf("%d requests, %d created, %d seated, %d waiting", requests, created, seated, len(board.Waiting))
		})
	}
}

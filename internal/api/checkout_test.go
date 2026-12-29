package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/naitiikjainn/DineQueue/internal/queue"
	"github.com/naitiikjainn/DineQueue/internal/testdb"
)

// Two host devices send checkout for the same visit through separate servers.
// Exactly one must release table 6, even if a new party is seated there.
func TestConcurrentCheckout(t *testing.T) {
	ctx := t.Context()
	db := testdb.Pool(t)
	s, err := queue.New(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	var parties []queue.Party
	for _, name := range []string{"First", "Second", "Third"} {
		p, _, err := s.Arrive(ctx, queue.Arrival{Name: name, Size: 8}, "")
		if err != nil {
			t.Fatal(err)
		}
		parties = append(parties, p)
	}

	start := make(chan struct{})
	statuses := make(chan int, 2)
	for range 2 {
		server := httptest.NewServer(New(s))
		t.Cleanup(server.Close)
		go func() {
			<-start
			client := &http.Client{Timeout: 10 * time.Second}
			url := fmt.Sprintf("%s/api/parties/%d/complete", server.URL, parties[0].ID)
			resp, err := client.Post(url, "application/json", nil)
			if err != nil {
				t.Error(err)
				statuses <- 0
				return
			}
			resp.Body.Close()
			statuses <- resp.StatusCode
		}()
	}
	close(start)
	counts := map[int]int{}
	for range 2 {
		counts[<-statuses]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatalf("unexpected responses: %v", counts)
	}
	b, err := s.Board(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p := b.Tables[5].Party; p == nil || p.ID != parties[1].ID {
		t.Fatalf("wrong promotion: %v", p)
	}
	if len(b.Waiting) != 1 || b.Waiting[0].ID != parties[2].ID {
		t.Fatalf("unexpected queue: %v", b.Waiting)
	}
}

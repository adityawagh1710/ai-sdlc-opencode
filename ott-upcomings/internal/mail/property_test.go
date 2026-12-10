package mail

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// countingSender records every send attempt per subject and fails on demand.
type countingSender struct {
	fail      bool
	attempts  map[string]int
	delivered map[string]int
}

func (c *countingSender) Send(_ context.Context, m Message) error {
	c.attempts[m.Subject]++
	if c.fail {
		return errors.New("smtp: 451 try later")
	}
	c.delivered[m.Subject]++
	return nil
}

// For any mix of enqueues, delivery runs, temporary failures, crashes after a
// send and clock steps, no email is delivered twice and none is tried more than MaxAttempts times.
func TestPropertyOutboxSendsAtMostOnce(t *testing.T) {
	ctx := context.Background()
	rapid.Check(t, func(rt *rapid.T) {
		s := openStore(t)
		snd := &countingSender{attempts: map[string]int{}, delivered: map[string]int{}}
		now, next := t0, 0
		for range rapid.IntRange(1, 40).Draw(rt, "steps") {
			switch rapid.IntRange(0, 3).Draw(rt, "op") {
			case 0:
				m := Message{To: "asha@example.com", Subject: fmt.Sprint("m", next), Text: "x"}
				next++
				if err := Enqueue(ctx, s.Writer, m, KindLoginCode, 0, now); err != nil {
					rt.Fatal(err)
				}
			case 1:
				snd.fail = rapid.Bool().Draw(rt, "fail")
				if _, err := Deliver(ctx, s.Writer, snd, now, 10); err != nil {
					rt.Fatal(err)
				}
			case 2:
				rows, err := claim(ctx, s.Writer, now, 10)
				if err != nil {
					rt.Fatal(err)
				}
				snd.fail = false
				for _, c := range rows {
					if rapid.Bool().Draw(rt, "sent before crash") {
						_ = snd.Send(ctx, c.m)
					}
				}
			case 3:
				now = now.Add(time.Duration(rapid.IntRange(0, 40).Draw(rt, "minutes")) * time.Minute)
			}
		}
		for subject, n := range snd.delivered {
			if n > 1 {
				rt.Fatalf("%s delivered %d times", subject, n)
			}
		}
		for subject, n := range snd.attempts {
			if n > MaxAttempts {
				rt.Fatalf("%s tried %d times", subject, n)
			}
		}
	})
}

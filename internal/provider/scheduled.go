package provider

import "context"

// ScheduledSubmission binds a successful submission to the executor's own
// turn or client ID. A provider records it synchronously before Send returns.
// Capture the log position before dispatch so an immediate refusal is visible.
type ScheduledSubmission struct {
	Log              *EventLog
	Epoch            string
	After            int64
	TurnID, ClientID string
}

type scheduledSubmissionKey struct{}

func WithScheduledSubmission(ctx context.Context, submission *ScheduledSubmission) context.Context {
	return context.WithValue(ctx, scheduledSubmissionKey{}, submission)
}

func ScheduledSubmissionFrom(ctx context.Context) *ScheduledSubmission {
	s, _ := ctx.Value(scheduledSubmissionKey{}).(*ScheduledSubmission)
	return s
}

func (s *ScheduledSubmission) Begin(log *EventLog) {
	s.Log = log
	s.Epoch, s.After = log.Position()
}

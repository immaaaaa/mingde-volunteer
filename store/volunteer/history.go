package volunteer

import "time"

// HistoryRow is one external service interval.
type HistoryRow struct {
	Number, Name, Project, Witness, Title, Position string
	Start, End                                      time.Time
	Minutes                                         int
}

// HistoryPreview summarizes new credits without exposing personal data.
type HistoryPreview struct {
	Rows, Minutes, People, Skipped int
	Activities                     []string
}

package api

import (
	"net/http"
	"time"
)

// A report's period and read boundary. The period is [from, to), two RFC 3339 instants (the console resolves the
// calendar dates of its time zone). as_of, the read boundary, is the server time of the first answer; the console
// passes it back, so that every count, record page and phase figure of one report reads the same records: those
// whose event time is before min(to, as_of).

// Report bounds: the longest period, and the most records of one metric a period may hold (beyond: 422).
const (
	reportMaxDays    = 366
	reportMaxRecords = 20000
)

type reportPeriod struct{ From, To, AsOf time.Time }

// end is the period's exclusive end under the read boundary.
func (p reportPeriod) end() time.Time {
	if p.AsOf.Before(p.To) {
		return p.AsOf
	}
	return p.To
}

func (p reportPeriod) json(out map[string]any) map[string]any {
	out["from"], out["to"], out["as_of"] = stamp(p.From), stamp(p.To), stamp(p.AsOf)
	return out
}

// periodQuery reads from, to and as_of (now when absent, to the microsecond the database keeps), or says what is wrong.
func periodQuery(r *http.Request, now time.Time) (reportPeriod, string) {
	q := r.URL.Query()
	var p reportPeriod
	var err error
	if p.From, err = time.Parse(time.RFC3339Nano, q.Get("from")); err != nil {
		return p, "from must be an RFC 3339 time"
	}
	if p.To, err = time.Parse(time.RFC3339Nano, q.Get("to")); err != nil {
		return p, "to must be an RFC 3339 time"
	}
	if !p.To.After(p.From) || p.To.Sub(p.From) > reportMaxDays*24*time.Hour {
		return p, "to must be after from and at most 366 days later"
	}
	p.AsOf = now.UTC().Truncate(time.Microsecond)
	if s := q.Get("as_of"); s != "" {
		if p.AsOf, err = time.Parse(time.RFC3339Nano, s); err != nil || p.AsOf.After(now) {
			return p, "as_of must be an RFC 3339 time not in the future"
		}
	}
	return p, ""
}

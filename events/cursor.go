package events

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/standards-lab/go-messaging"
)

type position struct {
	created  time.Time
	sequence uint64
}

func (p position) String() string {
	return strconv.FormatInt(p.created.UnixNano(), 10) + ":" + strconv.FormatUint(p.sequence, 10)
}

func parsePosition(s string) (position, error) {
	created, seq, ok := strings.Cut(s, ":")
	if !ok {
		return position{}, malformed(s)
	}
	ns, err := strconv.ParseInt(created, 10, 64)
	if err != nil || ns <= 0 {
		return position{}, malformed(s)
	}
	n, err := strconv.ParseUint(seq, 10, 64)
	if err != nil {
		return position{}, malformed(s)
	}
	p := position{created: time.Unix(0, ns).UTC(), sequence: n}
	if p.String() != s {
		return position{}, malformed(s)
	}
	return p, nil
}

func malformed(s string) error {
	return fmt.Errorf("%w: %q is not <created>:<sequence>", ErrUnknownCursor, s)
}

func (p position) within(info messaging.StreamInfo) error {
	if !p.created.Equal(info.Created) {
		return fmt.Errorf("%w: %q was taken in a stream since recreated", ErrUnknownCursor, p)
	}
	if p.sequence > info.LastSequence {
		return fmt.Errorf("%w: %q is past the stream's last sequence, %d", ErrUnknownCursor, p, info.LastSequence)
	}
	return nil
}

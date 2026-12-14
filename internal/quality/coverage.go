package quality

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type Coverage struct {
	Total, Covered int64
}

func (c Coverage) Percent() float64 {
	if c.Total == 0 {
		return 0
	}
	return 100 * float64(c.Covered) / float64(c.Total)
}

// ReadCoverage counts statements, not source lines.
func ReadCoverage(r io.Reader) (overall, core Coverage, err error) {
	s := bufio.NewScanner(r)
	if !s.Scan() || s.Text() != "mode: atomic" {
		return overall, core, fmt.Errorf("expected atomic coverage profile")
	}
	seen := map[string]bool{}
	for s.Scan() {
		fields := strings.Fields(s.Text())
		if len(fields) != 3 || seen[fields[0]] {
			return overall, core, fmt.Errorf("invalid or duplicate coverage block: %q", s.Text())
		}
		seen[fields[0]] = true
		n, e := strconv.ParseInt(fields[1], 10, 64)
		count, e2 := strconv.ParseInt(fields[2], 10, 64)
		if e != nil || e2 != nil || n < 1 || count < 0 {
			return overall, core, fmt.Errorf("invalid coverage counts: %q", s.Text())
		}
		overall.Total += n
		isCore := strings.HasPrefix(fields[0], "github.com/samautomateai/gorobot/internal/syntax/")
		if isCore {
			core.Total += n
		}
		if count > 0 {
			overall.Covered += n
			if isCore {
				core.Covered += n
			}
		}
	}
	if err = s.Err(); err != nil {
		return
	}
	if overall.Total == 0 || core.Total == 0 {
		err = fmt.Errorf("missing overall or core coverage")
	}
	return
}

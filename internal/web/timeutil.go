package web

import (
	"strconv"
	"time"
)

func timeUnix(ts int64) time.Time {
	return time.Unix(ts, 0).In(shanghai)
}

func strconvFormat(n int64) string {
	return strconv.FormatInt(n, 10)
}

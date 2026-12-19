package api

import "fmt"

func digital(secs float64) string {
	s := int(secs)
	return fmt.Sprintf("%d:%02d", s/3600, s%3600/60)
}

func humanText(secs float64) string {
	s := int(secs)
	h, m := s/3600, s%3600/60
	switch {
	case h > 0:
		return fmt.Sprintf("%d hr%s %d min%s", h, plural(h), m, plural(m))
	case m > 0:
		return fmt.Sprintf("%d min%s", m, plural(m))
	default:
		return "0 mins"
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

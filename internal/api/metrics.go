package api

import (
	"crypto/subtle"
	"fmt"
	"io"
	"maps"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// metrics is a small Prometheus registry: request counts and latency per
// route, heartbeats taken in, and a few gauges read when scraped.
type metrics struct {
	start      time.Time
	heartbeats atomic.Int64
	busy       atomic.Int64 // requests turned away with 503
	mu         sync.Mutex
	requests   map[[3]string]int64 // method, route, status class
	latency    map[string]*histogram
}

var latencyBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}

type histogram struct {
	counts []int64 // one per bucket, then +Inf
	sum    float64
	n      int64
}

func newMetrics() *metrics {
	return &metrics{start: time.Now(), requests: map[[3]string]int64{}, latency: map[string]*histogram{}}
}

func (m *metrics) observe(method, route string, status int, d time.Duration) {
	if route == "" {
		route = "unmatched"
	} else if _, path, ok := strings.Cut(route, " "); ok {
		route = path // the method is its own label
	}
	switch method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
	default:
		method = "other" // visitors can make up methods, one entry each
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[[3]string{method, route, strconv.Itoa(status/100) + "xx"}]++
	h := m.latency[route]
	if h == nil {
		h = &histogram{counts: make([]int64, len(latencyBuckets)+1)}
		m.latency[route] = h
	}
	sec := d.Seconds()
	i, _ := slices.BinarySearch(latencyBuckets, sec)
	h.counts[i]++
	h.sum += sec
	h.n++
}

func (s *Server) metricsRoutes(mux *http.ServeMux) {
	if !s.cfg.Metrics {
		return
	}
	mux.HandleFunc("GET /metrics", s.serveMetrics)
}

func (s *Server) serveMetrics(w http.ResponseWriter, r *http.Request) {
	if want := s.cfg.MetricsToken; want != "" {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			writeErr(w, http.StatusUnauthorized, "metrics token required")
			return
		}
	} else if !fromThisMachine(r) {
		// Without a token, only something on this machine may read them:
		// a scraper next to the server, not a visitor through the proxy.
		writeErr(w, http.StatusUnauthorized, "metrics token required (set -metrics-token to read metrics from elsewhere)")
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	m := s.metrics
	gauge := func(name, help string, v float64) {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n%s %s\n", name, help, name, name, num(v))
	}

	fmt.Fprintf(w, "# HELP timecodin_build_info Build information.\n# TYPE timecodin_build_info gauge\ntimecodin_build_info{go_version=%q} 1\n", runtime.Version())
	gauge("timecodin_start_time_seconds", "When the server started, as a Unix time.", float64(m.start.Unix()))
	if n, err := s.store.UserCount(r.Context()); err == nil {
		gauge("timecodin_users", "Accounts on this server.", float64(n))
	}
	if n, err := s.store.DiskUsage(r.Context()); err == nil {
		gauge("timecodin_database_bytes", "Size of the database.", float64(n))
	}
	fmt.Fprintf(w, "# HELP timecodin_heartbeats_received_total Heartbeats stored since the server started.\n# TYPE timecodin_heartbeats_received_total counter\ntimecodin_heartbeats_received_total %d\n", m.heartbeats.Load())
	fmt.Fprintf(w, "# HELP timecodin_requests_refused_busy_total Requests turned away because the server was at its limit.\n# TYPE timecodin_requests_refused_busy_total counter\ntimecodin_requests_refused_busy_total %d\n", m.busy.Load())
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	gauge("go_goroutines", "Goroutines running.", float64(runtime.NumGoroutine()))
	gauge("go_memstats_heap_alloc_bytes", "Heap bytes in use.", float64(ms.HeapAlloc))

	m.mu.Lock()
	defer m.mu.Unlock()
	io.WriteString(w, "# HELP timecodin_http_requests_total HTTP requests by route and status class.\n# TYPE timecodin_http_requests_total counter\n")
	keys := slices.SortedFunc(maps.Keys(m.requests), func(a, b [3]string) int { return strings.Compare(a[1]+a[0]+a[2], b[1]+b[0]+b[2]) })
	for _, k := range keys {
		fmt.Fprintf(w, "timecodin_http_requests_total{method=%q,route=%q,code=%q} %d\n", k[0], k[1], k[2], m.requests[k])
	}
	io.WriteString(w, "# HELP timecodin_http_request_duration_seconds HTTP request latency by route.\n# TYPE timecodin_http_request_duration_seconds histogram\n")
	for _, route := range slices.Sorted(maps.Keys(m.latency)) {
		h := m.latency[route]
		var cum int64
		for i, le := range latencyBuckets {
			cum += h.counts[i]
			fmt.Fprintf(w, "timecodin_http_request_duration_seconds_bucket{route=%q,le=%q} %d\n", route, num(le), cum)
		}
		fmt.Fprintf(w, "timecodin_http_request_duration_seconds_bucket{route=%q,le=\"+Inf\"} %d\n", route, h.n)
		fmt.Fprintf(w, "timecodin_http_request_duration_seconds_sum{route=%q} %s\n", route, num(h.sum))
		fmt.Fprintf(w, "timecodin_http_request_duration_seconds_count{route=%q} %d\n", route, h.n)
	}
}

func num(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

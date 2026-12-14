package observability

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Metrics provides lock-free atomic counters for HTTP, outbox, and background worker telemetry.
var Metrics = &metricsRegistry{}

type metricsRegistry struct {
	HTTPRequestsTotal   atomic.Int64
	HTTPRequests2xx     atomic.Int64
	HTTPRequests4xx     atomic.Int64
	HTTPRequests5xx     atomic.Int64
	HTTPDurationMsTotal atomic.Int64
	OutboxRelayedTotal  atomic.Int64
	OutboxErrorsTotal   atomic.Int64
	WorkerTasksTotal    atomic.Int64
	WorkerErrorsTotal   atomic.Int64
}

// RecordHTTP records an HTTP request status code and latency in milliseconds.
func (m *metricsRegistry) RecordHTTP(status int, durationMs int64) {
	m.HTTPRequestsTotal.Add(1)
	m.HTTPDurationMsTotal.Add(durationMs)
	switch {
	case status >= 500:
		m.HTTPRequests5xx.Add(1)
	case status >= 400:
		m.HTTPRequests4xx.Add(1)
	default:
		m.HTTPRequests2xx.Add(1)
	}
}

// RenderPrometheus formats all counters in Prometheus text exposition format (0.0.4).
func (m *metricsRegistry) RenderPrometheus() string {
	var b strings.Builder
	b.WriteString("# HELP app_http_requests_total Total HTTP requests handled.\n")
	b.WriteString("# TYPE app_http_requests_total counter\n")
	fmt.Fprintf(&b, "app_http_requests_total %d\n", m.HTTPRequestsTotal.Load())

	b.WriteString("# HELP app_http_requests_by_class_total HTTP requests grouped by status class.\n")
	b.WriteString("# TYPE app_http_requests_by_class_total counter\n")
	fmt.Fprintf(&b, "app_http_requests_by_class_total{class=\"2xx\"} %d\n", m.HTTPRequests2xx.Load())
	fmt.Fprintf(&b, "app_http_requests_by_class_total{class=\"4xx\"} %d\n", m.HTTPRequests4xx.Load())
	fmt.Fprintf(&b, "app_http_requests_by_class_total{class=\"5xx\"} %d\n", m.HTTPRequests5xx.Load())

	b.WriteString("# HELP app_http_request_duration_ms_sum Cumulative HTTP request duration in milliseconds.\n")
	b.WriteString("# TYPE app_http_request_duration_ms_sum counter\n")
	fmt.Fprintf(&b, "app_http_request_duration_ms_sum %d\n", m.HTTPDurationMsTotal.Load())

	b.WriteString("# HELP app_outbox_relayed_total Total outbox events relayed to worker queue.\n")
	b.WriteString("# TYPE app_outbox_relayed_total counter\n")
	fmt.Fprintf(&b, "app_outbox_relayed_total %d\n", m.OutboxRelayedTotal.Load())

	b.WriteString("# HELP app_outbox_errors_total Total outbox relay errors.\n")
	b.WriteString("# TYPE app_outbox_errors_total counter\n")
	fmt.Fprintf(&b, "app_outbox_errors_total %d\n", m.OutboxErrorsTotal.Load())

	b.WriteString("# HELP app_worker_tasks_total Total background worker tasks executed.\n")
	b.WriteString("# TYPE app_worker_tasks_total counter\n")
	fmt.Fprintf(&b, "app_worker_tasks_total %d\n", m.WorkerTasksTotal.Load())

	b.WriteString("# HELP app_worker_errors_total Total background worker task errors.\n")
	b.WriteString("# TYPE app_worker_errors_total counter\n")
	fmt.Fprintf(&b, "app_worker_errors_total %d\n", m.WorkerErrorsTotal.Load())

	return b.String()
}

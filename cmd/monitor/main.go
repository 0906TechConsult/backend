// Package main runs the standalone platform monitoring probe agent.
package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/repository/postgres"
)

type monitorEvent struct {
	EventType    string  `json:"event_type"`
	PlatformID   string  `json:"platform_id"`
	Severity     string  `json:"severity,omitempty"`
	Title        string  `json:"title,omitempty"`
	Reason       string  `json:"reason,omitempty"`
	UptimePct    float64 `json:"uptime_pct"`
	AvgLatencyMs int     `json:"avg_latency_ms"`
	P95LatencyMs int     `json:"p95_latency_ms"`
	ChecksTotal  int     `json:"checks_total"`
	ChecksFailed int     `json:"checks_failed"`
	SSLExpiresAt string  `json:"ssl_expires_at,omitempty"`
}

func signMonitorPayload(secret, ts string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(ts + "."))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func classifyProbeStatus(statusCode int, probeErr error, latencyMs int) (ok bool, severity, reason string) {
	if probeErr != nil {
		return false, "P1", fmt.Sprintf("probe failed: %v", probeErr)
	}
	if statusCode >= 500 || statusCode == 0 {
		return false, "P1", fmt.Sprintf("unexpected HTTP %d response", statusCode)
	}
	if statusCode >= 400 {
		return false, "P2", fmt.Sprintf("HTTP %d client error on health check", statusCode)
	}
	if latencyMs > 4000 {
		return true, "P3", fmt.Sprintf("elevated latency (%dms)", latencyMs)
	}
	return true, "", ""
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "monitor config error: %v\n", err)
		os.Exit(1)
	}

	log := observability.NewLogger(cfg.Log.Level, cfg.Log.Format, "0906-monitor", cfg.App.Env, cfg.App.Version)
	secret := strings.TrimSpace(cfg.Webhooks.MonitorSecret)
	if secret == "" {
		log.Error("MONITOR_WEBHOOK_SECRET is required for cmd/monitor")
		os.Exit(1)
	}

	apiURL := strings.TrimSpace(os.Getenv("MONITOR_API_URL"))
	if apiURL == "" {
		apiURL = "http://api:8080/api/v1/internal/monitor/events"
	}

	tickSec := 60
	if raw := strings.TrimSpace(os.Getenv("MONITOR_TICK_SEC")); raw != "" {
		if parsed, parseErr := strconv.Atoi(raw); parseErr == nil && parsed >= 15 {
			tickSec = parsed
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.DB)
	if err != nil {
		log.Error("monitor postgres connect failed", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()
	store := postgres.NewStore(pool)

	httpClient := &http.Client{Timeout: 10 * time.Second}
	log.Info("0906 software monitor microservice started",
		slog.String("api_url", apiURL),
		slog.Int("tick_sec", tickSec),
	)

	runCycle := func() {
		platforms, err := store.ListManagedPlatforms(ctx)
		if err != nil {
			log.Warn("failed to list managed platforms", slog.String("error", err.Error()))
			return
		}
		if len(platforms) == 0 {
			return
		}

		sem := make(chan struct{}, 8)
		var wg sync.WaitGroup
		for _, p := range platforms {
			if p.Status == domain.PlatformMaintenance {
				continue
			}
			wg.Add(1)
			go func(plat domain.ManagedPlatform) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				targetURL := strings.TrimRight(plat.BaseURL, "/") + "/" + strings.TrimLeft(plat.HealthPath, "/")
				start := time.Now()
				req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
				if reqErr != nil {
					emitEvent(ctx, httpClient, apiURL, secret, log, monitorEvent{
						EventType:    "platform.down",
						PlatformID:   plat.ID,
						Severity:     "P1",
						Title:        fmt.Sprintf("%s unreachable", plat.ClientName),
						Reason:       reqErr.Error(),
						ChecksTotal:  1,
						ChecksFailed: 1,
					})
					return
				}
				req.Header.Set("User-Agent", "0906-Monitor/1.0")

				resp, doErr := httpClient.Do(req)
				latencyMs := int(time.Since(start).Milliseconds())
				statusCode := 0
				sslExpires := ""
				if resp != nil {
					statusCode = resp.StatusCode
					if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
						sslExpires = resp.TLS.PeerCertificates[0].NotAfter.UTC().Format(time.RFC3339)
					}
					_ = resp.Body.Close()
				}

				ok, sev, reason := classifyProbeStatus(statusCode, doErr, latencyMs)
				if !ok && plat.Status != domain.PlatformDown {
					emitEvent(ctx, httpClient, apiURL, secret, log, monitorEvent{
						EventType:    "platform.down",
						PlatformID:   plat.ID,
						Severity:     sev,
						Title:        fmt.Sprintf("%s health check failed", plat.ClientName),
						Reason:       reason,
						UptimePct:    0,
						AvgLatencyMs: latencyMs,
						P95LatencyMs: latencyMs,
						ChecksTotal:  1,
						ChecksFailed: 1,
						SSLExpiresAt: sslExpires,
					})
					return
				}

				if ok && plat.Status == domain.PlatformDown {
					emitEvent(ctx, httpClient, apiURL, secret, log, monitorEvent{
						EventType:    "platform.recovered",
						PlatformID:   plat.ID,
						Title:        fmt.Sprintf("%s recovered", plat.ClientName),
						UptimePct:    100,
						AvgLatencyMs: latencyMs,
						P95LatencyMs: latencyMs,
						ChecksTotal:  1,
						ChecksFailed: 0,
						SSLExpiresAt: sslExpires,
					})
					return
				}

				uptime := 100.0
				failed := 0
				if !ok {
					uptime = 0
					failed = 1
				}
				emitEvent(ctx, httpClient, apiURL, secret, log, monitorEvent{
					EventType:    "platform.metrics",
					PlatformID:   plat.ID,
					UptimePct:    uptime,
					AvgLatencyMs: latencyMs,
					P95LatencyMs: latencyMs,
					ChecksTotal:  1,
					ChecksFailed: failed,
					SSLExpiresAt: sslExpires,
				})
			}(p)
		}
		wg.Wait()
	}

	runCycle()
	ticker := time.NewTicker(time.Duration(tickSec) * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Info("0906 software monitor shutting down")
			return
		case <-ticker.C:
			runCycle()
		}
	}
}

func emitEvent(ctx context.Context, client *http.Client, apiURL, secret string, log *slog.Logger, ev monitorEvent) {
	body, err := json.Marshal(ev)
	if err != nil {
		return
	}
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	sig := signMonitorPayload(secret, ts, body)

	// #nosec G704 -- apiURL is operator-configured via MONITOR_API_URL
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Monitor-Timestamp", ts)
	req.Header.Set("X-Monitor-Signature", sig)

	// #nosec G704 -- apiURL is operator-configured via MONITOR_API_URL
	resp, err := client.Do(req)
	if err != nil {
		log.Warn("failed to deliver monitor webhook", slog.String("platform_id", ev.PlatformID), slog.String("error", err.Error()))
		return
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		log.Warn("monitor webhook rejected", slog.String("platform_id", ev.PlatformID), slog.Int("status", resp.StatusCode))
	}
}

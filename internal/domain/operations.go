package domain

import (
	"encoding/json"
	"time"
)

type PlatformStatus string

const (
	PlatformHealthy     PlatformStatus = "healthy"
	PlatformDegraded    PlatformStatus = "degraded"
	PlatformDown        PlatformStatus = "down"
	PlatformMaintenance PlatformStatus = "maintenance"
)

type ManagedPlatform struct {
	ID                  string          `json:"id"`
	ClientName          string          `json:"client_name"`
	ProjectID           *string         `json:"project_id,omitempty"`
	BaseURL             string          `json:"base_url"`
	HealthPath          string          `json:"health_path"`
	ProbeIntervalSec    int             `json:"probe_interval_sec"`
	TelemetrySecretHash string          `json:"-"`
	PortalTokenHash     string          `json:"-"`
	AlertEmails         json.RawMessage `json:"alert_emails"`
	Status              PlatformStatus  `json:"status"`
	LastCheckedAt       *time.Time      `json:"last_checked_at,omitempty"`
	LastUptimePct       float64         `json:"last_uptime_pct"`
	SSLExpiresAt        *time.Time      `json:"ssl_expires_at,omitempty"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
}

type SubscriptionPlan struct {
	ID              string          `json:"id"`
	Slug            string          `json:"slug"`
	Name            string          `json:"name"`
	Currency        string          `json:"currency"`
	AmountCents     int64           `json:"amount_cents"`
	BillingInterval string          `json:"billing_interval"`
	Features        json.RawMessage `json:"features"`
	IsActive        bool            `json:"is_active"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type SubscriptionStatus string

const (
	SubActive      SubscriptionStatus = "active"
	SubPastDue     SubscriptionStatus = "past_due"
	SubGracePeriod SubscriptionStatus = "grace_period"
	SubPaused      SubscriptionStatus = "paused"
	SubCanceled    SubscriptionStatus = "canceled"
	SubTrialing    SubscriptionStatus = "trialing"
)

type ClientSubscription struct {
	ID                     string             `json:"id"`
	ClientName             string             `json:"client_name"`
	ClientEmail            string             `json:"client_email"`
	PlanID                 *string            `json:"plan_id,omitempty"`
	PlatformID             *string            `json:"platform_id,omitempty"`
	Gateway                string             `json:"gateway"`
	ExternalSubscriptionID string             `json:"external_subscription_id,omitempty"`
	Status                 SubscriptionStatus `json:"status"`
	DunningStep            int                `json:"dunning_step"`
	DunningNextAt          *time.Time         `json:"dunning_next_at,omitempty"`
	EnabledFeatures        json.RawMessage    `json:"enabled_features"`
	CurrentPeriodStart     time.Time          `json:"current_period_start"`
	CurrentPeriodEnd       time.Time          `json:"current_period_end"`
	CreatedAt              time.Time          `json:"created_at"`
	UpdatedAt              time.Time          `json:"updated_at"`
}

type IncidentSeverity string

const (
	SeverityP1 IncidentSeverity = "P1"
	SeverityP2 IncidentSeverity = "P2"
	SeverityP3 IncidentSeverity = "P3"
)

type IncidentStatus string

const (
	IncidentOpen          IncidentStatus = "open"
	IncidentInvestigating IncidentStatus = "investigating"
	IncidentResolved      IncidentStatus = "resolved"
)

type IncidentTicket struct {
	ID               string           `json:"id"`
	TicketNumber     string           `json:"ticket_number"`
	PlatformID       string           `json:"platform_id"`
	Severity         IncidentSeverity `json:"severity"`
	Status           IncidentStatus   `json:"status"`
	Title            string           `json:"title"`
	Reason           string           `json:"reason"`
	DetectedAt       time.Time        `json:"detected_at"`
	ResolvedAt       *time.Time       `json:"resolved_at,omitempty"`
	ClientNotifiedAt *time.Time       `json:"client_notified_at,omitempty"`
	CreatedAt        time.Time        `json:"created_at"`
	UpdatedAt        time.Time        `json:"updated_at"`
}

type EngineeringWorkLog struct {
	ID              string    `json:"id"`
	PlatformID      string    `json:"platform_id"`
	IncidentID      *string   `json:"incident_id,omitempty"`
	Source          string    `json:"source"`
	Category        string    `json:"category"`
	Title           string    `json:"title"`
	ImpactSummary   string    `json:"impact_summary"`
	HoursSpent      float64   `json:"hours_spent"`
	CommitSHA       string    `json:"-"`
	PerformedBy     string    `json:"performed_by,omitempty"`
	IsClientVisible bool      `json:"is_client_visible"`
	CreatedAt       time.Time `json:"created_at"`
}

type PlatformMetricsDaily struct {
	ID               string    `json:"id"`
	PlatformID       string    `json:"platform_id"`
	MetricDate       time.Time `json:"metric_date"`
	UptimePct        float64   `json:"uptime_pct"`
	AvgLatencyMs     int       `json:"avg_latency_ms"`
	P95LatencyMs     int       `json:"p95_latency_ms"`
	ChecksTotal      int       `json:"checks_total"`
	ChecksFailed     int       `json:"checks_failed"`
	DBStorageMB      float64   `json:"db_storage_mb"`
	MediaStorageMB   float64   `json:"media_storage_mb"`
	BandwidthGB      float64   `json:"bandwidth_gb"`
	RequestsServed   int64     `json:"requests_served"`
	BackupsCompleted int       `json:"backups_completed"`
	EmailsSent       int       `json:"emails_sent"`
	TicketsResolved  int       `json:"tickets_resolved"`
	EngineeringHours float64   `json:"engineering_hours"`
}

// ClientReportSummary presents plain-English business & resource-value metrics for clients.
type ClientReportSummary struct {
	PeriodLabel          string   `json:"period_label"`
	AvailabilityPct      float64  `json:"availability_pct"`
	ServiceStatusLabel   string   `json:"service_status_label"`
	DatabaseStorageMB    float64  `json:"database_storage_mb"`
	MediaStorageMB       float64  `json:"media_storage_mb"`
	DataConsumedGB       float64  `json:"data_consumed_gb"`
	CustomerRequests     int64    `json:"customer_requests_served"`
	BackupsCompleted     int      `json:"daily_backups_completed"`
	EmailsDelivered      int      `json:"emails_delivered"`
	IncidentsResolved    int      `json:"incidents_resolved"`
	EngineeringCareHours float64  `json:"engineering_care_hours"`
	KeyImprovements      []string `json:"key_improvements"`
}

type ClientReport struct {
	ID          string              `json:"id"`
	ClientName  string              `json:"client_name"`
	ClientEmail string              `json:"client_email"`
	PlatformID  string              `json:"platform_id"`
	PeriodStart time.Time           `json:"period_start"`
	PeriodEnd   time.Time           `json:"period_end"`
	Summary     ClientReportSummary `json:"summary"`
	PDFS3Key    string              `json:"pdf_s3_key,omitempty"`
	SentAt      *time.Time          `json:"sent_at,omitempty"`
	CreatedAt   time.Time           `json:"created_at"`
}

// ClientPortalStatus is the plain-English payload served on the tokenized Client Transparency Portal.
type ClientPortalStatus struct {
	ClientName         string               `json:"client_name"`
	PlatformURL        string               `json:"platform_url"`
	Status             PlatformStatus       `json:"status"`
	StatusSummary      string               `json:"status_summary"`
	Availability30Day  float64              `json:"availability_30_day_pct"`
	Summary30Day       ClientReportSummary  `json:"summary_30_day"`
	ActiveSubscription *ClientSubscription  `json:"active_subscription,omitempty"`
	RecentIncidents    []IncidentTicket     `json:"recent_incidents"`
	RecentCareUpdates  []EngineeringWorkLog `json:"recent_care_updates"`
	RecentReports      []ClientReport       `json:"recent_reports"`
}

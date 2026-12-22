// Package worker executes Asynq background jobs, outbox relay, and scheduled maintenance.
package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log/slog"
	"time"

	"github.com/0906TechConsult/backend/internal/config"
	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/infrastructure/mailer"
	"github.com/0906TechConsult/backend/internal/infrastructure/s3"
	"github.com/0906TechConsult/backend/internal/observability"
	"github.com/0906TechConsult/backend/internal/repository/postgres"
	"github.com/0906TechConsult/backend/internal/security"
	"github.com/hibiken/asynq"
)

// Background Asynq task identifiers.
const (
	TaskSendInquiryEmails     = "email:inquiry_submitted"
	TaskSendCampaignEmails    = "email:campaign_send"
	TaskSendOnboardingWelcome = "email:onboarding_activated"
	TaskPlatformDown          = "email:platform_down"
	TaskPlatformRecovered     = "email:platform_recovered"
)

// Runner manages both the Asynq task server and the PostgreSQL Outbox relay.
type Runner struct {
	cfg    *config.Config
	store  *postgres.Store
	mailer mailer.Mailer
	s3     *s3.Client
	client *asynq.Client
	server *asynq.Server
	log    *slog.Logger
}

// NewRunner constructs a background Runner for Asynq tasks, outbox relay, and scheduled maintenance.
func NewRunner(cfg *config.Config, store *postgres.Store, m mailer.Mailer, s3Client *s3.Client, log *slog.Logger) *Runner {
	redisOpt := asynq.RedisClientOpt{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	}

	client := asynq.NewClient(redisOpt)
	server := asynq.NewServer(redisOpt, asynq.Config{
		Concurrency: 10,
		Queues: map[string]int{
			"critical": 6,
			"default":  3,
			"low":      1,
		},
	})

	return &Runner{
		cfg:    cfg,
		store:  store,
		mailer: m,
		s3:     s3Client,
		client: client,
		server: server,
		log:    log,
	}
}

// Start runs the Asynq server, Outbox Relay, and S3 stale-attachment cleanup until ctx is canceled.
func (r *Runner) Start(ctx context.Context) error {
	mux := asynq.NewServeMux()
	mux.HandleFunc(TaskSendInquiryEmails, r.handleInquirySubmitted)
	mux.HandleFunc(TaskSendCampaignEmails, r.handleCampaignSend)
	mux.HandleFunc(TaskSendOnboardingWelcome, r.handleOnboardingActivated)
	mux.HandleFunc(TaskPlatformDown, r.handlePlatformDown)
	mux.HandleFunc(TaskPlatformRecovered, r.handlePlatformRecovered)

	errCh := make(chan error, 1)
	go func() {
		if err := r.server.Run(mux); err != nil {
			errCh <- err
		}
	}()

	outboxTicker := time.NewTicker(2 * time.Second)
	defer outboxTicker.Stop()

	cleanupTicker := time.NewTicker(15 * time.Minute)
	defer cleanupTicker.Stop()

	overdueTicker := time.NewTicker(1 * time.Hour)
	defer overdueTicker.Stop()

	// Run overdue check immediately on startup.
	r.markOverdueInvoices(ctx)

	r.log.Info("worker started")
	for {
		select {
		case <-ctx.Done():
			r.log.Info("worker shutting down gracefully")
			r.server.Shutdown()
			_ = r.client.Close()
			return nil
		case err := <-errCh:
			return fmt.Errorf("asynq server error: %w", err)
		case <-outboxTicker.C:
			tickCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			r.relayOutbox(tickCtx)
			cancel()
		case <-cleanupTicker.C:
			tickCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			r.cleanupStaleAttachments(tickCtx)
			cancel()
		case <-overdueTicker.C:
			tickCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			r.markOverdueInvoices(tickCtx)
			r.processSubscriptionDunning(tickCtx)
			cancel()
		}
	}
}

func (r *Runner) markOverdueInvoices(ctx context.Context) {
	count, err := r.store.MarkOverdueFinancialRecords(ctx)
	if err != nil {
		r.log.Warn("failed to mark overdue financial records", slog.String("error", err.Error()))
		return
	}
	if count > 0 {
		r.log.Info("marked overdue financial records", slog.Int64("count", count))
	}
}

func (r *Runner) cleanupStaleAttachments(ctx context.Context) {
	if r.s3 == nil {
		return
	}
	items, err := r.store.ListStalePendingAttachments(ctx, 50)
	if err != nil {
		r.log.Warn("failed to list stale attachments", slog.String("error", err.Error()))
		return
	}
	for _, att := range items {
		_ = r.s3.DeleteObject(ctx, att.S3Key)
		if err := r.store.MarkAttachmentDeleted(ctx, att.ID); err != nil {
			r.log.Warn("failed to mark stale attachment deleted", slog.String("attachment_id", att.ID), slog.String("error", err.Error()))
		}
	}
	if len(items) > 0 {
		r.log.Info("cleaned up stale pending attachments", slog.Int("count", len(items)))
	}
}

func (r *Runner) relayOutbox(ctx context.Context) {
	events, err := r.store.ClaimPendingOutboxEvents(ctx, 20)
	if err != nil {
		r.log.Error("failed to claim outbox events", slog.String("error", err.Error()))
		return
	}

	for _, ev := range events {
		var task *asynq.Task
		switch ev.EventType {
		case "inquiry.submitted":
			task = asynq.NewTask(TaskSendInquiryEmails, ev.Payload, asynq.MaxRetry(5), asynq.Queue("critical"))
		case "campaign.queued":
			task = asynq.NewTask(TaskSendCampaignEmails, ev.Payload, asynq.MaxRetry(3), asynq.Queue("default"))
		case "onboarding.activated":
			task = asynq.NewTask(TaskSendOnboardingWelcome, ev.Payload, asynq.MaxRetry(3), asynq.Queue("default"))
		case "platform.down":
			task = asynq.NewTask(TaskPlatformDown, ev.Payload, asynq.MaxRetry(5), asynq.Queue("critical"))
		case "platform.recovered":
			task = asynq.NewTask(TaskPlatformRecovered, ev.Payload, asynq.MaxRetry(5), asynq.Queue("critical"))
		}

		if task != nil {
			if _, err := r.client.EnqueueContext(ctx, task); err != nil {
				observability.Metrics.OutboxErrorsTotal.Add(1)
				r.log.Warn("failed to enqueue outbox task, scheduling retry",
					slog.String("outbox_id", ev.ID),
					slog.String("event_type", ev.EventType),
					slog.String("error", err.Error()),
				)
				_ = r.store.MarkOutboxRetry(ctx, ev.ID, ev.Attempts+1)
				continue
			}
			observability.Metrics.OutboxRelayedTotal.Add(1)
		}
		if err := r.store.MarkOutboxProcessed(ctx, ev.ID); err != nil {
			r.log.Error("failed to mark outbox processed", slog.String("outbox_id", ev.ID), slog.String("error", err.Error()))
		}
	}
}

func (r *Runner) handleInquirySubmitted(ctx context.Context, t *asynq.Task) error {
	var inq domain.Inquiry
	if err := json.Unmarshal(t.Payload(), &inq); err != nil {
		return fmt.Errorf("unmarshal inquiry payload: %w", err)
	}
	if plain, err := security.DecryptAESGCM(r.cfg.Security.EncryptionKey, inq.Message); err == nil {
		inq.Message = string(plain)
	}

	branding, err := r.store.GetEmailBranding(ctx)
	if err != nil {
		r.log.Warn("failed to load email branding, using defaults", slog.String("error", err.Error()))
	}

	ackHTML, err := mailer.RenderInquiryAckWithBranding(inq, branding)
	if err != nil {
		return fmt.Errorf("render ack email: %w", err)
	}
	if err := r.mailer.Send(ctx, mailer.Message{
		To:      inq.Email,
		Subject: "We received your inquiry — 0906 Technologies",
		HTML:    ackHTML,
	}); err != nil {
		return fmt.Errorf("send ack email: %w", err)
	}

	teamHTML, err := mailer.RenderTeamAlert(inq)
	if err != nil {
		return fmt.Errorf("render team email: %w", err)
	}
	if err := r.mailer.Send(ctx, mailer.Message{
		To:      r.cfg.Email.TeamInbox,
		Subject: fmt.Sprintf("[New %s Inquiry] %s", inq.InquiryType, inq.FullName),
		HTML:    teamHTML,
	}); err != nil {
		return fmt.Errorf("send team email: %w", err)
	}

	observability.Metrics.WorkerTasksTotal.Add(1)
	r.log.Info("processed inquiry notification emails", slog.String("inquiry_id", inq.ID))
	return nil
}

func (r *Runner) handleCampaignSend(ctx context.Context, t *asynq.Task) error {
	observability.Metrics.WorkerTasksTotal.Add(1)
	var c domain.EmailCampaign
	if err := json.Unmarshal(t.Payload(), &c); err != nil {
		observability.Metrics.WorkerErrorsTotal.Add(1)
		return fmt.Errorf("unmarshal campaign payload: %w", err)
	}

	recipients, err := r.store.ListMarketingRecipients(ctx, c.AudienceSegment)
	if err != nil {
		observability.Metrics.WorkerErrorsTotal.Add(1)
		return err
	}

	delivered := 0
	for _, addr := range recipients {
		if sendErr := r.mailer.Send(ctx, mailer.Message{
			To:      addr,
			Subject: c.Subject,
			HTML:    c.BodyHTML,
		}); sendErr == nil {
			delivered++
		} else {
			r.log.Warn("campaign recipient send failed", slog.String("campaign_id", c.ID), slog.String("error", sendErr.Error()))
		}
	}

	status := "sent"
	if len(recipients) > 0 && delivered == 0 {
		status = "failed"
	}
	if err := r.store.UpdateEmailCampaignDelivery(ctx, c.ID, delivered, status); err != nil {
		observability.Metrics.WorkerErrorsTotal.Add(1)
		return err
	}
	r.log.Info("processed email campaign", slog.String("campaign_id", c.ID), slog.Int("delivered", delivered), slog.String("status", status))
	return nil
}

func (r *Runner) handleOnboardingActivated(ctx context.Context, t *asynq.Task) error {
	observability.Metrics.WorkerTasksTotal.Add(1)
	var ob domain.ClientOnboarding
	if err := json.Unmarshal(t.Payload(), &ob); err != nil {
		observability.Metrics.WorkerErrorsTotal.Add(1)
		return fmt.Errorf("unmarshal onboarding payload: %w", err)
	}

	welcomeHTML := fmt.Sprintf(
		"<p>Hello %s,</p><p>Your onboarding workspace for <strong>%s</strong> is now <strong>active</strong> with 0906 Technologies. Our delivery team will follow up with your kickoff schedule.</p>",
		html.EscapeString(ob.ContactName),
		html.EscapeString(ob.CompanyName),
	)
	if err := r.mailer.Send(ctx, mailer.Message{
		To:      ob.ContactEmail,
		Subject: fmt.Sprintf("Welcome to 0906 Technologies — %s Workspace Active", ob.CompanyName),
		HTML:    welcomeHTML,
	}); err != nil {
		observability.Metrics.WorkerErrorsTotal.Add(1)
		return fmt.Errorf("send onboarding welcome email: %w", err)
	}
	r.log.Info("sent onboarding welcome email", slog.String("onboarding_id", ob.ID))
	return nil
}

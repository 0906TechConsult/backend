package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/infrastructure/mailer"
	"github.com/hibiken/asynq"
)

func (r *Runner) handlePlatformDown(ctx context.Context, t *asynq.Task) error {
	var ev struct {
		Ticket      domain.IncidentTicket `json:"ticket"`
		ClientName  string                `json:"client_name"`
		BaseURL     string                `json:"base_url"`
		AlertEmails []string              `json:"alert_emails"`
	}
	if err := json.Unmarshal(t.Payload(), &ev); err != nil {
		return fmt.Errorf("unmarshal platform.down payload: %w", err)
	}

	subject := fmt.Sprintf("[%s] Service Interruption Notice — %s", ev.Ticket.TicketNumber, ev.ClientName)
	html := fmt.Sprintf(
		"<h2>Service Interruption Notice (%s)</h2><p>Hello %s,</p><p>Our automated monitoring detected a temporary interruption on <strong>%s</strong>.</p><p><strong>Reason:</strong> %s</p><p>Our engineering team has been alerted and is actively working to restore service. You will receive an automatic confirmation as soon as service is restored.</p>",
		ev.Ticket.TicketNumber, ev.ClientName, ev.BaseURL, ev.Ticket.Reason,
	)

	// Notify internal engineering inbox
	if err := r.mailer.Send(ctx, mailer.Message{
		To:      r.cfg.Email.TeamInbox,
		Subject: subject,
		HTML:    html,
	}); err != nil {
		return err
	}

	// Automatically notify client alert recipients
	for _, recipient := range ev.AlertEmails {
		if recipient == "" {
			continue
		}
		if err := r.mailer.Send(ctx, mailer.Message{
			To:      recipient,
			Subject: subject,
			HTML:    html,
		}); err != nil {
			r.log.Warn("failed sending client outage notice", slog.String("recipient", recipient), slog.String("error", err.Error()))
		}
	}
	return nil
}

func (r *Runner) handlePlatformRecovered(ctx context.Context, t *asynq.Task) error {
	var ev struct {
		TicketNumber string   `json:"ticket_number"`
		Title        string   `json:"title"`
		ClientName   string   `json:"client_name"`
		BaseURL      string   `json:"base_url"`
		AlertEmails  []string `json:"alert_emails"`
		DurationMins int      `json:"duration_mins"`
	}
	if err := json.Unmarshal(t.Payload(), &ev); err != nil {
		return fmt.Errorf("unmarshal platform.recovered payload: %w", err)
	}

	subject := fmt.Sprintf("[%s] Service Restored — %s", ev.TicketNumber, ev.ClientName)
	html := fmt.Sprintf(
		"<h2>Service Restored (%s)</h2><p>Hello %s,</p><p>Your platform <strong>%s</strong> is back online and operating normally (total interruption: %d minutes).</p><p>A summary of this incident and our resolution has been logged in your Client Transparency Portal.</p>",
		ev.TicketNumber, ev.ClientName, ev.BaseURL, ev.DurationMins,
	)

	for _, recipient := range append([]string{r.cfg.Email.TeamInbox}, ev.AlertEmails...) {
		if recipient == "" {
			continue
		}
		_ = r.mailer.Send(ctx, mailer.Message{
			To:      recipient,
			Subject: subject,
			HTML:    html,
		})
	}
	return nil
}

// processSubscriptionDunning executes the 3-step automated dunning workflow (Day 0, Day 3, Day 7)
// before pausing non-critical features while keeping monitoring active.
func (r *Runner) processSubscriptionDunning(ctx context.Context) {
	subs, err := r.store.ListSubscriptionsDueForDunning(ctx, 20)
	if err != nil {
		r.log.Warn("failed to list subscriptions for dunning", slog.String("error", err.Error()))
		return
	}

	now := time.Now().UTC()
	for _, sub := range subs {
		var nextStep int
		var nextStatus domain.SubscriptionStatus
		var nextAt *time.Time
		var subject, body string

		switch sub.DunningStep {
		case 0, 1:
			nextStep = 2
			nextStatus = domain.SubGracePeriod
			t := now.Add(3 * 24 * time.Hour)
			nextAt = &t
			subject = "Payment Reminder — 0906 Technologies Subscription"
			body = fmt.Sprintf("Hello %s, your recent subscription renewal payment was unsuccessful. Your services remain active during your grace period; please update your payment method within 3 days.", sub.ClientName)
		case 2:
			nextStep = 3
			nextStatus = domain.SubPastDue
			t := now.Add(4 * 24 * time.Hour)
			nextAt = &t
			subject = "Second Notice: Action Required — 0906 Technologies Subscription"
			body = fmt.Sprintf("Hello %s, your subscription is past due. Please complete payment within 4 days to avoid pausing non-critical add-on features (platform monitoring remains active).", sub.ClientName)
		default:
			nextStep = 3
			nextStatus = domain.SubPaused
			nextAt = nil
			subject = "Subscription Add-ons Paused — 0906 Technologies"
			body = fmt.Sprintf("Hello %s, non-critical subscription features have been paused due to an unpaid invoice. Platform uptime monitoring remains active for transparency.", sub.ClientName)
		}

		_ = r.mailer.Send(ctx, mailer.Message{
			To:      sub.ClientEmail,
			Subject: subject,
			HTML:    fmt.Sprintf("<p>%s</p>", body),
		})
		if err := r.store.AdvanceSubscriptionDunning(ctx, sub.ID, nextStep, nextStatus, nextAt); err != nil {
			r.log.Warn("failed to advance subscription dunning", slog.String("subscription_id", sub.ID), slog.String("error", err.Error()))
		}
	}
}

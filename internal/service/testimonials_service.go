package service

import (
	"context"
	"strings"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/0906TechConsult/backend/internal/repository/postgres"
	"github.com/google/uuid"
)

func (s *AppService) SubmitTestimonial(ctx context.Context, t *postgres.ClientTestimonial) error {
	t.Name = strings.TrimSpace(t.Name)
	t.Company = strings.TrimSpace(t.Company)
	t.Quote = strings.TrimSpace(t.Quote)
	if t.Name == "" || t.Company == "" || len(t.Quote) < 20 {
		return domain.NewValidationError("name, company, and a review of at least 20 characters are required", nil)
	}
	if t.Rating < 1 || t.Rating > 5 {
		t.Rating = 5
	}
	return s.store.CreateTestimonial(ctx, t)
}

func (s *AppService) ListTestimonials(ctx context.Context, status string, limit int) ([]postgres.ClientTestimonial, error) {
	return s.store.ListTestimonials(ctx, strings.TrimSpace(status), limit)
}

func (s *AppService) UpdateTestimonialStatus(ctx context.Context, id, status string) error {
	if _, err := uuid.Parse(id); err != nil {
		return domain.NewValidationError("invalid testimonial id", nil)
	}
	switch status {
	case "pending", "approved", "rejected":
	default:
		return domain.NewValidationError("status must be pending, approved, or rejected", nil)
	}
	return s.store.UpdateTestimonialStatus(ctx, id, status)
}

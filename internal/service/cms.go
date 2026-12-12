package service

import (
	"context"
	"encoding/json"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/0906TechConsult/backend/internal/domain"
	"github.com/google/uuid"
)

var (
	validSettingKeyRe = regexp.MustCompile(`^[a-z0-9_-]{2,64}$`)
	validSlugRe       = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
)

const publicBootstrapCacheKey = "public_bootstrap_v1"

func (s *AppService) invalidatePublicCaches(ctx context.Context) {
	if s.redis != nil {
		_ = s.redis.DeleteCache(ctx, servicesCacheKey)
		_ = s.redis.DeleteCache(ctx, publicBootstrapCacheKey)
	}
}

// GetPublicBootstrap returns all public site content (settings, services, projects, team, FAQs)
// in a single Redis-cached payload so the frontend never needs hardcoded content or request waterfalls.
func (s *AppService) GetPublicBootstrap(ctx context.Context) (*domain.PublicBootstrap, error) {
	if s.redis != nil {
		var cached domain.PublicBootstrap
		if hit, err := s.redis.GetJSON(ctx, publicBootstrapCacheKey, &cached); err == nil && hit {
			return &cached, nil
		}
	}

	settings, err := s.store.GetSiteSettings(ctx)
	if err != nil {
		return nil, err
	}
	services, err := s.store.ListPublishedServices(ctx)
	if err != nil {
		return nil, err
	}
	projects, err := s.store.ListPublishedProjects(ctx)
	if err != nil {
		return nil, err
	}
	team, err := s.store.ListPublishedTeam(ctx)
	if err != nil {
		return nil, err
	}
	faqs, err := s.store.ListPublishedFAQs(ctx)
	if err != nil {
		return nil, err
	}

	res := &domain.PublicBootstrap{
		Settings: settings,
		Services: services,
		Projects: projects,
		Team:     team,
		FAQs:     faqs,
	}
	if s.redis != nil {
		_ = s.redis.SetJSON(ctx, publicBootstrapCacheKey, res, 5*time.Minute)
	}
	return res, nil
}

func (s *AppService) UpsertSiteSetting(ctx context.Context, key string, value json.RawMessage) (*domain.SiteSetting, error) {
	key = strings.ToLower(strings.TrimSpace(key))
	if !validSettingKeyRe.MatchString(key) || len(value) == 0 || !json.Valid(value) {
		return nil, domain.NewValidationError("valid setting key (a-z, 0-9, _, -) and JSON value are required", nil)
	}
	res, err := s.store.UpsertSiteSetting(ctx, key, value)
	if err != nil {
		return nil, err
	}
	s.invalidatePublicCaches(ctx)
	return res, nil
}

func (s *AppService) ListProjects(ctx context.Context) ([]domain.Project, error) {
	return s.store.ListPublishedProjects(ctx)
}

func (s *AppService) GetProjectBySlug(ctx context.Context, slug string) (*domain.Project, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if !validSlugRe.MatchString(slug) {
		return nil, domain.NewValidationError("invalid project slug", map[string]string{"slug": "must be lowercase alphanumeric with hyphens"})
	}
	return s.store.GetProjectBySlug(ctx, slug)
}

type ProjectInput struct {
	Slug        string          `json:"slug"`
	Title       string          `json:"title"`
	ClientName  string          `json:"client_name"`
	Industry    string          `json:"industry"`
	Summary     string          `json:"summary"`
	Challenge   string          `json:"challenge"`
	Solution    string          `json:"solution"`
	Outcomes    json.RawMessage `json:"outcomes"`
	CoverS3Key  string          `json:"cover_s3_key"`
	IsFeatured  bool            `json:"is_featured"`
	IsPublished bool            `json:"is_published"`
	SortOrder   int             `json:"sort_order"`
}

func (s *AppService) CreateProject(ctx context.Context, in ProjectInput) (*domain.Project, error) {
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Title = strings.TrimSpace(in.Title)
	in.Summary = strings.TrimSpace(in.Summary)
	if in.Slug == "" || in.Title == "" || in.Summary == "" {
		return nil, domain.NewValidationError("slug, title, and summary are required", nil)
	}
	if !validSlugRe.MatchString(in.Slug) {
		return nil, domain.NewValidationError("invalid project slug", map[string]string{"slug": "must be lowercase alphanumeric with hyphens"})
	}
	if len(in.Outcomes) == 0 {
		in.Outcomes = json.RawMessage(`[]`)
	} else if !json.Valid(in.Outcomes) {
		return nil, domain.NewValidationError("outcomes must be valid JSON", map[string]string{"outcomes": "invalid JSON"})
	}
	p := &domain.Project{
		Slug:        in.Slug,
		Title:       in.Title,
		ClientName:  strings.TrimSpace(in.ClientName),
		Industry:    strings.TrimSpace(in.Industry),
		Summary:     in.Summary,
		Challenge:   strings.TrimSpace(in.Challenge),
		Solution:    strings.TrimSpace(in.Solution),
		Outcomes:    in.Outcomes,
		CoverS3Key:  strings.TrimSpace(in.CoverS3Key),
		IsFeatured:  in.IsFeatured,
		IsPublished: in.IsPublished,
		SortOrder:   in.SortOrder,
	}
	if err := s.store.CreateProject(ctx, p); err != nil {
		return nil, err
	}
	s.invalidatePublicCaches(ctx)
	return p, nil
}

func (s *AppService) DeleteProject(ctx context.Context, id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return domain.NewValidationError("invalid project id", map[string]string{"id": "must be a valid UUID"})
	}
	if err := s.store.DeleteProject(ctx, id); err != nil {
		return err
	}
	s.invalidatePublicCaches(ctx)
	return nil
}

func (s *AppService) ListTeam(ctx context.Context) ([]domain.TeamMember, error) {
	return s.store.ListPublishedTeam(ctx)
}

type TeamMemberInput struct {
	FullName    string `json:"full_name"`
	RoleTitle   string `json:"role_title"`
	Bio         string `json:"bio"`
	AvatarS3Key string `json:"avatar_s3_key"`
	LinkedInURL string `json:"linkedin_url"`
	IsPublished bool   `json:"is_published"`
	SortOrder   int    `json:"sort_order"`
}

func (s *AppService) CreateTeamMember(ctx context.Context, in TeamMemberInput) (*domain.TeamMember, error) {
	in.FullName = strings.TrimSpace(in.FullName)
	in.RoleTitle = strings.TrimSpace(in.RoleTitle)
	if in.FullName == "" || in.RoleTitle == "" {
		return nil, domain.NewValidationError("full_name and role_title are required", nil)
	}
	m := &domain.TeamMember{
		FullName:    in.FullName,
		RoleTitle:   in.RoleTitle,
		Bio:         strings.TrimSpace(in.Bio),
		AvatarS3Key: strings.TrimSpace(in.AvatarS3Key),
		LinkedInURL: strings.TrimSpace(in.LinkedInURL),
		IsPublished: in.IsPublished,
		SortOrder:   in.SortOrder,
	}
	if err := s.store.CreateTeamMember(ctx, m); err != nil {
		return nil, err
	}
	s.invalidatePublicCaches(ctx)
	return m, nil
}

func (s *AppService) DeleteTeamMember(ctx context.Context, id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return domain.NewValidationError("invalid team member id", map[string]string{"id": "must be a valid UUID"})
	}
	if err := s.store.DeleteTeamMember(ctx, id); err != nil {
		return err
	}
	s.invalidatePublicCaches(ctx)
	return nil
}

func (s *AppService) ListFAQs(ctx context.Context) ([]domain.FAQ, error) {
	return s.store.ListPublishedFAQs(ctx)
}

type FAQInput struct {
	Category    string `json:"category"`
	Question    string `json:"question"`
	Answer      string `json:"answer"`
	IsPublished bool   `json:"is_published"`
	SortOrder   int    `json:"sort_order"`
}

func (s *AppService) CreateFAQ(ctx context.Context, in FAQInput) (*domain.FAQ, error) {
	in.Question = strings.TrimSpace(in.Question)
	in.Answer = strings.TrimSpace(in.Answer)
	if in.Question == "" || in.Answer == "" {
		return nil, domain.NewValidationError("question and answer are required", nil)
	}
	cat := strings.ToLower(strings.TrimSpace(in.Category))
	if cat == "" {
		cat = "general"
	}
	f := &domain.FAQ{
		Category:    cat,
		Question:    in.Question,
		Answer:      in.Answer,
		IsPublished: in.IsPublished,
		SortOrder:   in.SortOrder,
	}
	if err := s.store.CreateFAQ(ctx, f); err != nil {
		return nil, err
	}
	s.invalidatePublicCaches(ctx)
	return f, nil
}

func (s *AppService) DeleteFAQ(ctx context.Context, id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return domain.NewValidationError("invalid faq id", map[string]string{"id": "must be a valid UUID"})
	}
	if err := s.store.DeleteFAQ(ctx, id); err != nil {
		return err
	}
	s.invalidatePublicCaches(ctx)
	return nil
}

func (s *AppService) Subscribe(ctx context.Context, email, subType string) (*domain.Subscriber, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, domain.NewValidationError("valid email is required", map[string]string{"email": "invalid email"})
	}
	subType = strings.ToLower(strings.TrimSpace(subType))
	switch subType {
	case "investor", "founder", "enterprise", "general":
	default:
		subType = "general"
	}
	return s.store.UpsertSubscriber(ctx, email, subType)
}

func (s *AppService) ListSubscribers(ctx context.Context, limit, offset int) ([]domain.Subscriber, error) {
	return s.store.ListSubscribers(ctx, limit, offset)
}

func (s *AppService) AssignInquiry(ctx context.Context, inquiryID, assigneeID, actorID, ip, ua string) (*domain.Inquiry, error) {
	if _, err := uuid.Parse(inquiryID); err != nil {
		return nil, domain.NewValidationError("invalid inquiry id", map[string]string{"id": "must be a valid UUID"})
	}
	if assigneeID != "" {
		if _, err := uuid.Parse(assigneeID); err != nil {
			return nil, domain.NewValidationError("invalid assignee_id", map[string]string{"assigned_to": "must be a valid UUID"})
		}
	}
	inq, err := s.store.AssignInquiry(ctx, inquiryID, assigneeID, actorID, ip, ua)
	if err != nil {
		return nil, err
	}
	inq.Message = s.decryptMessage(inq.Message)
	return inq, nil
}

func (s *AppService) UpdateUserStatusAndRole(ctx context.Context, actorID, userID string, role domain.Role, isActive bool) (*domain.User, error) {
	if _, err := uuid.Parse(userID); err != nil {
		return nil, domain.NewValidationError("invalid user id", map[string]string{"id": "must be a valid UUID"})
	}
	if role != domain.RoleAdmin && role != domain.RoleStaff && role != domain.RolePartner {
		return nil, domain.NewValidationError("role must be admin, staff, or partner", nil)
	}
	if actorID != "" && actorID == userID && (!isActive || role != domain.RoleAdmin) {
		return nil, domain.NewValidationError("cannot deactivate or demote your own admin account", map[string]string{
			"user_id": "self-lockout is not permitted",
		})
	}
	return s.store.UpdateUserStatusAndRole(ctx, userID, role, isActive)
}

func (s *AppService) ListAllProjects(ctx context.Context) ([]domain.Project, error) {
	return s.store.ListAllProjects(ctx)
}

func (s *AppService) UpdateProject(ctx context.Context, id string, in ProjectInput) (*domain.Project, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewValidationError("invalid project id", map[string]string{"id": "must be a valid UUID"})
	}
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Title = strings.TrimSpace(in.Title)
	in.Summary = strings.TrimSpace(in.Summary)
	if in.Slug == "" || in.Title == "" || in.Summary == "" {
		return nil, domain.NewValidationError("slug, title, and summary are required", nil)
	}
	p := &domain.Project{
		ID:          id,
		Slug:        in.Slug,
		Title:       in.Title,
		ClientName:  strings.TrimSpace(in.ClientName),
		Industry:    strings.TrimSpace(in.Industry),
		Summary:     in.Summary,
		Challenge:   strings.TrimSpace(in.Challenge),
		Solution:    strings.TrimSpace(in.Solution),
		Outcomes:    in.Outcomes,
		CoverS3Key:  strings.TrimSpace(in.CoverS3Key),
		IsFeatured:  in.IsFeatured,
		IsPublished: in.IsPublished,
		SortOrder:   in.SortOrder,
	}
	if err := s.store.UpdateProject(ctx, p); err != nil {
		return nil, err
	}
	s.invalidatePublicCaches(ctx)
	return p, nil
}

func (s *AppService) ListAllTeam(ctx context.Context) ([]domain.TeamMember, error) {
	return s.store.ListAllTeam(ctx)
}

func (s *AppService) UpdateTeamMember(ctx context.Context, id string, in TeamMemberInput) (*domain.TeamMember, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewValidationError("invalid team member id", map[string]string{"id": "must be a valid UUID"})
	}
	in.FullName = strings.TrimSpace(in.FullName)
	in.RoleTitle = strings.TrimSpace(in.RoleTitle)
	if in.FullName == "" || in.RoleTitle == "" {
		return nil, domain.NewValidationError("full_name and role_title are required", nil)
	}
	m := &domain.TeamMember{
		ID:          id,
		FullName:    in.FullName,
		RoleTitle:   in.RoleTitle,
		Bio:         strings.TrimSpace(in.Bio),
		AvatarS3Key: strings.TrimSpace(in.AvatarS3Key),
		LinkedInURL: strings.TrimSpace(in.LinkedInURL),
		IsPublished: in.IsPublished,
		SortOrder:   in.SortOrder,
	}
	if err := s.store.UpdateTeamMember(ctx, m); err != nil {
		return nil, err
	}
	s.invalidatePublicCaches(ctx)
	return m, nil
}

func (s *AppService) ListAllFAQs(ctx context.Context) ([]domain.FAQ, error) {
	return s.store.ListAllFAQs(ctx)
}

func (s *AppService) UpdateFAQ(ctx context.Context, id string, in FAQInput) (*domain.FAQ, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, domain.NewValidationError("invalid faq id", map[string]string{"id": "must be a valid UUID"})
	}
	in.Question = strings.TrimSpace(in.Question)
	in.Answer = strings.TrimSpace(in.Answer)
	if in.Question == "" || in.Answer == "" {
		return nil, domain.NewValidationError("question and answer are required", nil)
	}
	cat := strings.ToLower(strings.TrimSpace(in.Category))
	if cat == "" {
		cat = "general"
	}
	f := &domain.FAQ{
		ID:          id,
		Category:    cat,
		Question:    in.Question,
		Answer:      in.Answer,
		IsPublished: in.IsPublished,
		SortOrder:   in.SortOrder,
	}
	if err := s.store.UpdateFAQ(ctx, f); err != nil {
		return nil, err
	}
	s.invalidatePublicCaches(ctx)
	return f, nil
}

// RoleFromString converts a raw role string into domain.Role.
func RoleFromString(s string) domain.Role {
	return domain.Role(strings.ToLower(strings.TrimSpace(s)))
}

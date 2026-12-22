package domain

import (
	"encoding/json"
	"time"
)

// Role represents an RBAC user role within the enterprise portal.
type Role string

// Supported RBAC roles.
const (
	RoleSuperAdmin     Role = "super_admin"
	RoleAdmin          Role = "admin"
	RoleAccountManager Role = "account_manager"
	RoleSupport        Role = "support"
	RoleStaff          Role = "staff"
	RolePartner        Role = "partner"
)

// Valid reports whether the role is one of the allowed enterprise RBAC roles.
func (r Role) Valid() bool {
	switch r {
	case RoleSuperAdmin, RoleAdmin, RoleAccountManager, RoleSupport, RoleStaff, RolePartner:
		return true
	default:
		return false
	}
}

// IsAdminLevel reports whether the role holds administrative privileges.
func (r Role) IsAdminLevel() bool {
	return r == RoleSuperAdmin || r == RoleAdmin
}

// InquiryType classifies the source or intent of a public inquiry.
type InquiryType string

// Supported inquiry types.
const (
	InquiryTypeInvestor         InquiryType = "investor"
	InquiryTypeFounder          InquiryType = "founder"
	InquiryTypeEnterpriseClient InquiryType = "enterprise_client"
	InquiryTypeTraining         InquiryType = "training"
	InquiryTypeGeneral          InquiryType = "general"
)

// Valid reports whether the inquiry type is one of the allowed values.
func (t InquiryType) Valid() bool {
	switch t {
	case InquiryTypeInvestor, InquiryTypeFounder, InquiryTypeEnterpriseClient, InquiryTypeTraining, InquiryTypeGeneral:
		return true
	default:
		return false
	}
}

// InquiryStatus tracks the triage lifecycle of a business inquiry.
type InquiryStatus string

// Supported inquiry statuses.
const (
	InquiryStatusNew       InquiryStatus = "new"
	InquiryStatusReviewing InquiryStatus = "reviewing"
	InquiryStatusContacted InquiryStatus = "contacted"
	InquiryStatusArchived  InquiryStatus = "archived"
)

// Valid reports whether the inquiry status is one of the allowed values.
func (s InquiryStatus) Valid() bool {
	switch s {
	case InquiryStatusNew, InquiryStatusReviewing, InquiryStatusContacted, InquiryStatusArchived:
		return true
	default:
		return false
	}
}

// User represents a staff, partner, or admin account.
type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	FullName     string    `json:"full_name"`
	PasswordHash string    `json:"-"`
	Role         Role      `json:"role"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// StaffInvite represents an admin-issued single-use staff registration invite.
type StaffInvite struct {
	ID        string     `json:"id"`
	Email     string     `json:"email"`
	Role      Role       `json:"role"`
	TokenHash string     `json:"-"`
	InvitedBy *string    `json:"invited_by,omitempty"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

// Inquiry represents a submitted investor, founder, or client inquiry.
type Inquiry struct {
	ID             string          `json:"id"`
	InquiryType    InquiryType     `json:"inquiry_type"`
	FullName       string          `json:"full_name"`
	Email          string          `json:"email"`
	Company        string          `json:"company,omitempty"`
	RoleTitle      string          `json:"role_title,omitempty"`
	BudgetTier     string          `json:"budget_tier,omitempty"`
	Message        string          `json:"message"`
	Status         InquiryStatus   `json:"status"`
	AssignedTo     *string         `json:"assigned_to,omitempty"`
	IdempotencyKey string          `json:"idempotency_key,omitempty"`
	Metadata       json.RawMessage `json:"metadata,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// InquiryWithAttachments pairs an inquiry with its uploaded attachments.
type InquiryWithAttachments struct {
	Inquiry
	Attachments []Attachment `json:"attachments"`
}

// Service represents a published or draft company service offering.
type Service struct {
	ID           string          `json:"id"`
	Slug         string          `json:"slug"`
	Title        string          `json:"title"`
	Summary      string          `json:"summary"`
	Deliverables json.RawMessage `json:"deliverables"`
	IsPublished  bool            `json:"is_published"`
	SortOrder    int             `json:"sort_order"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

// AttachmentStatus tracks the upload verification state of an S3 attachment.
type AttachmentStatus string

// Supported attachment statuses.
const (
	AttachmentPending  AttachmentStatus = "pending"
	AttachmentVerified AttachmentStatus = "verified"
	AttachmentDeleted  AttachmentStatus = "deleted"
)

// Attachment represents a file uploaded via S3 presigned URL.
type Attachment struct {
	ID          string           `json:"id"`
	InquiryID   *string          `json:"inquiry_id,omitempty"`
	S3Key       string           `json:"s3_key"`
	Filename    string           `json:"filename"`
	ContentType string           `json:"content_type"`
	SizeBytes   int64            `json:"size_bytes"`
	Status      AttachmentStatus `json:"status"`
	CreatedAt   time.Time        `json:"created_at"`
}

// OutboxStatus tracks transactional outbox delivery state.
type OutboxStatus string

// Supported outbox statuses.
const (
	OutboxPending   OutboxStatus = "pending"
	OutboxProcessed OutboxStatus = "processed"
	OutboxFailed    OutboxStatus = "failed"
)

// OutboxEvent represents an asynchronous event persisted atomically with domain writes.
type OutboxEvent struct {
	ID            string          `json:"id"`
	AggregateType string          `json:"aggregate_type"`
	AggregateID   string          `json:"aggregate_id"`
	EventType     string          `json:"event_type"`
	Payload       json.RawMessage `json:"payload"`
	Status        OutboxStatus    `json:"status"`
	Attempts      int             `json:"attempts"`
	NextRetryAt   time.Time       `json:"next_retry_at"`
	CreatedAt     time.Time       `json:"created_at"`
}

// AuditLog records an immutable security or administrative action.
type AuditLog struct {
	ID           string          `json:"id"`
	ActorID      *string         `json:"actor_id,omitempty"`
	ActorName    string          `json:"actor_name,omitempty"`
	ActorEmail   string          `json:"actor_email,omitempty"`
	ActorRole    string          `json:"actor_role,omitempty"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   string          `json:"resource_id"`
	IPAddress    string          `json:"ip_address,omitempty"`
	UserAgent    string          `json:"user_agent,omitempty"`
	Changes      json.RawMessage `json:"changes,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
}

// SiteSetting stores a JSON configuration document keyed by setting name.
type SiteSetting struct {
	Key       string          `json:"key"`
	Value     json.RawMessage `json:"value"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// Project represents a published or draft case study.
type Project struct {
	ID          string          `json:"id"`
	Slug        string          `json:"slug"`
	Title       string          `json:"title"`
	ClientName  string          `json:"client_name,omitempty"`
	Industry    string          `json:"industry,omitempty"`
	Summary     string          `json:"summary"`
	Challenge   string          `json:"challenge,omitempty"`
	Solution    string          `json:"solution,omitempty"`
	Outcomes    json.RawMessage `json:"outcomes"`
	CoverS3Key  string          `json:"cover_s3_key,omitempty"`
	IsFeatured  bool            `json:"is_featured"`
	IsPublished bool            `json:"is_published"`
	SortOrder   int             `json:"sort_order"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// TeamMember represents a leadership or team profile entry.
type TeamMember struct {
	ID          string    `json:"id"`
	FullName    string    `json:"full_name"`
	RoleTitle   string    `json:"role_title"`
	Bio         string    `json:"bio,omitempty"`
	AvatarS3Key string    `json:"avatar_s3_key,omitempty"`
	LinkedInURL string    `json:"linkedin_url,omitempty"`
	IsPublished bool      `json:"is_published"`
	SortOrder   int       `json:"sort_order"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// FAQ represents a published or draft frequently asked question.
type FAQ struct {
	ID          string    `json:"id"`
	Category    string    `json:"category"`
	Question    string    `json:"question"`
	Answer      string    `json:"answer"`
	IsPublished bool      `json:"is_published"`
	SortOrder   int       `json:"sort_order"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Subscriber represents a newsletter or investor update subscriber.
type Subscriber struct {
	ID             string    `json:"id"`
	Email          string    `json:"email"`
	SubscriberType string    `json:"subscriber_type"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// PublicBootstrap aggregates all public site content into a single Redis-cached response.
type PublicBootstrap struct {
	Settings map[string]json.RawMessage `json:"settings"`
	Services []Service                  `json:"services"`
	Projects []Project                  `json:"projects"`
	Team     []TeamMember               `json:"team"`
	FAQs     []FAQ                      `json:"faqs"`
}

// EmailBranding controls the signature banner image, logo, social links, and compliance footer
// rendered inside the body of outgoing emails.
type EmailBranding struct {
	SenderName        string            `json:"sender_name"`
	SenderTitle       string            `json:"sender_title"`
	SignatureImageURL string            `json:"signature_image_url"`
	SignatureS3Key    string            `json:"signature_s3_key,omitempty"`
	LogoImageURL      string            `json:"logo_image_url"`
	CompanyName       string            `json:"company_name"`
	CompanyLegalName  string            `json:"company_legal_name"`
	ComplianceNote    string            `json:"compliance_note"`
	PrivacyPolicyURL  string            `json:"privacy_policy_url"`
	UnsubscribeURL    string            `json:"unsubscribe_url"`
	SocialLinks       map[string]string `json:"social_links"`
}

// OnboardingStatus tracks the review lifecycle of a client onboarding registration.
type OnboardingStatus string

// Supported client onboarding statuses.
const (
	OnboardingPending   OnboardingStatus = "pending"
	OnboardingReviewing OnboardingStatus = "reviewing"
	OnboardingActive    OnboardingStatus = "active"
	OnboardingCompleted OnboardingStatus = "completed"
)

// Valid reports whether the onboarding status is one of the allowed values.
func (s OnboardingStatus) Valid() bool {
	switch s {
	case OnboardingPending, OnboardingReviewing, OnboardingActive, OnboardingCompleted:
		return true
	default:
		return false
	}
}

// OnboardingInvite represents a single-use or time-limited client onboarding invite link.
type OnboardingInvite struct {
	ID           string          `json:"id"`
	Token        string          `json:"token"`
	CompanyName  string          `json:"company_name,omitempty"`
	ContactEmail string          `json:"contact_email,omitempty"`
	PresetScope  json.RawMessage `json:"preset_scope"`
	Notes        string          `json:"notes,omitempty"`
	ExpiresAt    time.Time       `json:"expires_at"`
	UsedAt       *time.Time      `json:"used_at,omitempty"`
	CreatedBy    *string         `json:"created_by,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
}

// ClientOnboarding represents a submitted client onboarding registration.
type ClientOnboarding struct {
	ID             string           `json:"id"`
	InviteToken    string           `json:"invite_token,omitempty"`
	CompanyName    string           `json:"company_name"`
	Industry       string           `json:"industry,omitempty"`
	Website        string           `json:"website,omitempty"`
	ContactName    string           `json:"contact_name"`
	ContactEmail   string           `json:"contact_email"`
	ContactPhone   string           `json:"contact_phone,omitempty"`
	Location       string           `json:"location,omitempty"`
	ProjectScope   json.RawMessage  `json:"project_scope"`
	Goals          string           `json:"goals,omitempty"`
	Timeline       string           `json:"timeline,omitempty"`
	BudgetTier     string           `json:"budget_tier,omitempty"`
	MarketingOptIn bool             `json:"marketing_opt_in"`
	Status         OnboardingStatus `json:"status"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

// EmailCampaign represents a bulk email campaign sent to subscribers or clients.
type EmailCampaign struct {
	ID              string    `json:"id"`
	Subject         string    `json:"subject"`
	AudienceSegment string    `json:"audience_segment"`
	Headline        string    `json:"headline"`
	BodyHTML        string    `json:"body_html"`
	CTALabel        string    `json:"cta_label,omitempty"`
	CTAURL          string    `json:"cta_url,omitempty"`
	RecipientCount  int       `json:"recipient_count"`
	Status          string    `json:"status"`
	SentBy          *string   `json:"sent_by,omitempty"`
	SentAt          time.Time `json:"sent_at"`
	CreatedAt       time.Time `json:"created_at"`
}

// FinancialStatus tracks the payment state of an invoice or financial record.
type FinancialStatus string

// Supported financial record statuses.
const (
	FinancialPaid    FinancialStatus = "paid"
	FinancialPending FinancialStatus = "pending"
	FinancialOverdue FinancialStatus = "overdue"
)

// Valid reports whether the financial status is one of the allowed values.
func (s FinancialStatus) Valid() bool {
	switch s {
	case FinancialPaid, FinancialPending, FinancialOverdue:
		return true
	default:
		return false
	}
}

// FinancialRecord represents a client invoice or billing record.
type FinancialRecord struct {
	ID            string          `json:"id"`
	InvoiceNumber string          `json:"invoice_number"`
	ClientName    string          `json:"client_name"`
	Description   string          `json:"description"`
	Currency      string          `json:"currency"`
	AmountCents   int64           `json:"amount_cents"`
	Status        FinancialStatus `json:"status"`
	DueDate       string          `json:"due_date"`
	PaidAt        *time.Time      `json:"paid_at,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

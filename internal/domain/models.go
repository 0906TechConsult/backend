package domain

import (
	"encoding/json"
	"time"
)

type Role string

const (
	RoleAdmin   Role = "admin"
	RoleStaff   Role = "staff"
	RolePartner Role = "partner"
)

type InquiryType string

const (
	InquiryTypeInvestor         InquiryType = "investor"
	InquiryTypeFounder          InquiryType = "founder"
	InquiryTypeEnterpriseClient InquiryType = "enterprise_client"
	InquiryTypeTraining         InquiryType = "training"
	InquiryTypeGeneral          InquiryType = "general"
)

func (t InquiryType) Valid() bool {
	switch t {
	case InquiryTypeInvestor, InquiryTypeFounder, InquiryTypeEnterpriseClient, InquiryTypeTraining, InquiryTypeGeneral:
		return true
	default:
		return false
	}
}

type InquiryStatus string

const (
	InquiryStatusNew       InquiryStatus = "new"
	InquiryStatusReviewing InquiryStatus = "reviewing"
	InquiryStatusContacted InquiryStatus = "contacted"
	InquiryStatusArchived  InquiryStatus = "archived"
)

func (s InquiryStatus) Valid() bool {
	switch s {
	case InquiryStatusNew, InquiryStatusReviewing, InquiryStatusContacted, InquiryStatusArchived:
		return true
	default:
		return false
	}
}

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

type InquiryWithAttachments struct {
	Inquiry
	Attachments []Attachment `json:"attachments"`
}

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

type AttachmentStatus string

const (
	AttachmentPending  AttachmentStatus = "pending"
	AttachmentVerified AttachmentStatus = "verified"
	AttachmentDeleted  AttachmentStatus = "deleted"
)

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

type OutboxStatus string

const (
	OutboxPending   OutboxStatus = "pending"
	OutboxProcessed OutboxStatus = "processed"
	OutboxFailed    OutboxStatus = "failed"
)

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

type AuditLog struct {
	ID           string          `json:"id"`
	ActorID      *string         `json:"actor_id,omitempty"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   string          `json:"resource_id"`
	IPAddress    string          `json:"ip_address,omitempty"`
	UserAgent    string          `json:"user_agent,omitempty"`
	Changes      json.RawMessage `json:"changes,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
}

type SiteSetting struct {
	Key       string          `json:"key"`
	Value     json.RawMessage `json:"value"`
	UpdatedAt time.Time       `json:"updated_at"`
}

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

type OnboardingStatus string

const (
	OnboardingPending   OnboardingStatus = "pending"
	OnboardingReviewing OnboardingStatus = "reviewing"
	OnboardingActive    OnboardingStatus = "active"
	OnboardingCompleted OnboardingStatus = "completed"
)

func (s OnboardingStatus) Valid() bool {
	switch s {
	case OnboardingPending, OnboardingReviewing, OnboardingActive, OnboardingCompleted:
		return true
	default:
		return false
	}
}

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

type FinancialStatus string

const (
	FinancialPaid    FinancialStatus = "paid"
	FinancialPending FinancialStatus = "pending"
	FinancialOverdue FinancialStatus = "overdue"
)

func (s FinancialStatus) Valid() bool {
	switch s {
	case FinancialPaid, FinancialPending, FinancialOverdue:
		return true
	default:
		return false
	}
}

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

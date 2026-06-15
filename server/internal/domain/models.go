package domain

import (
	"strings"
	"time"
)

type ID string

type OrganizationLifecycleStatus string

const (
	OrganizationLifecycleProspect OrganizationLifecycleStatus = "prospect"
	OrganizationLifecycleCustomer OrganizationLifecycleStatus = "customer"
	OrganizationLifecycleLost     OrganizationLifecycleStatus = "lost"
)

var OrganizationLifecycleStatuses = []OrganizationLifecycleStatus{
	OrganizationLifecycleProspect,
	OrganizationLifecycleCustomer,
	OrganizationLifecycleLost,
}

type DealStatus string

const (
	DealStatusOpen DealStatus = "open"
	DealStatusWon  DealStatus = "won"
	DealStatusLost DealStatus = "lost"
)

var DealStatuses = []DealStatus{DealStatusOpen, DealStatusWon, DealStatusLost}

type CommunicationProcessingStatus string

const (
	CommunicationProcessingPending    CommunicationProcessingStatus = "pending"
	CommunicationProcessingProcessing CommunicationProcessingStatus = "processing"
	CommunicationProcessingProcessed  CommunicationProcessingStatus = "processed"
	CommunicationProcessingFailed     CommunicationProcessingStatus = "failed"
)

var CommunicationProcessingStatuses = []CommunicationProcessingStatus{
	CommunicationProcessingPending,
	CommunicationProcessingProcessing,
	CommunicationProcessingProcessed,
	CommunicationProcessingFailed,
}

type TimestampConfidence string

const (
	TimestampConfidenceExact            TimestampConfidence = "exact"
	TimestampConfidenceTimezoneInferred TimestampConfidence = "timezone_inferred"
	TimestampConfidenceServerFallback   TimestampConfidence = "server_fallback"
)

type CommunicationSourceKind string

const (
	CommunicationSourceKindEmail    CommunicationSourceKind = "email"
	CommunicationSourceKindIMessage CommunicationSourceKind = "imessage"
)

type CommunicationDirection string

const (
	CommunicationDirectionInbound  CommunicationDirection = "inbound"
	CommunicationDirectionOutbound CommunicationDirection = "outbound"
)

type AITriageOutcome string

const (
	AITriageMatchedExisting AITriageOutcome = "matched_existing"
	AITriageSuggestedNew    AITriageOutcome = "suggested_new"
	AITriageNeedsReview     AITriageOutcome = "needs_review"
)

var AITriageOutcomes = []AITriageOutcome{
	AITriageMatchedExisting,
	AITriageSuggestedNew,
	AITriageNeedsReview,
}

type User struct {
	ID              ID
	Email           string
	CognitoSub      string
	DisplayName     string
	Name            string
	Company         string
	Phone           string
	Notes           string
	Role            UserRole
	Active          bool
	DefaultTimezone string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type UserRole string

const (
	UserRoleSuperAdmin UserRole = "super_admin"
	UserRoleUser       UserRole = "user"
)

var UserRoles = []UserRole{UserRoleSuperAdmin, UserRoleUser}

type InvitationStatus string

const (
	InvitationStatusPending  InvitationStatus = "pending"
	InvitationStatusAccepted InvitationStatus = "accepted"
	InvitationStatusRevoked  InvitationStatus = "revoked"
)

var InvitationStatuses = []InvitationStatus{
	InvitationStatusPending,
	InvitationStatusAccepted,
	InvitationStatusRevoked,
}

type Invitation struct {
	ID              ID
	Email           string
	Role            UserRole
	TokenHash       string
	InvitedByUserID ID
	Status          InvitationStatus
	CreatedAt       time.Time
	ExpiresAt       time.Time
	AcceptedAt      *time.Time
	RevokedAt       *time.Time
	UpdatedAt       time.Time
}

type SyncDevice struct {
	ID         ID
	UserID     ID
	Name       string
	Hostname   string
	Platform   string
	AppVersion string
	TokenHash  string
	LastUsedAt *time.Time
	RevokedAt  *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

func (d SyncDevice) Revoked() bool {
	return d.RevokedAt != nil
}

type DevicePairingCode struct {
	ID               ID
	UserID           ID
	Code             string
	CodeHash         string
	CreatedAt        time.Time
	ExpiresAt        time.Time
	ConsumedAt       *time.Time
	ConsumedDeviceID *ID
}

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

type AIModelSetting struct {
	ID        ID
	UserID    ID
	Provider  string
	Model     string
	IsDefault bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type Organization struct {
	ID              ID
	UserID          ID
	Name            string
	Domain          string
	LifecycleStatus OrganizationLifecycleStatus
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type Person struct {
	ID           ID
	UserID       ID
	PrimaryOrgID *ID
	Email        string
	DisplayName  string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

type OrganizationPerson struct {
	ID             ID
	UserID         ID
	OrganizationID ID
	PersonID       ID
	Role           string
	Source         string
	Confidence     float64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type Deal struct {
	ID              ID
	UserID          ID
	OrganizationID  ID
	Name            string
	Status          DealStatus
	Stage           string
	ValueCents      *int64
	CurrencyCode    string
	ExpectedCloseAt *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type DealPerson struct {
	ID          ID
	UserID      ID
	DealID      ID
	PersonID    ID
	Role        string
	Source      string
	Confidence  float64
	ActiveFrom  time.Time
	ActiveUntil *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type MessageAddress struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name,omitempty"`
}

type Communication struct {
	ID                  ID
	UserID              ID
	OrganizationID      *ID
	DealID              *ID
	ConversationID      ID
	SourceSystem        string
	SourceAccount       string
	SourceMailbox       string
	SourceMessageID     string
	SourceThreadID      string
	SourceChatID        string
	SourceKind          CommunicationSourceKind
	Direction           CommunicationDirection
	Subject             string
	From                MessageAddress
	To                  []MessageAddress
	CC                  []MessageAddress
	BCC                 []MessageAddress
	BodyText            string
	BodyHTML            string
	RawHeaders          map[string]string
	ParticipantHandles  []string
	OccurredAt          time.Time
	SourceOccurredAt    string
	SourceTimezone      string
	TimestampConfidence TimestampConfidence
	SentAt              *time.Time
	ReceivedAt          *time.Time
	ProcessingStatus    CommunicationProcessingStatus
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type Conversation struct {
	ID                 ID
	UserID             ID
	OrganizationID     *ID
	SourceSystem       string
	SourceAccount      string
	SourceKind         CommunicationSourceKind
	SourceThreadID     string
	SourceChatID       string
	NormalizedSubject  string
	HeaderMessageIDs   []string
	ParticipantHandles []string
	FirstMessageAt     time.Time
	LastMessageAt      time.Time
	MessageCount       int
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type CommunicationChunk struct {
	ID              ID
	UserID          ID
	CommunicationID ID
	ChunkIndex      int
	Content         string
	EmbeddingModel  string
	Embedding       []float32
	CreatedAt       time.Time
}

type AITriageResult struct {
	ID                        ID
	UserID                    ID
	CommunicationID           ID
	Outcome                   AITriageOutcome
	MatchedOrganizationID     *ID
	SuggestedOrganizationName string
	MatchedDealID             *ID
	SuggestedDealName         string
	MatchedPersonIDs          []ID
	SuggestedPeople           []MessageAddress
	Confidence                float64
	ReasoningSummary          string
	ErrorMessage              string
	ModelProvider             string
	ModelName                 string
	CreatedAt                 time.Time
}

type AIStateTargetType string

const (
	AIStateTargetOrganization AIStateTargetType = "organization"
	AIStateTargetDeal         AIStateTargetType = "deal"
)

type AIRelationshipState struct {
	ID                     ID
	UserID                 ID
	TargetType             AIStateTargetType
	TargetID               ID
	Summary                string
	RecommendedNextSteps   []string
	LastCommunicationAt    *time.Time
	Confidence             float64
	SourceCommunicationIDs []ID
	ModelProvider          string
	ModelName              string
	CreatedAt              time.Time
	UpdatedAt              time.Time
}

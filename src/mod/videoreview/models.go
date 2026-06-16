package videoreview

import (
	"encoding/json"
	"time"
)

const (
	ModuleName = "Video Review"

	TableProjects           = "vr_projects"
	TableMembers            = "vr_members"
	TableAssets             = "vr_assets"
	TableVersions           = "vr_versions"
	TableComments           = "vr_comments"
	TableAnnotations        = "vr_annotations"
	TableDecisions          = "vr_decisions"
	TableLinks              = "vr_links"
	TableLinkTokens         = "vr_link_tokens"
	TableProjectAssets      = "vr_project_assets"
	TableAssetVersions      = "vr_asset_versions"
	TableVersionComments    = "vr_version_comments"
	TableCommentAnnotations = "vr_comment_annotations"
	TableVersionDecisions   = "vr_version_decisions"
	TableProjectMembers     = "vr_project_members"
	TableProjectLinks       = "vr_project_links"
)

const (
	RoleOwner    = "owner"
	RoleEditor   = "editor"
	RoleReviewer = "reviewer"
	RoleViewer   = "viewer"

	PrincipalUser  = "user"
	PrincipalGroup = "group"

	AuthorUser   = "user"
	AuthorPublic = "public"

	CommentOpen     = "open"
	CommentResolved = "resolved"

	DecisionApproved         = "approved"
	DecisionChangesRequested = "changes_requested"

	LinkScopeProject = "project"
)

type Project struct {
	ID          string    `json:"id"`
	Owner       string    `json:"owner"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Archived    bool      `json:"archived"`
}

type Member struct {
	ID            string    `json:"id"`
	ProjectID     string    `json:"projectId"`
	PrincipalType string    `json:"principalType"`
	Principal     string    `json:"principal"`
	Role          string    `json:"role"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type Asset struct {
	ID               string    `json:"id"`
	ProjectID        string    `json:"projectId"`
	Title            string    `json:"title"`
	CurrentVersionID string    `json:"currentVersionId"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	SortOrder        int       `json:"sortOrder"`
}

type Version struct {
	ID          string    `json:"id"`
	AssetID     string    `json:"assetId"`
	VersionNum  int       `json:"versionNum"`
	SourceOwner string    `json:"sourceOwner"`
	VPath       string    `json:"vpath"`
	Filename    string    `json:"filename"`
	CreatedBy   string    `json:"createdBy"`
	CreatedAt   time.Time `json:"createdAt"`
	Notes       string    `json:"notes"`
}

type Comment struct {
	ID          string    `json:"id"`
	VersionID   string    `json:"versionId"`
	ParentID    string    `json:"parentId"`
	TimecodeMS  int64     `json:"timecodeMs"`
	Body        string    `json:"body"`
	AuthorType  string    `json:"authorType"`
	AuthorName  string    `json:"authorName"`
	AuthorEmail string    `json:"authorEmail"`
	AuthorUser  string    `json:"authorUser"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Annotation struct {
	ID          string          `json:"id"`
	CommentID   string          `json:"commentId"`
	VersionID   string          `json:"versionId"`
	FrameWidth  int             `json:"frameWidth"`
	FrameHeight int             `json:"frameHeight"`
	Shapes      json.RawMessage `json:"shapes"`
	AuthorType  string          `json:"authorType"`
	AuthorName  string          `json:"authorName"`
	AuthorEmail string          `json:"authorEmail"`
	AuthorUser  string          `json:"authorUser"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

type Decision struct {
	ID           string    `json:"id"`
	VersionID    string    `json:"versionId"`
	ReviewerType string    `json:"reviewerType"`
	ReviewerKey  string    `json:"reviewerKey"`
	ReviewerName string    `json:"reviewerName"`
	Decision     string    `json:"decision"`
	Note         string    `json:"note"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type ReviewLink struct {
	ID           string    `json:"id"`
	TokenHash    string    `json:"tokenHash"`
	ProjectID    string    `json:"projectId"`
	ScopeType    string    `json:"scopeType"`
	ScopeID      string    `json:"scopeId"`
	Label        string    `json:"label"`
	PasscodeSalt string    `json:"passcodeSalt"`
	PasscodeHash string    `json:"passcodeHash"`
	Revoked      bool      `json:"revoked"`
	CreatedBy    string    `json:"createdBy"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

func (l ReviewLink) RequiresPasscode() bool {
	return l.PasscodeHash != "" && l.PasscodeSalt != ""
}

type SafeReviewLink struct {
	ID               string    `json:"id"`
	ProjectID        string    `json:"projectId"`
	ScopeType        string    `json:"scopeType"`
	ScopeID          string    `json:"scopeId"`
	Label            string    `json:"label"`
	Revoked          bool      `json:"revoked"`
	CreatedBy        string    `json:"createdBy"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	PasscodeRequired bool      `json:"passcodeRequired"`
	URL              string    `json:"url,omitempty"`
}

func (l ReviewLink) Safe() SafeReviewLink {
	return SafeReviewLink{
		ID:               l.ID,
		ProjectID:        l.ProjectID,
		ScopeType:        l.ScopeType,
		ScopeID:          l.ScopeID,
		Label:            l.Label,
		Revoked:          l.Revoked,
		CreatedBy:        l.CreatedBy,
		CreatedAt:        l.CreatedAt,
		UpdatedAt:        l.UpdatedAt,
		PasscodeRequired: l.RequiresPasscode(),
	}
}

type ProjectSummary struct {
	Project Project `json:"project"`
	Role    string  `json:"role"`
	Assets  int     `json:"assets"`
}

type ProjectSnapshot struct {
	Project Project          `json:"project"`
	Role    string           `json:"role,omitempty"`
	Assets  []AssetSnapshot  `json:"assets"`
	Links   []SafeReviewLink `json:"links,omitempty"`
}

type AssetSnapshot struct {
	Asset    Asset             `json:"asset"`
	Versions []VersionSnapshot `json:"versions"`
}

type VersionSnapshot struct {
	Version   Version           `json:"version"`
	Comments  []CommentSnapshot `json:"comments"`
	Decisions []Decision        `json:"decisions"`
}

type CommentSnapshot struct {
	Comment     Comment      `json:"comment"`
	Annotations []Annotation `json:"annotations"`
}

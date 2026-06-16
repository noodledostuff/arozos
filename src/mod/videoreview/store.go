package videoreview

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	uuid "github.com/satori/go.uuid"

	db "imuslab.com/arozos/mod/database"
)

type Manager struct {
	database     *db.Database
	publicAccess sync.Map
}

func NewManager(database *db.Database) (*Manager, error) {
	if database == nil {
		return nil, errors.New("database is nil")
	}
	m := &Manager{database: database}
	if err := m.ensureTables(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) ensureTables() error {
	tables := []string{
		TableProjects,
		TableMembers,
		TableAssets,
		TableVersions,
		TableComments,
		TableAnnotations,
		TableDecisions,
		TableLinks,
		TableLinkTokens,
		TableProjectAssets,
		TableAssetVersions,
		TableVersionComments,
		TableCommentAnnotations,
		TableVersionDecisions,
		TableProjectMembers,
		TableProjectLinks,
	}
	for _, table := range tables {
		if !m.database.TableExists(table) {
			if err := m.database.NewTable(table); err != nil {
				return err
			}
		}
	}
	return nil
}

func newID() string {
	return uuid.NewV4().String()
}

func nowUTC() time.Time {
	return time.Now().UTC()
}

func normalizeText(value string, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func (m *Manager) CreateProject(owner string, title string, description string) (Project, error) {
	now := nowUTC()
	project := Project{
		ID:          newID(),
		Owner:       owner,
		Title:       normalizeText(title, "Untitled Review"),
		Description: strings.TrimSpace(description),
		Status:      "active",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := m.database.Write(TableProjects, project.ID, project); err != nil {
		return Project{}, err
	}
	member := Member{
		ID:            newID(),
		ProjectID:     project.ID,
		PrincipalType: PrincipalUser,
		Principal:     owner,
		Role:          RoleOwner,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := m.writeMember(member); err != nil {
		return Project{}, err
	}
	return project, nil
}

func (m *Manager) UpdateProject(project Project) error {
	project.UpdatedAt = nowUTC()
	return m.database.Write(TableProjects, project.ID, project)
}

func (m *Manager) GetProject(id string) (Project, error) {
	var project Project
	if strings.TrimSpace(id) == "" || !m.database.KeyExists(TableProjects, id) {
		return project, errors.New("project not found")
	}
	err := m.database.Read(TableProjects, id, &project)
	return project, err
}

func (m *Manager) ListProjectsForUser(username string, groups []string) ([]ProjectSummary, error) {
	entries, err := m.database.ListTable(TableProjects)
	if err != nil {
		return nil, err
	}
	summaries := []ProjectSummary{}
	for _, entry := range entries {
		var project Project
		if err := json.Unmarshal(entry[1], &project); err != nil {
			continue
		}
		if project.Archived {
			continue
		}
		role := m.RoleFor(project.ID, username, groups)
		if role == "" {
			continue
		}
		assets, _ := m.ListAssets(project.ID)
		summaries = append(summaries, ProjectSummary{
			Project: project,
			Role:    role,
			Assets:  len(assets),
		})
	}
	sort.Slice(summaries, func(i, j int) bool {
		return summaries[i].Project.UpdatedAt.After(summaries[j].Project.UpdatedAt)
	})
	return summaries, nil
}

func (m *Manager) AddMember(projectID string, principalType string, principal string, role string) (Member, error) {
	principalType = normalizePrincipalType(principalType)
	role = normalizeRole(role)
	if principal == "" || role == "" {
		return Member{}, errors.New("invalid member")
	}
	now := nowUTC()
	member := Member{
		ID:            newID(),
		ProjectID:     projectID,
		PrincipalType: principalType,
		Principal:     principal,
		Role:          role,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	return member, m.writeMember(member)
}

func (m *Manager) writeMember(member Member) error {
	if err := m.database.Write(TableMembers, member.ID, member); err != nil {
		return err
	}
	return addIndexValue(m.database, TableProjectMembers, member.ProjectID, member.ID)
}

func normalizePrincipalType(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == PrincipalGroup {
		return PrincipalGroup
	}
	return PrincipalUser
}

func normalizeRole(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case RoleOwner:
		return RoleOwner
	case RoleEditor:
		return RoleEditor
	case RoleReviewer:
		return RoleReviewer
	case RoleViewer:
		return RoleViewer
	default:
		return ""
	}
}

func (m *Manager) ListMembers(projectID string) ([]Member, error) {
	ids, err := getIndexValues(m.database, TableProjectMembers, projectID)
	if err != nil {
		return nil, err
	}
	members := []Member{}
	for _, id := range ids {
		if !m.database.KeyExists(TableMembers, id) {
			continue
		}
		var member Member
		if err := m.database.Read(TableMembers, id, &member); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, nil
}

func (m *Manager) CreateAsset(projectID string, title string) (Asset, error) {
	if _, err := m.GetProject(projectID); err != nil {
		return Asset{}, err
	}
	now := nowUTC()
	asset := Asset{
		ID:        newID(),
		ProjectID: projectID,
		Title:     normalizeText(title, "Untitled Asset"),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := m.database.Write(TableAssets, asset.ID, asset); err != nil {
		return Asset{}, err
	}
	if err := addIndexValue(m.database, TableProjectAssets, projectID, asset.ID); err != nil {
		return Asset{}, err
	}
	project, _ := m.GetProject(projectID)
	project.UpdatedAt = now
	_ = m.database.Write(TableProjects, project.ID, project)
	return asset, nil
}

func (m *Manager) GetAsset(id string) (Asset, error) {
	var asset Asset
	if strings.TrimSpace(id) == "" || !m.database.KeyExists(TableAssets, id) {
		return asset, errors.New("asset not found")
	}
	err := m.database.Read(TableAssets, id, &asset)
	return asset, err
}

func (m *Manager) ListAssets(projectID string) ([]Asset, error) {
	ids, err := getIndexValues(m.database, TableProjectAssets, projectID)
	if err != nil {
		return nil, err
	}
	assets := []Asset{}
	for _, id := range ids {
		if !m.database.KeyExists(TableAssets, id) {
			continue
		}
		var asset Asset
		if err := m.database.Read(TableAssets, id, &asset); err != nil {
			return nil, err
		}
		assets = append(assets, asset)
	}
	sort.SliceStable(assets, func(i, j int) bool {
		if assets[i].SortOrder == assets[j].SortOrder {
			return assets[i].CreatedAt.Before(assets[j].CreatedAt)
		}
		return assets[i].SortOrder < assets[j].SortOrder
	})
	return assets, nil
}

func (m *Manager) CreateVersion(assetID string, sourceOwner string, vpath string, filename string, createdBy string, notes string) (Version, error) {
	asset, err := m.GetAsset(assetID)
	if err != nil {
		return Version{}, err
	}
	versions, err := m.ListVersions(assetID)
	if err != nil {
		return Version{}, err
	}
	now := nowUTC()
	version := Version{
		ID:          newID(),
		AssetID:     assetID,
		VersionNum:  len(versions) + 1,
		SourceOwner: sourceOwner,
		VPath:       vpath,
		Filename:    normalizeText(filename, "Video"),
		CreatedBy:   createdBy,
		CreatedAt:   now,
		Notes:       strings.TrimSpace(notes),
	}
	if err := m.database.Write(TableVersions, version.ID, version); err != nil {
		return Version{}, err
	}
	if err := addIndexValue(m.database, TableAssetVersions, assetID, version.ID); err != nil {
		return Version{}, err
	}
	asset.CurrentVersionID = version.ID
	asset.UpdatedAt = now
	if err := m.database.Write(TableAssets, asset.ID, asset); err != nil {
		return Version{}, err
	}
	project, _ := m.GetProject(asset.ProjectID)
	project.UpdatedAt = now
	_ = m.database.Write(TableProjects, project.ID, project)
	return version, nil
}

func (m *Manager) GetVersion(id string) (Version, error) {
	var version Version
	if strings.TrimSpace(id) == "" || !m.database.KeyExists(TableVersions, id) {
		return version, errors.New("version not found")
	}
	err := m.database.Read(TableVersions, id, &version)
	return version, err
}

func (m *Manager) ListVersions(assetID string) ([]Version, error) {
	ids, err := getIndexValues(m.database, TableAssetVersions, assetID)
	if err != nil {
		return nil, err
	}
	versions := []Version{}
	for _, id := range ids {
		if !m.database.KeyExists(TableVersions, id) {
			continue
		}
		var version Version
		if err := m.database.Read(TableVersions, id, &version); err != nil {
			return nil, err
		}
		versions = append(versions, version)
	}
	sort.SliceStable(versions, func(i, j int) bool {
		return versions[i].VersionNum < versions[j].VersionNum
	})
	return versions, nil
}

func (m *Manager) CreateComment(input Comment) (Comment, error) {
	if _, err := m.GetVersion(input.VersionID); err != nil {
		return Comment{}, err
	}
	now := nowUTC()
	comment := input
	comment.ID = newID()
	comment.Body = strings.TrimSpace(comment.Body)
	if comment.Body == "" {
		return Comment{}, errors.New("comment body is empty")
	}
	if comment.Status == "" {
		comment.Status = CommentOpen
	}
	comment.CreatedAt = now
	comment.UpdatedAt = now
	if err := m.database.Write(TableComments, comment.ID, comment); err != nil {
		return Comment{}, err
	}
	if err := addIndexValue(m.database, TableVersionComments, comment.VersionID, comment.ID); err != nil {
		return Comment{}, err
	}
	return comment, nil
}

func (m *Manager) GetComment(id string) (Comment, error) {
	var comment Comment
	if strings.TrimSpace(id) == "" || !m.database.KeyExists(TableComments, id) {
		return comment, errors.New("comment not found")
	}
	err := m.database.Read(TableComments, id, &comment)
	return comment, err
}

func (m *Manager) ListComments(versionID string) ([]Comment, error) {
	ids, err := getIndexValues(m.database, TableVersionComments, versionID)
	if err != nil {
		return nil, err
	}
	comments := []Comment{}
	for _, id := range ids {
		if !m.database.KeyExists(TableComments, id) {
			continue
		}
		var comment Comment
		if err := m.database.Read(TableComments, id, &comment); err != nil {
			return nil, err
		}
		comments = append(comments, comment)
	}
	sort.SliceStable(comments, func(i, j int) bool {
		if comments[i].TimecodeMS == comments[j].TimecodeMS {
			return comments[i].CreatedAt.Before(comments[j].CreatedAt)
		}
		return comments[i].TimecodeMS < comments[j].TimecodeMS
	})
	return comments, nil
}

func (m *Manager) CreateAnnotation(input Annotation) (Annotation, error) {
	comment, err := m.GetComment(input.CommentID)
	if err != nil {
		return Annotation{}, err
	}
	if comment.ParentID != "" {
		return Annotation{}, errors.New("annotations attach to top-level comments")
	}
	if input.VersionID == "" {
		input.VersionID = comment.VersionID
	}
	if input.VersionID != comment.VersionID {
		return Annotation{}, errors.New("annotation version mismatch")
	}
	if !json.Valid(input.Shapes) {
		return Annotation{}, errors.New("invalid annotation shapes")
	}
	now := nowUTC()
	annotation := input
	annotation.ID = newID()
	annotation.CreatedAt = now
	annotation.UpdatedAt = now
	if err := m.database.Write(TableAnnotations, annotation.ID, annotation); err != nil {
		return Annotation{}, err
	}
	if err := addIndexValue(m.database, TableCommentAnnotations, annotation.CommentID, annotation.ID); err != nil {
		return Annotation{}, err
	}
	return annotation, nil
}

func (m *Manager) ListAnnotations(commentID string) ([]Annotation, error) {
	ids, err := getIndexValues(m.database, TableCommentAnnotations, commentID)
	if err != nil {
		return nil, err
	}
	annotations := []Annotation{}
	for _, id := range ids {
		if !m.database.KeyExists(TableAnnotations, id) {
			continue
		}
		var annotation Annotation
		if err := m.database.Read(TableAnnotations, id, &annotation); err != nil {
			return nil, err
		}
		annotations = append(annotations, annotation)
	}
	sort.SliceStable(annotations, func(i, j int) bool {
		return annotations[i].CreatedAt.Before(annotations[j].CreatedAt)
	})
	return annotations, nil
}

func (m *Manager) CreateDecision(input Decision) (Decision, error) {
	if _, err := m.GetVersion(input.VersionID); err != nil {
		return Decision{}, err
	}
	switch input.Decision {
	case DecisionApproved, DecisionChangesRequested:
	default:
		return Decision{}, errors.New("invalid decision")
	}
	now := nowUTC()
	decision := input
	decision.ID = newID()
	decision.CreatedAt = now
	decision.UpdatedAt = now
	if err := m.database.Write(TableDecisions, decision.ID, decision); err != nil {
		return Decision{}, err
	}
	if err := addIndexValue(m.database, TableVersionDecisions, decision.VersionID, decision.ID); err != nil {
		return Decision{}, err
	}
	return decision, nil
}

func (m *Manager) ListDecisions(versionID string) ([]Decision, error) {
	ids, err := getIndexValues(m.database, TableVersionDecisions, versionID)
	if err != nil {
		return nil, err
	}
	decisions := []Decision{}
	for _, id := range ids {
		if !m.database.KeyExists(TableDecisions, id) {
			continue
		}
		var decision Decision
		if err := m.database.Read(TableDecisions, id, &decision); err != nil {
			return nil, err
		}
		decisions = append(decisions, decision)
	}
	sort.SliceStable(decisions, func(i, j int) bool {
		return decisions[i].CreatedAt.Before(decisions[j].CreatedAt)
	})
	return decisions, nil
}

func (m *Manager) CreateLink(projectID string, label string, passcode string, createdBy string) (ReviewLink, string, error) {
	if _, err := m.GetProject(projectID); err != nil {
		return ReviewLink{}, "", err
	}
	token, err := randomURLToken(defaultTokenBytes)
	if err != nil {
		return ReviewLink{}, "", err
	}
	salt, passHash, err := newPasscodeHash(passcode)
	if err != nil {
		return ReviewLink{}, "", err
	}
	now := nowUTC()
	link := ReviewLink{
		ID:           newID(),
		TokenHash:    tokenHash(token),
		ProjectID:    projectID,
		ScopeType:    LinkScopeProject,
		ScopeID:      projectID,
		Label:        normalizeText(label, "Review link"),
		PasscodeSalt: salt,
		PasscodeHash: passHash,
		CreatedBy:    createdBy,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := m.database.Write(TableLinks, link.ID, link); err != nil {
		return ReviewLink{}, "", err
	}
	if err := m.database.Write(TableLinkTokens, link.TokenHash, link.ID); err != nil {
		return ReviewLink{}, "", err
	}
	if err := addIndexValue(m.database, TableProjectLinks, projectID, link.ID); err != nil {
		return ReviewLink{}, "", err
	}
	return link, token, nil
}

func (m *Manager) GetLink(id string) (ReviewLink, error) {
	var link ReviewLink
	if strings.TrimSpace(id) == "" || !m.database.KeyExists(TableLinks, id) {
		return link, errors.New("review link not found")
	}
	err := m.database.Read(TableLinks, id, &link)
	return link, err
}

func (m *Manager) GetLinkByToken(token string) (ReviewLink, error) {
	hash := tokenHash(token)
	if !m.database.KeyExists(TableLinkTokens, hash) {
		return ReviewLink{}, errors.New("review link not found")
	}
	linkID := ""
	if err := m.database.Read(TableLinkTokens, hash, &linkID); err != nil {
		return ReviewLink{}, err
	}
	return m.GetLink(linkID)
}

func (m *Manager) ListLinks(projectID string) ([]SafeReviewLink, error) {
	ids, err := getIndexValues(m.database, TableProjectLinks, projectID)
	if err != nil {
		return nil, err
	}
	links := []SafeReviewLink{}
	for _, id := range ids {
		link, err := m.GetLink(id)
		if err != nil {
			continue
		}
		links = append(links, link.Safe())
	}
	sort.SliceStable(links, func(i, j int) bool {
		return links[i].CreatedAt.After(links[j].CreatedAt)
	})
	return links, nil
}

func (m *Manager) RevokeLink(id string) error {
	link, err := m.GetLink(id)
	if err != nil {
		return err
	}
	link.Revoked = true
	link.UpdatedAt = nowUTC()
	return m.database.Write(TableLinks, link.ID, link)
}

func (m *Manager) ProjectSnapshot(projectID string, role string, includeLinks bool) (ProjectSnapshot, error) {
	project, err := m.GetProject(projectID)
	if err != nil {
		return ProjectSnapshot{}, err
	}
	assets, err := m.ListAssets(projectID)
	if err != nil {
		return ProjectSnapshot{}, err
	}
	snapshot := ProjectSnapshot{Project: project, Role: role}
	for _, asset := range assets {
		versions, err := m.ListVersions(asset.ID)
		if err != nil {
			return ProjectSnapshot{}, err
		}
		assetSnapshot := AssetSnapshot{Asset: asset}
		for _, version := range versions {
			comments, err := m.ListComments(version.ID)
			if err != nil {
				return ProjectSnapshot{}, err
			}
			versionSnapshot := VersionSnapshot{Version: version}
			for _, comment := range comments {
				annotations, err := m.ListAnnotations(comment.ID)
				if err != nil {
					return ProjectSnapshot{}, err
				}
				versionSnapshot.Comments = append(versionSnapshot.Comments, CommentSnapshot{
					Comment:     comment,
					Annotations: annotations,
				})
			}
			decisions, err := m.ListDecisions(version.ID)
			if err != nil {
				return ProjectSnapshot{}, err
			}
			versionSnapshot.Decisions = decisions
			assetSnapshot.Versions = append(assetSnapshot.Versions, versionSnapshot)
		}
		snapshot.Assets = append(snapshot.Assets, assetSnapshot)
	}
	if includeLinks {
		links, err := m.ListLinks(projectID)
		if err != nil {
			return ProjectSnapshot{}, err
		}
		snapshot.Links = links
	}
	return snapshot, nil
}

func addIndexValue(database *db.Database, table string, key string, value string) error {
	values, _ := getIndexValues(database, table, key)
	for _, existing := range values {
		if existing == value {
			return nil
		}
	}
	values = append(values, value)
	return database.Write(table, key, values)
}

func getIndexValues(database *db.Database, table string, key string) ([]string, error) {
	values := []string{}
	if strings.TrimSpace(key) == "" || !database.KeyExists(table, key) {
		return values, nil
	}
	if err := database.Read(table, key, &values); err != nil {
		return nil, err
	}
	return values, nil
}

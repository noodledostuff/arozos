package videoreview

import (
	"strings"

	"imuslab.com/arozos/mod/user"
)

func (m *Manager) RoleFor(projectID string, username string, groups []string) string {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(username) == "" {
		return ""
	}
	project, err := m.GetProject(projectID)
	if err == nil && project.Owner == username {
		return RoleOwner
	}
	members, err := m.ListMembers(projectID)
	if err != nil {
		return ""
	}
	best := ""
	for _, member := range members {
		switch member.PrincipalType {
		case PrincipalUser:
			if member.Principal != username {
				continue
			}
		case PrincipalGroup:
			if !stringInSlice(groups, member.Principal) {
				continue
			}
		default:
			continue
		}
		best = strongerRole(best, member.Role)
	}
	return best
}

func RoleForUser(m *Manager, projectID string, userinfo *user.User) string {
	if userinfo == nil {
		return ""
	}
	if userinfo.IsAdmin() {
		return RoleOwner
	}
	return m.RoleFor(projectID, userinfo.Username, userinfo.GetUserPermissionGroupNames())
}

func canView(role string) bool {
	return roleRank(role) >= roleRank(RoleViewer)
}

func canComment(role string) bool {
	return roleRank(role) >= roleRank(RoleReviewer)
}

func canEdit(role string) bool {
	return roleRank(role) >= roleRank(RoleEditor)
}

func canManage(role string) bool {
	return roleRank(role) >= roleRank(RoleOwner)
}

func roleRank(role string) int {
	switch role {
	case RoleOwner:
		return 4
	case RoleEditor:
		return 3
	case RoleReviewer:
		return 2
	case RoleViewer:
		return 1
	default:
		return 0
	}
}

func strongerRole(a string, b string) string {
	if roleRank(b) > roleRank(a) {
		return b
	}
	return a
}

func stringInSlice(values []string, value string) bool {
	for _, current := range values {
		if current == value {
			return true
		}
	}
	return false
}

func (m *Manager) RoleForVersion(versionID string, userinfo *user.User) (string, Project, Asset, Version, error) {
	version, err := m.GetVersion(versionID)
	if err != nil {
		return "", Project{}, Asset{}, Version{}, err
	}
	asset, err := m.GetAsset(version.AssetID)
	if err != nil {
		return "", Project{}, Asset{}, Version{}, err
	}
	project, err := m.GetProject(asset.ProjectID)
	if err != nil {
		return "", Project{}, Asset{}, Version{}, err
	}
	return RoleForUser(m, project.ID, userinfo), project, asset, version, nil
}

package videoreview

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	filesystem "imuslab.com/arozos/mod/filesystem"
	"imuslab.com/arozos/mod/user"
)

type Server struct {
	Manager     *Manager
	UserHandler *user.UserHandler
	PublicPage  string
}

func NewServer(manager *Manager, userHandler *user.UserHandler, publicPage string) *Server {
	return &Server{
		Manager:     manager,
		UserHandler: userHandler,
		PublicPage:  publicPage,
	}
}

func (s *Server) HandleListProjects(w http.ResponseWriter, r *http.Request) {
	userinfo, err := s.UserHandler.GetUserInfoFromRequest(w, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not logged in")
		return
	}
	projects, err := s.Manager.ListProjectsForUser(userinfo.Username, userinfo.GetUserPermissionGroupNames())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, projects)
}

func (s *Server) HandleCreateProject(w http.ResponseWriter, r *http.Request) {
	userinfo, err := s.UserHandler.GetUserInfoFromRequest(w, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not logged in")
		return
	}
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if err := decodeRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	project, err := s.Manager.CreateProject(userinfo.Username, req.Title, req.Description)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, project)
}

func (s *Server) HandleGetProject(w http.ResponseWriter, r *http.Request) {
	userinfo, err := s.UserHandler.GetUserInfoFromRequest(w, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not logged in")
		return
	}
	projectID := r.URL.Query().Get("id")
	role := RoleForUser(s.Manager, projectID, userinfo)
	if !canView(role) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	snapshot, err := s.Manager.ProjectSnapshot(projectID, role, canEdit(role))
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) HandleCreateAsset(w http.ResponseWriter, r *http.Request) {
	userinfo, err := s.UserHandler.GetUserInfoFromRequest(w, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not logged in")
		return
	}
	var req struct {
		ProjectID string `json:"projectId"`
		Title     string `json:"title"`
	}
	if err := decodeRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	role := RoleForUser(s.Manager, req.ProjectID, userinfo)
	if !canEdit(role) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	asset, err := s.Manager.CreateAsset(req.ProjectID, req.Title)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, asset)
}

func (s *Server) HandleCreateVersion(w http.ResponseWriter, r *http.Request) {
	userinfo, err := s.UserHandler.GetUserInfoFromRequest(w, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not logged in")
		return
	}
	var req struct {
		AssetID  string `json:"assetId"`
		VPath    string `json:"vpath"`
		Filename string `json:"filename"`
		Notes    string `json:"notes"`
	}
	if err := decodeRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	asset, err := s.Manager.GetAsset(req.AssetID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	role := RoleForUser(s.Manager, asset.ProjectID, userinfo)
	if !canEdit(role) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	if decodedVPath, decodeErr := url.QueryUnescape(req.VPath); decodeErr == nil {
		req.VPath = decodedVPath
	}
	if !userinfo.CanRead(req.VPath) {
		writeError(w, http.StatusForbidden, "file permission denied")
		return
	}
	filename := req.Filename
	if filename == "" {
		filename = filepath.Base(req.VPath)
	}
	version, err := s.Manager.CreateVersion(req.AssetID, userinfo.Username, req.VPath, filename, userinfo.Username, req.Notes)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, version)
}

func (s *Server) HandleCreateComment(w http.ResponseWriter, r *http.Request) {
	userinfo, err := s.UserHandler.GetUserInfoFromRequest(w, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not logged in")
		return
	}
	var req struct {
		VersionID  string `json:"versionId"`
		ParentID   string `json:"parentId"`
		TimecodeMS int64  `json:"timecodeMs"`
		Body       string `json:"body"`
	}
	if err := decodeRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	role, _, _, _, err := s.Manager.RoleForVersion(req.VersionID, userinfo)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if !canComment(role) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	comment, err := s.Manager.CreateComment(Comment{
		VersionID:  req.VersionID,
		ParentID:   req.ParentID,
		TimecodeMS: req.TimecodeMS,
		Body:       req.Body,
		AuthorType: AuthorUser,
		AuthorName: userinfo.Username,
		AuthorUser: userinfo.Username,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, comment)
}

func (s *Server) HandleCreateAnnotation(w http.ResponseWriter, r *http.Request) {
	userinfo, err := s.UserHandler.GetUserInfoFromRequest(w, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not logged in")
		return
	}
	var req struct {
		CommentID   string          `json:"commentId"`
		FrameWidth  int             `json:"frameWidth"`
		FrameHeight int             `json:"frameHeight"`
		Shapes      json.RawMessage `json:"shapes"`
	}
	if err := decodeRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	comment, err := s.Manager.GetComment(req.CommentID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	role, _, _, _, err := s.Manager.RoleForVersion(comment.VersionID, userinfo)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if !canComment(role) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	annotation, err := s.Manager.CreateAnnotation(Annotation{
		CommentID:   req.CommentID,
		VersionID:   comment.VersionID,
		FrameWidth:  req.FrameWidth,
		FrameHeight: req.FrameHeight,
		Shapes:      req.Shapes,
		AuthorType:  AuthorUser,
		AuthorName:  userinfo.Username,
		AuthorUser:  userinfo.Username,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, annotation)
}

func (s *Server) HandleCreateDecision(w http.ResponseWriter, r *http.Request) {
	userinfo, err := s.UserHandler.GetUserInfoFromRequest(w, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not logged in")
		return
	}
	var req struct {
		VersionID string `json:"versionId"`
		Decision  string `json:"decision"`
		Note      string `json:"note"`
	}
	if err := decodeRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	role, _, _, _, err := s.Manager.RoleForVersion(req.VersionID, userinfo)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if !canComment(role) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	decision, err := s.Manager.CreateDecision(Decision{
		VersionID:    req.VersionID,
		ReviewerType: AuthorUser,
		ReviewerKey:  userinfo.Username,
		ReviewerName: userinfo.Username,
		Decision:     req.Decision,
		Note:         req.Note,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, decision)
}

func (s *Server) HandleCreateLink(w http.ResponseWriter, r *http.Request) {
	userinfo, err := s.UserHandler.GetUserInfoFromRequest(w, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not logged in")
		return
	}
	var req struct {
		ProjectID string `json:"projectId"`
		Label     string `json:"label"`
		Passcode  string `json:"passcode"`
	}
	if err := decodeRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	role := RoleForUser(s.Manager, req.ProjectID, userinfo)
	if !canEdit(role) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	link, token, err := s.Manager.CreateLink(req.ProjectID, req.Label, req.Passcode, userinfo.Username)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	safe := link.Safe()
	safe.URL = "/review/" + token
	writeJSON(w, http.StatusOK, safe)
}

func (s *Server) HandleRevokeLink(w http.ResponseWriter, r *http.Request) {
	userinfo, err := s.UserHandler.GetUserInfoFromRequest(w, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not logged in")
		return
	}
	var req struct {
		LinkID string `json:"linkId"`
	}
	if err := decodeRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	link, err := s.Manager.GetLink(req.LinkID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	role := RoleForUser(s.Manager, link.ProjectID, userinfo)
	if !canManage(role) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	if err := s.Manager.RevokeLink(req.LinkID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "OK"})
}

func (s *Server) HandleInternalMedia(w http.ResponseWriter, r *http.Request) {
	userinfo, err := s.UserHandler.GetUserInfoFromRequest(w, r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "user not logged in")
		return
	}
	versionID := r.URL.Query().Get("versionId")
	role, _, _, version, err := s.Manager.RoleForVersion(versionID, userinfo)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if !canView(role) {
		writeError(w, http.StatusForbidden, "permission denied")
		return
	}
	s.serveVersionMedia(w, r, version)
}

func (s *Server) HandlePublicPage(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimPrefix(r.URL.Path, "/review/")
	token = strings.Trim(token, "/")
	if token == "" || strings.Contains(token, "/") {
		http.NotFound(w, r)
		return
	}
	if _, err := s.Manager.GetLinkByToken(token); err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, s.PublicPage)
}

func (s *Server) HandlePublicBootstrap(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	nonce := r.URL.Query().Get("nonce")
	link, err := s.Manager.GetLinkByToken(token)
	if err != nil || link.Revoked {
		writeError(w, http.StatusNotFound, "review link not found")
		return
	}
	if link.RequiresPasscode() {
		if _, err := s.Manager.validatePublicAccess(token, nonce); err != nil {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"passcodeRequired": true,
				"locked":           true,
				"link":             link.Safe(),
			})
			return
		}
	}
	snapshot, err := s.Manager.ProjectSnapshot(link.ProjectID, RoleReviewer, false)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"passcodeRequired": link.RequiresPasscode(),
		"locked":           false,
		"link":             link.Safe(),
		"snapshot":         snapshot,
	})
}

func (s *Server) HandlePublicUnlock(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Passcode string `json:"passcode"`
	}
	if err := decodeRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	link, err := s.Manager.GetLinkByToken(req.Token)
	if err != nil || link.Revoked {
		writeError(w, http.StatusNotFound, "review link not found")
		return
	}
	if !checkPasscode(link.PasscodeSalt, link.PasscodeHash, req.Passcode) {
		writeError(w, http.StatusForbidden, "invalid passcode")
		return
	}
	nonce, access, err := s.Manager.issuePublicAccess(link)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"nonce":     nonce,
		"expiresAt": access.ExpiresAt,
	})
}

func (s *Server) HandlePublicCreateComment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		Nonce       string `json:"nonce"`
		VersionID   string `json:"versionId"`
		ParentID    string `json:"parentId"`
		TimecodeMS  int64  `json:"timecodeMs"`
		Body        string `json:"body"`
		AuthorName  string `json:"authorName"`
		AuthorEmail string `json:"authorEmail"`
	}
	if err := decodeRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.validatePublicVersionAccess(req.Token, req.Nonce, req.VersionID); err != nil {
		writeError(w, publicErrorStatus(err), err.Error())
		return
	}
	comment, err := s.Manager.CreateComment(Comment{
		VersionID:   req.VersionID,
		ParentID:    req.ParentID,
		TimecodeMS:  req.TimecodeMS,
		Body:        req.Body,
		AuthorType:  AuthorPublic,
		AuthorName:  normalizeText(req.AuthorName, "Reviewer"),
		AuthorEmail: strings.TrimSpace(req.AuthorEmail),
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, comment)
}

func (s *Server) HandlePublicCreateAnnotation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string          `json:"token"`
		Nonce       string          `json:"nonce"`
		CommentID   string          `json:"commentId"`
		FrameWidth  int             `json:"frameWidth"`
		FrameHeight int             `json:"frameHeight"`
		Shapes      json.RawMessage `json:"shapes"`
		AuthorName  string          `json:"authorName"`
		AuthorEmail string          `json:"authorEmail"`
	}
	if err := decodeRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	comment, err := s.Manager.GetComment(req.CommentID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err := s.validatePublicVersionAccess(req.Token, req.Nonce, comment.VersionID); err != nil {
		writeError(w, publicErrorStatus(err), err.Error())
		return
	}
	annotation, err := s.Manager.CreateAnnotation(Annotation{
		CommentID:   req.CommentID,
		VersionID:   comment.VersionID,
		FrameWidth:  req.FrameWidth,
		FrameHeight: req.FrameHeight,
		Shapes:      req.Shapes,
		AuthorType:  AuthorPublic,
		AuthorName:  normalizeText(req.AuthorName, "Reviewer"),
		AuthorEmail: strings.TrimSpace(req.AuthorEmail),
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, annotation)
}

func (s *Server) HandlePublicCreateDecision(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token       string `json:"token"`
		Nonce       string `json:"nonce"`
		VersionID   string `json:"versionId"`
		Decision    string `json:"decision"`
		Note        string `json:"note"`
		AuthorName  string `json:"authorName"`
		AuthorEmail string `json:"authorEmail"`
	}
	if err := decodeRequest(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.validatePublicVersionAccess(req.Token, req.Nonce, req.VersionID); err != nil {
		writeError(w, publicErrorStatus(err), err.Error())
		return
	}
	name := normalizeText(req.AuthorName, "Reviewer")
	key := strings.TrimSpace(req.AuthorEmail)
	if key == "" {
		key = name
	}
	decision, err := s.Manager.CreateDecision(Decision{
		VersionID:    req.VersionID,
		ReviewerType: AuthorPublic,
		ReviewerKey:  key,
		ReviewerName: name,
		Decision:     req.Decision,
		Note:         req.Note,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, decision)
}

func (s *Server) HandlePublicMedia(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	nonce := r.URL.Query().Get("nonce")
	versionID := r.URL.Query().Get("versionId")
	if err := s.validatePublicVersionAccess(token, nonce, versionID); err != nil {
		writeError(w, publicErrorStatus(err), err.Error())
		return
	}
	version, err := s.Manager.GetVersion(versionID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	s.serveVersionMedia(w, r, version)
}

func (s *Server) validatePublicVersionAccess(token string, nonce string, versionID string) error {
	link, err := s.Manager.validatePublicAccess(token, nonce)
	if err != nil {
		return err
	}
	version, err := s.Manager.GetVersion(versionID)
	if err != nil {
		return err
	}
	asset, err := s.Manager.GetAsset(version.AssetID)
	if err != nil {
		return err
	}
	if asset.ProjectID != link.ProjectID {
		return errors.New("version is outside this review link")
	}
	return nil
}

func (s *Server) serveVersionMedia(w http.ResponseWriter, r *http.Request, version Version) {
	owner, err := s.UserHandler.GetUserInfoFromUsername(version.SourceOwner)
	if err != nil {
		writeError(w, http.StatusNotFound, "source owner not found")
		return
	}
	fsh, err := owner.GetFileSystemHandlerFromVirtualPath(version.VPath)
	if err != nil {
		writeError(w, http.StatusNotFound, "source file system not found")
		return
	}
	realPath, err := fsh.FileSystemAbstraction.VirtualPathToRealPath(version.VPath, owner.Username)
	if err != nil {
		writeError(w, http.StatusNotFound, "source file not found")
		return
	}
	if !fsh.FileSystemAbstraction.FileExists(realPath) || fsh.FileSystemAbstraction.IsDir(realPath) {
		writeError(w, http.StatusNotFound, "source file not found")
		return
	}
	contentType := mime.TypeByExtension(filepath.Ext(realPath))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Accept-Ranges", "bytes")
	if fsh.RequireBuffer || !filesystem.FileExists(realPath) {
		size := fsh.FileSystemAbstraction.GetFileSize(realPath)
		if size > 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		}
		stream, err := fsh.FileSystemAbstraction.ReadStream(realPath)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer stream.Close()
		io.Copy(w, stream)
		return
	}
	http.ServeFile(w, r, realPath)
}

func decodeRequest(r *http.Request, out interface{}) error {
	if r.Body != nil && strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		defer r.Body.Close()
		return json.NewDecoder(r.Body).Decode(out)
	}
	if err := r.ParseForm(); err != nil {
		return err
	}
	data := map[string]string{}
	for key, values := range r.Form {
		if len(values) > 0 {
			data[key] = values[0]
		}
	}
	raw, _ := json.Marshal(data)
	return json.Unmarshal(raw, out)
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func publicErrorStatus(err error) int {
	if err == nil {
		return http.StatusOK
	}
	switch err.Error() {
	case "passcode required", "invalid access token", "access token expired":
		return http.StatusForbidden
	case "review link not found", "version not found":
		return http.StatusNotFound
	default:
		return http.StatusBadRequest
	}
}

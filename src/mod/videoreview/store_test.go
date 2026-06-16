//go:build !mipsle && !riscv64
// +build !mipsle,!riscv64

package videoreview

import (
	"encoding/json"
	"path/filepath"
	"testing"

	db "imuslab.com/arozos/mod/database"
)

func newTestManager(t *testing.T) (*Manager, func()) {
	t.Helper()
	database, err := db.NewDatabase(filepath.Join(t.TempDir(), "review.db"), false)
	if err != nil {
		t.Fatalf("NewDatabase returned error: %v", err)
	}
	manager, err := NewManager(database)
	if err != nil {
		database.Close()
		t.Fatalf("NewManager returned error: %v", err)
	}
	return manager, database.Close
}

func TestNewManagerCreatesTables(t *testing.T) {
	manager, cleanup := newTestManager(t)
	defer cleanup()

	for _, table := range []string{TableProjects, TableAssets, TableVersions, TableComments, TableAnnotations, TableLinks} {
		if !manager.database.TableExists(table) {
			t.Fatalf("expected table %s to exist", table)
		}
	}
}

func TestProjectSnapshotIncludesVersionCommentsAndAnnotations(t *testing.T) {
	manager, cleanup := newTestManager(t)
	defer cleanup()

	project, err := manager.CreateProject("alice", "Launch Cut", "Homepage video")
	if err != nil {
		t.Fatalf("CreateProject returned error: %v", err)
	}
	asset, err := manager.CreateAsset(project.ID, "Hero")
	if err != nil {
		t.Fatalf("CreateAsset returned error: %v", err)
	}
	version, err := manager.CreateVersion(asset.ID, "alice", "user:/Videos/hero.mp4", "hero.mp4", "alice", "first pass")
	if err != nil {
		t.Fatalf("CreateVersion returned error: %v", err)
	}
	comment, err := manager.CreateComment(Comment{
		VersionID:  version.ID,
		TimecodeMS: 12500,
		Body:       "Tighten this transition",
		AuthorType: AuthorUser,
		AuthorName: "alice",
		AuthorUser: "alice",
	})
	if err != nil {
		t.Fatalf("CreateComment returned error: %v", err)
	}
	shapes := json.RawMessage(`[{"type":"pen","points":[{"x":0.1,"y":0.2},{"x":0.3,"y":0.4}]}]`)
	if _, err := manager.CreateAnnotation(Annotation{
		CommentID:   comment.ID,
		VersionID:   version.ID,
		FrameWidth:  1920,
		FrameHeight: 1080,
		Shapes:      shapes,
		AuthorType:  AuthorUser,
		AuthorName:  "alice",
		AuthorUser:  "alice",
	}); err != nil {
		t.Fatalf("CreateAnnotation returned error: %v", err)
	}

	snapshot, err := manager.ProjectSnapshot(project.ID, RoleOwner, true)
	if err != nil {
		t.Fatalf("ProjectSnapshot returned error: %v", err)
	}
	if len(snapshot.Assets) != 1 {
		t.Fatalf("expected 1 asset, got %d", len(snapshot.Assets))
	}
	if len(snapshot.Assets[0].Versions) != 1 {
		t.Fatalf("expected 1 version, got %d", len(snapshot.Assets[0].Versions))
	}
	comments := snapshot.Assets[0].Versions[0].Comments
	if len(comments) != 1 {
		t.Fatalf("expected 1 comment, got %d", len(comments))
	}
	if comments[0].Comment.TimecodeMS != 12500 {
		t.Errorf("expected timecode 12500, got %d", comments[0].Comment.TimecodeMS)
	}
	if len(comments[0].Annotations) != 1 {
		t.Fatalf("expected 1 annotation, got %d", len(comments[0].Annotations))
	}
}

func TestRoleForUsesOwnerUserAndGroupMembers(t *testing.T) {
	manager, cleanup := newTestManager(t)
	defer cleanup()

	project, err := manager.CreateProject("alice", "Edit", "")
	if err != nil {
		t.Fatalf("CreateProject returned error: %v", err)
	}
	if role := manager.RoleFor(project.ID, "alice", nil); role != RoleOwner {
		t.Fatalf("expected owner role, got %q", role)
	}
	if _, err := manager.AddMember(project.ID, PrincipalUser, "bob", RoleReviewer); err != nil {
		t.Fatalf("AddMember user returned error: %v", err)
	}
	if _, err := manager.AddMember(project.ID, PrincipalGroup, "marketing", RoleViewer); err != nil {
		t.Fatalf("AddMember group returned error: %v", err)
	}
	if role := manager.RoleFor(project.ID, "bob", nil); role != RoleReviewer {
		t.Fatalf("expected reviewer role, got %q", role)
	}
	if role := manager.RoleFor(project.ID, "carol", []string{"marketing"}); role != RoleViewer {
		t.Fatalf("expected viewer role, got %q", role)
	}
}

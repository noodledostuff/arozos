//go:build !mipsle && !riscv64
// +build !mipsle,!riscv64

package videoreview

import "testing"

func TestCreateLinkAllowsOptionalPasscode(t *testing.T) {
	manager, cleanup := newTestManager(t)
	defer cleanup()

	project, err := manager.CreateProject("alice", "Review", "")
	if err != nil {
		t.Fatalf("CreateProject returned error: %v", err)
	}
	link, token, err := manager.CreateLink(project.ID, "Open", "", "alice")
	if err != nil {
		t.Fatalf("CreateLink returned error: %v", err)
	}
	if token == "" {
		t.Fatal("expected token")
	}
	if link.RequiresPasscode() {
		t.Fatal("did not expect passcode requirement")
	}
	loaded, err := manager.GetLinkByToken(token)
	if err != nil {
		t.Fatalf("GetLinkByToken returned error: %v", err)
	}
	if loaded.ID != link.ID {
		t.Fatalf("expected link %s, got %s", link.ID, loaded.ID)
	}
}

func TestPasscodeProtectedLinkRequiresUnlockNonce(t *testing.T) {
	manager, cleanup := newTestManager(t)
	defer cleanup()

	project, err := manager.CreateProject("alice", "Review", "")
	if err != nil {
		t.Fatalf("CreateProject returned error: %v", err)
	}
	link, token, err := manager.CreateLink(project.ID, "Protected", "secret", "alice")
	if err != nil {
		t.Fatalf("CreateLink returned error: %v", err)
	}
	if !link.RequiresPasscode() {
		t.Fatal("expected passcode requirement")
	}
	if checkPasscode(link.PasscodeSalt, link.PasscodeHash, "wrong") {
		t.Fatal("wrong passcode should fail")
	}
	if !checkPasscode(link.PasscodeSalt, link.PasscodeHash, "secret") {
		t.Fatal("correct passcode should pass")
	}
	if _, err := manager.validatePublicAccess(token, ""); err == nil {
		t.Fatal("expected locked link to reject missing nonce")
	}
	nonce, _, err := manager.issuePublicAccess(link)
	if err != nil {
		t.Fatalf("issuePublicAccess returned error: %v", err)
	}
	unlocked, err := manager.validatePublicAccess(token, nonce)
	if err != nil {
		t.Fatalf("validatePublicAccess returned error: %v", err)
	}
	if unlocked.ID != link.ID {
		t.Fatalf("expected unlocked link %s, got %s", link.ID, unlocked.ID)
	}
}

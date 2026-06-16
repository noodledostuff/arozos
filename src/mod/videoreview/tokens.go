package videoreview

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	defaultTokenBytes = 24
	defaultSaltBytes  = 16
	nonceTTL          = 12 * time.Hour
)

type PublicAccess struct {
	LinkID    string
	TokenHash string
	ExpiresAt time.Time
}

func randomURLToken(byteLen int) (string, error) {
	if byteLen <= 0 {
		byteLen = defaultTokenBytes
	}
	buf := make([]byte, byteLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newPasscodeHash(passcode string) (string, string, error) {
	passcode = strings.TrimSpace(passcode)
	if passcode == "" {
		return "", "", nil
	}
	salt, err := randomURLToken(defaultSaltBytes)
	if err != nil {
		return "", "", err
	}
	return salt, hashPasscode(salt, passcode), nil
}

func hashPasscode(salt string, passcode string) string {
	sum := sha256.Sum256([]byte(salt + "\x00" + passcode))
	return hex.EncodeToString(sum[:])
}

func checkPasscode(salt string, expectedHash string, passcode string) bool {
	if salt == "" || expectedHash == "" {
		return passcode == ""
	}
	actual := hashPasscode(salt, passcode)
	return subtle.ConstantTimeCompare([]byte(actual), []byte(expectedHash)) == 1
}

func (m *Manager) issuePublicAccess(link ReviewLink) (string, PublicAccess, error) {
	nonce, err := randomURLToken(defaultTokenBytes)
	if err != nil {
		return "", PublicAccess{}, err
	}
	access := PublicAccess{
		LinkID:    link.ID,
		TokenHash: link.TokenHash,
		ExpiresAt: time.Now().Add(nonceTTL),
	}
	m.publicAccess.Store(nonce, access)
	return nonce, access, nil
}

func (m *Manager) validatePublicAccess(token string, nonce string) (ReviewLink, error) {
	link, err := m.GetLinkByToken(token)
	if err != nil {
		return ReviewLink{}, err
	}
	if link.Revoked {
		return ReviewLink{}, errors.New("review link has been revoked")
	}
	if !link.RequiresPasscode() {
		return link, nil
	}
	if nonce == "" {
		return ReviewLink{}, errors.New("passcode required")
	}
	raw, ok := m.publicAccess.Load(nonce)
	if !ok {
		return ReviewLink{}, errors.New("invalid access token")
	}
	access := raw.(PublicAccess)
	if time.Now().After(access.ExpiresAt) {
		m.publicAccess.Delete(nonce)
		return ReviewLink{}, errors.New("access token expired")
	}
	if access.LinkID != link.ID || access.TokenHash != link.TokenHash {
		return ReviewLink{}, errors.New("invalid access token")
	}
	return link, nil
}

func (m *Manager) CleanupPublicAccess() {
	now := time.Now()
	m.publicAccess.Range(func(key, value interface{}) bool {
		access := value.(PublicAccess)
		if now.After(access.ExpiresAt) {
			m.publicAccess.Delete(key)
		}
		return true
	})
}

type accessMap interface {
	Store(key, value interface{})
	Load(key interface{}) (value interface{}, ok bool)
	Delete(key interface{})
	Range(f func(key, value interface{}) bool)
}

var _ accessMap = (*sync.Map)(nil)

package account

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"net/url"
	"time"
)

const maxTokenLength = 128

// newToken 產生一次性 token。原文只放進信件，資料庫只存雜湊。
func (s *Service) newToken(lifetime time.Duration) (plain, hash string, expiresAt time.Time, err error) {
	bytes := make([]byte, 32)
	if _, err = io.ReadFull(s.random, bytes); err != nil {
		return "", "", time.Time{}, err
	}
	plain = base64.RawURLEncoding.EncodeToString(bytes)
	return plain, hashToken(plain), s.now().UTC().Add(lifetime), nil
}

func hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func plausibleToken(token string) bool {
	return token != "" && len(token) <= maxTokenLength
}

func (s *Service) tokenURL(path, token string) string {
	return s.baseURL + path + "?token=" + url.QueryEscape(token)
}

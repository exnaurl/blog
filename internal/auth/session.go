package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	CookieName = "blog_session"
	sessionTTL = 7 * 24 * time.Hour
)

type Manager struct {
	key []byte
	secure bool
}

func NewManager(secret string, secure bool) *Manager {
	return &Manager{
		key:    []byte(secret),
		secure: secure,
	}
}

func (m *Manager) Issue(username string) string {
	exp := time.Now().Add(sessionTTL).Unix()

	payload := base64.RawURLEncoding.EncodeToString([]byte(username+"|"+strconv.FormatInt(exp, 10)))
	mac := hmac.New(sha256.New, m.key)
	mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig
}

func  (m *Manager) Parse(v string) (string, bool) {
	parts := strings.SplitN(v, ".", 2)
	if len(parts) != 2 {
		return "", false
	}

	mac := hmac.New(sha256.New, m.key)
	mac.Write([]byte(parts[0]))

	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(expected), []byte(parts[1])) != 1 {
		return "", false
	}

	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", false
	}
	
	s := string(raw)
	i := strings.LastIndex(s, "|")
	if i < 0 {
		return "", false
	}

	exp, err := strconv.ParseInt(s[i+1:], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return "", false
	}
	return s[:i], true
}

func (m *Manager) Cookie(username string) *http.Cookie {
	return &http.Cookie{
		Name: CookieName,
		Value: 	  m.Issue(username),
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
		Expires:  time.Now().Add(sessionTTL),
	}
}

func (m *Manager) ClearCookie() *http.Cookie {
	return &http.Cookie{
		Name: 	  CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
	}
}
package controller

import (
	"errors"
	"net/http"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const sessionAuthVersionKey = "auth_version"

func sessionAuthVersion(session sessions.Session) int64 {
	return authVersionValue(session.Get(sessionAuthVersionKey))
}

func authVersionValue(value interface{}) int64 {
	switch version := value.(type) {
	case int64:
		if version > 0 {
			return version
		}
	case int:
		if version > 0 {
			return int64(version)
		}
	}
	// Sessions created before auth_version was added are version zero.
	return 0
}

func setSessionAuthVersion(session sessions.Session, version int64) {
	session.Set(sessionAuthVersionKey, version)
}

func (e *Env) currentAuthVersion(userID string) (int64, error) {
	user, err := e.GetUserByID(userID)
	if err != nil {
		return 0, err
	}
	if user == nil {
		return 0, gorm.ErrRecordNotFound
	}
	return user.AuthVersion, nil
}

func (e Env) AuthRequired(c *gin.Context) {
	session := sessions.Default(c)
	userID, ok := session.Get(UserKey).(string)
	if !ok || userID == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}

	version := sessionAuthVersion(session)
	currentVersion, err := e.currentAuthVersion(userID)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "authentication is temporarily unavailable"})
			return
		}
		clearLoginSession(c, session, e.cookieSecure)
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	if version != currentVersion {
		clearLoginSession(c, session, e.cookieSecure)
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "login session is no longer valid"})
		return
	}
	c.Next()
}

func clearLoginSession(c *gin.Context, session sessions.Session, secure bool) {
	session.Delete(UserKey)
	session.Delete(sessionAuthVersionKey)
	_ = session.Save()
	c.SetCookie(UserNameKey, "", -1, "/", "", secure, true)
}

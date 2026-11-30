package auth

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt"
	"github.com/google/uuid"
)

type Claims struct {
	UserID       uint   `json:"user_id"`
	JTI          string `json:"jti"`
	ActiveOrgID  *uint  `json:"active_org_id,omitempty"`
	IsSuperAdmin bool   `json:"is_super_admin"`
	Exp          int64  `json:"exp"`
}

func GenerateToken(secret string, userID uint, activeOrgID *uint, isSuperAdmin bool, ttl time.Duration) (tokenStr string, jti string, expiresAt time.Time, err error) {
	jti = uuid.NewString()
	expiresAt = time.Now().Add(ttl)

	mapClaims := jwt.MapClaims{
		"user_id":        userID,
		"jti":            jti,
		"is_super_admin": isSuperAdmin,
		"exp":            expiresAt.Unix(),
	}
	if activeOrgID != nil {
		mapClaims["active_org_id"] = *activeOrgID
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, mapClaims)
	tokenStr, err = tok.SignedString([]byte(secret))
	return tokenStr, jti, expiresAt, err
}

func ParseToken(secret, tokenStr string) (*Claims, error) {
	tok, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil || !tok.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	mc, ok := tok.Claims.(jwt.MapClaims)
	if !ok {
		return nil, fmt.Errorf("invalid claims")
	}

	uidFloat, ok := mc["user_id"].(float64)
	if !ok {
		return nil, fmt.Errorf("missing user_id")
	}
	jti, ok := mc["jti"].(string)
	if !ok || jti == "" {
		return nil, fmt.Errorf("missing jti")
	}
	isSuper, _ := mc["is_super_admin"].(bool)
	expFloat, _ := mc["exp"].(float64)

	var activeOrgID *uint
	if rawOrg, exists := mc["active_org_id"]; exists && rawOrg != nil {
		if f, ok := rawOrg.(float64); ok && f > 0 {
			val := uint(f)
			activeOrgID = &val
		}
	}

	return &Claims{
		UserID:       uint(uidFloat),
		JTI:          jti,
		ActiveOrgID:  activeOrgID,
		IsSuperAdmin: isSuper,
		Exp:          int64(expFloat),
	}, nil
}

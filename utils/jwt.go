package utils

import (
	"os"
	"time"

	"github.com/golang-jwt/jwt"
)

func getSecurityKey() []byte {
	key := os.Getenv("ScurityKey")
	if key == "" {
		key = os.Getenv("JWT_SECRET")
	}
	return []byte(key)
}

func GenrateToken(id uint, role string) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"user_id": id,
		"role":    role,
		"exp":     time.Now().Add(24 * time.Hour).Unix(),
	})
	return token.SignedString(getSecurityKey())
}

func ExtractSecriteKey(token *jwt.Token) (interface{}, error) {
	return getSecurityKey(), nil
}




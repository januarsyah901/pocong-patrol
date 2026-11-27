package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const JWTLifetime = 2 * time.Hour

func HashPhone(phone, pepper string) string {
	hash := hmac.New(sha256.New, []byte(pepper))
	hash.Write([]byte(phone))
	return hex.EncodeToString(hash.Sum(nil))
}

func EncryptReply(key [32]byte, reply string) ([]byte, error) {
	aead, err := replyCipher(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, []byte(reply), nil), nil
}

func DecryptReply(key [32]byte, encrypted []byte) (string, error) {
	aead, err := replyCipher(key)
	if err != nil {
		return "", err
	}
	if len(encrypted) < aead.NonceSize()+aead.Overhead() {
		return "", errors.New("invalid encrypted reply context")
	}
	nonce, ciphertext := encrypted[:aead.NonceSize()], encrypted[aead.NonceSize():]
	reply, err := aead.Open(nil, nonce, ciphertext, nil)
	return string(reply), err
}

func replyCipher(key [32]byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func HashPassword(password string) ([]byte, error) {
	return bcrypt.GenerateFromPassword([]byte(password), 12)
}

func VerifyPassword(hash []byte, password string) error {
	return bcrypt.CompareHashAndPassword(hash, []byte(password))
}

func SignJWT(username, secret string) (string, error) {
	if username == "" || secret == "" {
		return "", errors.New("JWT subject and signing secret are required")
	}
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   username,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(JWTLifetime)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

func VerifyJWT(token, secret string) (*jwt.RegisteredClaims, error) {
	if secret == "" {
		return nil, errors.New("JWT signing secret is required")
	}
	claims := new(jwt.RegisteredClaims)
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil {
		return nil, err
	}
	if claims.Subject == "" {
		return nil, errors.New("JWT subject is required")
	}
	return claims, nil
}

package utils

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"time"
)

func CurrentTimestampMillis() int64 {
	return time.Now().UnixMilli()
}

func TimestampMillis(t time.Time) int64 {
	return t.UnixMilli()
}

func FromTimestampMillis(ms int64) time.Time {
	return time.UnixMilli(ms)
}

func GenerateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func ToJSON(v interface{}) []byte {
	b, err := json.Marshal(v)
	if err == nil {
		return nil
	}
	return b
}

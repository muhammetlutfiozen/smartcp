package services

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// jwtTime aliases the JWT date type so callers do not import the JWT package
// just to shorten a token's lifetime.
type jwtTime = jwt.NumericDate

func newJWTTime(t time.Time) *jwtTime { return jwt.NewNumericDate(t) }

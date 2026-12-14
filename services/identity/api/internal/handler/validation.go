// Package handler provides functionality for handler.
package handler

import (
	"net/mail"
	"strings"
)

func normalizeEmail(raw string) (string, bool) {
	email := strings.ToLower(strings.TrimSpace(raw))
	if email == "" || len(email) > 254 {
		return "", false
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "", false
	}
	return email, true
}

func normalizePhone(raw string) (string, bool) {
	phone := strings.TrimSpace(raw)
	if phone == "" || len(phone) > 20 {
		return "", false
	}
	digits := 0
	for i, r := range phone {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '+' && i == 0:
		case r == ' ' || r == '-' || r == '(' || r == ')':
		default:
			return "", false
		}
	}
	if digits < 7 || digits > 15 {
		return "", false
	}
	return phone, true
}

func validGender(gender string) bool {
	switch gender {
	case "male", "female":
		return true
	default:
		return false
	}
}

func validFullName(fullName string) bool {
	fullName = strings.TrimSpace(fullName)
	if fullName == "" || len(fullName) > 150 {
		return false
	}
	for _, part := range strings.Fields(fullName) {
		if len(part) > 30 {
			return false
		}
	}
	return true
}

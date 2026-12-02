// Package db provides shared database utilities.
package db

import "strings"

// ToPgx5URL converts a postgres:// or postgresql:// URL to a pgx5:// URL
// suitable for use with golang-migrate's pgx5 driver.
func ToPgx5URL(url string) string {
	if strings.HasPrefix(url, "pgx5://") {
		return url
	}
	if newURL, hasPrefix := strings.CutPrefix(url, "postgresql://"); hasPrefix {
		return "pgx5://" + newURL
	}
	return "pgx5://" + strings.TrimPrefix(url, "postgres://")
}

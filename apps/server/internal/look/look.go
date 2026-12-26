// Package look validates the icon and color a user gives to a wallet, category or goal.
package look

import (
	"regexp"

	"simo-online/server/internal/apperr"
)

var (
	iconPattern  = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)
	colorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
)

// Check records an unusable icon key or color. The icon set itself lives in
// packages/icons, so new icons need no server change.
func Check(check *apperr.Checker, icon, color string) {
	check.Require(iconPattern.MatchString(icon), "icon", "INVALID")
	check.Require(colorPattern.MatchString(color), "color", "INVALID")
}

package output

import (
	"fmt"
	"strconv"
	"strings"
)

// FormatNumber returns an integer formatted with thousands separators.
func FormatNumber(n int) string {
	s := strconv.Itoa(n)
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// FormatCurrency formats a USD amount like $12.34.
func FormatCurrency(v float64) string {
	return fmt.Sprintf("$%.2f", v)
}

// JoinModels joins model names with comma-space; returns "-" when empty.
func JoinModels(models []string) string {
	if len(models) == 0 {
		return "-"
	}
	return strings.Join(models, ", ")
}

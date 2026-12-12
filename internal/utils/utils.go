package utils

import "strings"

func Joinln(s ...string) string {
	return strings.Join(s, "\n")
}

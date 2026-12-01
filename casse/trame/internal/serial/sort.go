//go:build windows

package serial

import (
	"sort"
	"strconv"
	"strings"
)

func comNum(s string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(strings.ToUpper(s), "COM"))
	if err != nil {
		return 1 << 20
	}
	return n
}

func sortPorts(p []string) {
	sort.Slice(p, func(i, j int) bool {
		a, b := comNum(p[i]), comNum(p[j])
		if a != b {
			return a < b
		}
		return p[i] < p[j]
	})
}

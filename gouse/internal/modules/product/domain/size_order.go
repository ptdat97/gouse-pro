package domain

import (
	"slices"
	"strconv"
	"strings"
)

// letterSizes là thứ tự size chữ từ nhỏ tới lớn.
var letterSizes = []string{"xxs", "xs", "s", "m", "l", "xl", "xxl", "2xl", "xxxl", "3xl", "4xl", "5xl"}

// SortSizes xếp size theo cách người mua đọc: chữ (S, M, L), rồi số (38, 39),
// rồi phần còn lại theo bảng chữ cái.
//
// Xếp theo bảng chữ cái cho cả ba sẽ ra "L, M, S, XL".
func SortSizes(sizes []string) {
	slices.SortFunc(sizes, func(a, b string) int {
		groupA, rankA := sizeRank(a)
		groupB, rankB := sizeRank(b)
		switch {
		case groupA != groupB:
			return groupA - groupB
		case rankA < rankB:
			return -1
		case rankA > rankB:
			return 1
		}
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
}

func sizeRank(size string) (group int, rank float64) {
	normalized := strings.ToLower(strings.TrimSpace(size))
	if i := slices.Index(letterSizes, normalized); i >= 0 {
		return 0, float64(i)
	}
	if n, err := strconv.ParseFloat(normalized, 64); err == nil {
		return 1, n
	}
	return 2, 0
}

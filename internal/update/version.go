package update

import (
	"strconv"
	"strings"
)

// Version is a parsed semantic version (build metadata is ignored).
type Version struct {
	Major, Minor, Patch int
	Pre                 string // "rc.1" in 1.0.0-rc.1
}

// Parse reads "1.2.3", "v1.2.3" or "1.2.3-rc.1".
func Parse(s string) (Version, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	s, _, _ = strings.Cut(s, "+")
	core, pre, _ := strings.Cut(s, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return Version{}, false
	}
	var n [3]int
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 || (len(p) > 1 && p[0] == '0') {
			return Version{}, false
		}
		n[i] = v
	}
	if strings.Contains(s, "-") && pre == "" {
		return Version{}, false
	}
	return Version{n[0], n[1], n[2], pre}, true
}

// Compare returns -1, 0 or 1 following semver precedence: a pre-release sorts
// before its release, and its dot-separated parts compare numerically when
// both are numbers.
func Compare(a, b Version) int {
	for _, d := range []int{a.Major - b.Major, a.Minor - b.Minor, a.Patch - b.Patch} {
		if d != 0 {
			return sign(d)
		}
	}
	switch {
	case a.Pre == b.Pre:
		return 0
	case a.Pre == "":
		return 1
	case b.Pre == "":
		return -1
	}
	ap, bp := strings.Split(a.Pre, "."), strings.Split(b.Pre, ".")
	for i := 0; i < len(ap) && i < len(bp); i++ {
		if ap[i] == bp[i] {
			continue
		}
		ai, aErr := strconv.Atoi(ap[i])
		bi, bErr := strconv.Atoi(bp[i])
		switch {
		case aErr == nil && bErr == nil:
			return sign(ai - bi)
		case aErr == nil:
			return -1 // numbers sort before words
		case bErr == nil:
			return 1
		}
		return sign(strings.Compare(ap[i], bp[i]))
	}
	return sign(len(ap) - len(bp))
}

func sign(d int) int {
	switch {
	case d < 0:
		return -1
	case d > 0:
		return 1
	}
	return 0
}

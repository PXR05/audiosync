package updater

import (
	"strconv"
	"strings"
)

// NormalizeVersion trims whitespace and strips an optional leading v/V prefix.
func NormalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	return v
}

type semver struct {
	major int
	minor int
	patch int
	pre   []string
}

func parseSemver(raw string) semver {
	v := NormalizeVersion(raw)
	if idx := strings.IndexByte(v, '+'); idx >= 0 {
		v = v[:idx]
	}
	var pre []string
	if idx := strings.IndexByte(v, '-'); idx >= 0 {
		if preStr := v[idx+1:]; preStr != "" {
			pre = strings.Split(preStr, ".")
		}
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	var sv semver
	if len(parts) > 0 {
		sv.major, _ = strconv.Atoi(parts[0])
	}
	if len(parts) > 1 {
		sv.minor, _ = strconv.Atoi(parts[1])
	}
	if len(parts) > 2 {
		sv.patch, _ = strconv.Atoi(parts[2])
	}
	sv.pre = pre
	return sv
}

// CompareVersions compares two SemVer 2.0.0 version strings, returning -1, 0, or 1.
func CompareVersions(a, b string) int {
	sa := parseSemver(a)
	sb := parseSemver(b)

	if sa.major != sb.major {
		if sa.major < sb.major {
			return -1
		}
		return 1
	}
	if sa.minor != sb.minor {
		if sa.minor < sb.minor {
			return -1
		}
		return 1
	}
	if sa.patch != sb.patch {
		if sa.patch < sb.patch {
			return -1
		}
		return 1
	}

	if len(sa.pre) == 0 && len(sb.pre) == 0 {
		return 0
	}
	if len(sa.pre) == 0 {
		return 1
	}
	if len(sb.pre) == 0 {
		return -1
	}

	n := min(len(sa.pre), len(sb.pre))
	for i := range n {
		pa, pb := sa.pre[i], sb.pre[i]
		if pa == pb {
			continue
		}
		na, errA := strconv.Atoi(pa)
		nb, errB := strconv.Atoi(pb)
		switch {
		case errA == nil && errB == nil:
			if na < nb {
				return -1
			}
			return 1
		case errA == nil:
			// Numeric identifiers always have lower precedence than non-numeric.
			return -1
		case errB == nil:
			return 1
		default:
			if pa < pb {
				return -1
			}
			return 1
		}
	}

	if len(sa.pre) < len(sb.pre) {
		return -1
	}
	if len(sa.pre) > len(sb.pre) {
		return 1
	}
	return 0
}

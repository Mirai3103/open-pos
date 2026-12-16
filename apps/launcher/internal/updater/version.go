package updater

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	serverVersionOutputRe = regexp.MustCompile(`^open-pos\s+([^\s(]\S*)(?:\s+\(.*\))?$`)
	serverAssetRe         = regexp.MustCompile(`^open-pos_(.+)_windows_amd64\.zip$`)
	launcherAssetRe       = regexp.MustCompile(`^open-pos-launcher_(.+)_windows_amd64\.exe$`)
)

type semver struct {
	major int
	minor int
	patch int
	pre   []string
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isValidSemverIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlphaNum := (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '-'
		if !isAlphaNum {
			return false
		}
	}
	return true
}

func parseSemverCorePart(s string) (int, error) {
	if !isASCIIDigits(s) {
		return 0, fmt.Errorf("không phải số nguyên không âm")
	}
	if len(s) > 1 && s[0] == '0' {
		return 0, fmt.Errorf("không được có số 0 đứng đầu")
	}
	return strconv.Atoi(s)
}

func parseSemver(raw string) (semver, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	if s == "" {
		return semver{}, fmt.Errorf("phiên bản semver rỗng")
	}

	coreAndPre, build, hasBuild := strings.Cut(s, "+")
	if hasBuild {
		if build == "" {
			return semver{}, fmt.Errorf("siêu dữ liệu build semver rỗng: %q", raw)
		}
		for _, id := range strings.Split(build, ".") {
			if !isValidSemverIdent(id) {
				return semver{}, fmt.Errorf("siêu dữ liệu build semver không hợp lệ: %q", raw)
			}
		}
	}

	core, preStr, hasPre := strings.Cut(coreAndPre, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return semver{}, fmt.Errorf("phiên bản semver không hợp lệ: %q", raw)
	}

	major, err := parseSemverCorePart(parts[0])
	if err != nil {
		return semver{}, fmt.Errorf("phiên bản semver không hợp lệ %q: %w", raw, err)
	}
	minor, err := parseSemverCorePart(parts[1])
	if err != nil {
		return semver{}, fmt.Errorf("phiên bản semver không hợp lệ %q: %w", raw, err)
	}
	patch, err := parseSemverCorePart(parts[2])
	if err != nil {
		return semver{}, fmt.Errorf("phiên bản semver không hợp lệ %q: %w", raw, err)
	}

	var pre []string
	if hasPre {
		if preStr == "" {
			return semver{}, fmt.Errorf("phần prerelease semver rỗng: %q", raw)
		}
		pre = strings.Split(preStr, ".")
		for _, id := range pre {
			if !isValidSemverIdent(id) {
				return semver{}, fmt.Errorf("phần prerelease semver không hợp lệ: %q", raw)
			}
			if isASCIIDigits(id) && len(id) > 1 && id[0] == '0' {
				return semver{}, fmt.Errorf("phần prerelease dạng số không được có số 0 đứng đầu: %q", raw)
			}
		}
	}

	return semver{
		major: major,
		minor: minor,
		patch: patch,
		pre:   pre,
	}, nil
}

func comparePrerelease(a, b []string) int {
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	if len(a) == 0 {
		return 1
	}
	if len(b) == 0 {
		return -1
	}

	for i := 0; i < len(a) && i < len(b); i++ {
		ai, bi := a[i], b[i]
		if ai == bi {
			continue
		}
		aNum, bNum := isASCIIDigits(ai), isASCIIDigits(bi)
		if aNum && bNum {
			if c := cmp.Compare(len(ai), len(bi)); c != 0 {
				return c
			}
			return strings.Compare(ai, bi)
		}
		if aNum != bNum {
			if aNum {
				return -1
			}
			return 1
		}
		return strings.Compare(ai, bi)
	}
	return cmp.Compare(len(a), len(b))
}

// CompareSemver compares two SemVer 2.0 strings and returns -1, 0, or +1.
// It normalizes an optional leading "v" and ignores "+build" metadata.
func CompareSemver(a, b string) (int, error) {
	va, err := parseSemver(a)
	if err != nil {
		return 0, err
	}
	vb, err := parseSemver(b)
	if err != nil {
		return 0, err
	}

	if c := cmp.Compare(va.major, vb.major); c != 0 {
		return c, nil
	}
	if c := cmp.Compare(va.minor, vb.minor); c != 0 {
		return c, nil
	}
	if c := cmp.Compare(va.patch, vb.patch); c != 0 {
		return c, nil
	}
	return comparePrerelease(va.pre, vb.pre), nil
}

// IsValidSemver reports whether v is a valid SemVer 2.0 string (with optional leading "v").
func IsValidSemver(v string) bool {
	_, err := parseSemver(v)
	return err == nil
}

// IsReleaseVersion reports whether v is a valid release semver strictly greater
// than 0.0.1 and not a "-dev" prerelease.
func IsReleaseVersion(v string) bool {
	sv, err := parseSemver(v)
	if err != nil {
		return false
	}
	if len(sv.pre) > 0 && strings.EqualFold(sv.pre[0], "dev") {
		return false
	}
	c, err := CompareSemver(v, "0.0.1")
	return err == nil && c > 0
}

// NormalizeVersion trims whitespace and ensures a single leading "v" when v is valid semver.
func NormalizeVersion(v string) string {
	trimmed := strings.TrimSpace(v)
	if !IsValidSemver(trimmed) {
		return trimmed
	}
	if strings.HasPrefix(trimmed, "v") {
		return trimmed
	}
	return "v" + trimmed
}

// ParseServerVersionOutput extracts the version token from "open-pos <Version> (...)".
func ParseServerVersionOutput(out string) (string, error) {
	trimmed := strings.TrimSpace(out)
	m := serverVersionOutputRe.FindStringSubmatch(trimmed)
	if len(m) < 2 {
		return "", fmt.Errorf("%w: đầu ra phiên bản không hợp lệ: %q", ErrInvalidPackage, trimmed)
	}
	return m[1], nil
}

// ParseServerAssetVersion extracts the version from a Windows amd64 server archive name.
func ParseServerAssetVersion(name string) (string, bool) {
	m := serverAssetRe.FindStringSubmatch(name)
	if len(m) < 2 {
		return "", false
	}
	return m[1], true
}

// ParseLauncherAssetVersion extracts the version from a Windows amd64 launcher executable name.
func ParseLauncherAssetVersion(name string) (string, bool) {
	m := launcherAssetRe.FindStringSubmatch(name)
	if len(m) < 2 {
		return "", false
	}
	return m[1], true
}

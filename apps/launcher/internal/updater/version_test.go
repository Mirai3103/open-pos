package updater

import (
	"errors"
	"testing"
)

func TestCompareSemver(t *testing.T) {
	tests := []struct {
		name    string
		a       string
		b       string
		want    int
		wantErr bool
	}{
		{name: "equal with and without v", a: "v1.2.3", b: "1.2.3", want: 0},
		{name: "multi-digit minor greater", a: "v1.10.0", b: "v1.2.0", want: 1},
		{name: "multi-digit minor lesser", a: "v1.2.0", b: "v1.10.0", want: -1},
		{name: "major difference", a: "v2.0.0", b: "v1.99.99", want: 1},
		{name: "patch difference", a: "1.2.3", b: "1.2.4", want: -1},
		{name: "prerelease below stable", a: "v1.2.0-rc.1", b: "v1.2.0", want: -1},
		{name: "stable above prerelease", a: "v1.2.0", b: "v1.2.0-rc.1", want: 1},
		{name: "prerelease numeric vs numeric", a: "v1.2.0-beta.2", b: "v1.2.0-beta.11", want: -1},
		{name: "prerelease numeric below alpha", a: "v1.2.0-1", b: "v1.2.0-alpha", want: -1},
		{name: "prerelease shorter below longer", a: "v1.2.0-alpha", b: "v1.2.0-alpha.1", want: -1},
		{name: "prerelease alpha below beta", a: "v1.2.0-alpha.beta", b: "v1.2.0-beta", want: -1},
		{name: "build metadata ignored", a: "v1.2.3+build.1", b: "1.2.3+build.99", want: 0},
		{name: "prerelease build metadata ignored", a: "v1.2.3-rc.1+20261216", b: "v1.2.3-rc.1+exp", want: 0},
		{name: "dev returns error", a: "dev", b: "v1.0.0", wantErr: true},
		{name: "empty returns error", a: "", b: "v1.0.0", wantErr: true},
		{name: "incomplete semver returns error", a: "v1.2", b: "v1.2.0", wantErr: true},
		{name: "leading zero major returns error", a: "v01.2.3", b: "v1.2.3", wantErr: true},
		{name: "empty prerelease returns error", a: "v1.2.3-", b: "v1.2.3", wantErr: true},
		{name: "empty build metadata returns error", a: "v1.2.3+", b: "v1.2.3", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CompareSemver(tc.a, tc.b)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("CompareSemver(%q, %q) error = nil, want error", tc.a, tc.b)
				}
				return
			}
			if err != nil {
				t.Fatalf("CompareSemver(%q, %q) unexpected error: %v", tc.a, tc.b, err)
			}
			if got != tc.want {
				t.Fatalf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestIsReleaseVersion(t *testing.T) {
	tests := []struct {
		v    string
		want bool
	}{
		{v: "", want: false},
		{v: "dev", want: false},
		{v: "0.0.1", want: false},
		{v: "v0.0.1", want: false},
		{v: "v0.0.0-dev.abc", want: false},
		{v: "v1.0.0-dev.abc", want: false},
		{v: "1.0.0-dev", want: false},
		{v: "1.0.0", want: true},
		{v: "v1.2.3", want: true},
		{v: "0.0.2", want: true},
		{v: "v1.2.0-rc.1", want: true},
	}

	for _, tc := range tests {
		if got := IsReleaseVersion(tc.v); got != tc.want {
			t.Errorf("IsReleaseVersion(%q) = %v, want %v", tc.v, got, tc.want)
		}
	}
}

func TestNormalizeVersion(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "1.2.3", want: "v1.2.3"},
		{in: "  v1.2.3  ", want: "v1.2.3"},
		{in: "  1.2.3+build.1 ", want: "v1.2.3+build.1"},
		{in: " dev ", want: "dev"},
		{in: "  ", want: ""},
	}
	for _, tc := range tests {
		if got := NormalizeVersion(tc.in); got != tc.want {
			t.Errorf("NormalizeVersion(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseServerVersionOutput(t *testing.T) {
	tests := []struct {
		name    string
		out     string
		want    string
		wantErr bool
	}{
		{
			name: "release summary",
			out:  "open-pos v1.2.3 (commit abc1234, built 2026-12-16T10:00:00Z)\n",
			want: "v1.2.3",
		},
		{
			name: "dev summary",
			out:  "open-pos dev (commit unknown, built unknown)",
			want: "dev",
		},
		{
			name:    "non open-pos output",
			out:     "postgres (PostgreSQL) 18.4",
			wantErr: true,
		},
		{
			name:    "empty output",
			out:     "   ",
			wantErr: true,
		},
		{
			name:    "missing version token",
			out:     "open-pos",
			wantErr: true,
		},
		{
			name:    "missing version before parens",
			out:     "open-pos (commit abc)",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseServerVersionOutput(tc.out)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidPackage) {
					t.Fatalf("ParseServerVersionOutput(%q) error = %v, want wrapped ErrInvalidPackage", tc.out, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseServerVersionOutput(%q) unexpected error: %v", tc.out, err)
			}
			if got != tc.want {
				t.Fatalf("ParseServerVersionOutput(%q) = %q, want %q", tc.out, got, tc.want)
			}
		})
	}
}

func TestParseAssetVersions(t *testing.T) {
	serverCases := []struct {
		name   string
		wantV  string
		wantOK bool
	}{
		{name: "open-pos_v1.4.0_windows_amd64.zip", wantV: "v1.4.0", wantOK: true},
		{name: "open-pos_1.4.0-rc.1_windows_amd64.zip", wantV: "1.4.0-rc.1", wantOK: true},
		{name: "open-pos_v1.4.0_linux_amd64.tar.gz", wantV: "", wantOK: false},
		{name: "open-pos-desktop_v1.4.0_windows_amd64.exe", wantV: "", wantOK: false},
		{name: "open-pos__windows_amd64.zip", wantV: "", wantOK: false},
		{name: "SHA256SUMS.txt", wantV: "", wantOK: false},
	}
	for _, tc := range serverCases {
		gotV, gotOK := ParseServerAssetVersion(tc.name)
		if gotV != tc.wantV || gotOK != tc.wantOK {
			t.Errorf("ParseServerAssetVersion(%q) = (%q, %v), want (%q, %v)", tc.name, gotV, gotOK, tc.wantV, tc.wantOK)
		}
	}

	launcherCases := []struct {
		name   string
		wantV  string
		wantOK bool
	}{
		{name: "open-pos-launcher_v1.2.0_windows_amd64.exe", wantV: "v1.2.0", wantOK: true},
		{name: "open-pos-launcher_v1.2.0_windows_amd64.zip", wantV: "", wantOK: false},
		{name: "open-pos_v1.4.0_windows_amd64.zip", wantV: "", wantOK: false},
		{name: "open-pos-launcher__windows_amd64.exe", wantV: "", wantOK: false},
		{name: "open-pos-launcher_v1.2.0_linux_amd64", wantV: "", wantOK: false},
	}
	for _, tc := range launcherCases {
		gotV, gotOK := ParseLauncherAssetVersion(tc.name)
		if gotV != tc.wantV || gotOK != tc.wantOK {
			t.Errorf("ParseLauncherAssetVersion(%q) = (%q, %v), want (%q, %v)", tc.name, gotV, gotOK, tc.wantV, tc.wantOK)
		}
	}
}

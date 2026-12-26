package winservice

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
)

const (
	RolePostgres = "postgres"
	RoleServer   = "server"
	RoleAgent    = "agent"

	ServiceAccountNetworkService = `NT AUTHORITY\NetworkService`
)

type ServiceNames struct {
	PostgresName        string
	ServerName          string
	PostgresDisplay     string
	ServerDisplay       string
	PostgresDescription string
	ServerDescription   string
	AgentName           string
	AgentDisplay        string
	AgentDescription    string
}

// AgentAccount is the virtual account Windows gives the named service.
func AgentAccount(name string) string { return `NT SERVICE\` + name }

// DefaultNames derives ASCII-safe Windows SCM service identifiers and human-readable
// display names from the configured application brand name.
func DefaultNames(appName string) ServiceNames {
	display := strings.TrimSpace(appName)
	if display == "" {
		display = "Open POS"
	}
	slug := asciiSlug(display)
	if slug == "" {
		slug = "OpenPOS"
		display = "Open POS"
	}
	if len(slug) > 32 {
		slug = slug[:32]
	}
	return ServiceNames{
		PostgresName:        slug + "-PostgreSQL",
		ServerName:          slug + "-Server",
		PostgresDisplay:     display + " PostgreSQL",
		ServerDisplay:       display + " Server",
		PostgresDescription: fmt.Sprintf("PostgreSQL 18 database service for %s", display),
		ServerDescription:   fmt.Sprintf("%s POS HTTP server service", display),
		AgentName:           slug + "-Agent",
		AgentDisplay:        display + " Agent",
		AgentDescription:    fmt.Sprintf("Internet access, backups and updates for %s", display),
	}
}

// ResolveNames keeps already-persisted SCM service names while refreshing display strings.
func ResolveNames(appName, storedPG, storedServer, storedAgent string) ServiceNames {
	names := DefaultNames(appName)
	if s := strings.TrimSpace(storedPG); s != "" {
		names.PostgresName = s
	}
	if s := strings.TrimSpace(storedServer); s != "" {
		names.ServerName = s
	}
	if s := strings.TrimSpace(storedAgent); s != "" {
		names.AgentName = s
	}
	return names
}

func asciiSlug(s string) string {
	var b strings.Builder
	for _, r := range s {
		r = foldVietnamese(r)
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func foldVietnamese(r rune) rune {
	switch r {
	case 'à', 'á', 'ạ', 'ả', 'ã', 'â', 'ầ', 'ấ', 'ậ', 'ẩ', 'ẫ', 'ă', 'ằ', 'ắ', 'ặ', 'ẳ', 'ẵ':
		return 'a'
	case 'À', 'Á', 'Ạ', 'Ả', 'Ã', 'Â', 'Ầ', 'Ấ', 'Ậ', 'Ẩ', 'Ẫ', 'Ă', 'Ằ', 'Ắ', 'Ặ', 'Ẳ', 'Ẵ':
		return 'A'
	case 'è', 'é', 'ẹ', 'ẻ', 'ẽ', 'ê', 'ề', 'ế', 'ệ', 'ể', 'ễ':
		return 'e'
	case 'È', 'É', 'Ẹ', 'Ẻ', 'Ẽ', 'Ê', 'Ề', 'Ế', 'Ệ', 'Ể', 'Ễ':
		return 'E'
	case 'ì', 'í', 'ị', 'ỉ', 'ĩ':
		return 'i'
	case 'Ì', 'Í', 'Ị', 'Ỉ', 'Ĩ':
		return 'I'
	case 'ò', 'ó', 'ọ', 'ỏ', 'õ', 'ô', 'ồ', 'ố', 'ộ', 'ổ', 'ỗ', 'ơ', 'ờ', 'ớ', 'ợ', 'ở', 'ỡ':
		return 'o'
	case 'Ò', 'Ó', 'Ọ', 'Ỏ', 'Õ', 'Ô', 'Ồ', 'Ố', 'Ộ', 'Ổ', 'Ỗ', 'Ơ', 'Ờ', 'Ớ', 'Ợ', 'Ở', 'Ỡ':
		return 'O'
	case 'ù', 'ú', 'ụ', 'ủ', 'ũ', 'ư', 'ừ', 'ứ', 'ự', 'ử', 'ữ':
		return 'u'
	case 'Ù', 'Ú', 'Ụ', 'Ủ', 'Ũ', 'Ư', 'Ừ', 'Ứ', 'Ự', 'Ử', 'Ữ':
		return 'U'
	case 'ỳ', 'ý', 'ỵ', 'ỷ', 'ỹ':
		return 'y'
	case 'Ỳ', 'Ý', 'Ỵ', 'Ỷ', 'Ỹ':
		return 'Y'
	case 'đ':
		return 'd'
	case 'Đ':
		return 'D'
	default:
		if r > unicode.MaxASCII {
			return 0
		}
		return r
	}
}

func ServiceHostArgs(role, dataDir string) []string {
	return []string{"--service-host", "--role=" + role, "--data-dir", filepath.Clean(dataDir)}
}

// BuildServiceBinaryPath returns the exact Windows SCM BinaryPathName command line.
func BuildServiceBinaryPath(exePath, role, dataDir string) string {
	cleanExe := filepath.Clean(exePath)
	cleanDir := filepath.Clean(dataDir)
	return fmt.Sprintf(`"%s" --service-host --role=%s --data-dir "%s"`, cleanExe, role, cleanDir)
}

// MatchesWorkspaceBinaryPath reports whether an SCM BinaryPathName targets the expected
// shim executable, role, and workspace root (case-insensitive on Windows paths).
func MatchesWorkspaceBinaryPath(binaryPathName, shimExe, role, dataDir string) bool {
	if strings.TrimSpace(shimExe) == "" || strings.TrimSpace(role) == "" || strings.TrimSpace(dataDir) == "" {
		return false
	}
	tokens, ok := parseWindowsCommandLine(binaryPathName)
	if !ok || len(tokens) < 4 {
		return false
	}

	wantExe := cleanWindowsPath(shimExe)
	wantDir := cleanWindowsPath(dataDir)
	if tokens[0] == "" || !strings.EqualFold(cleanWindowsPath(tokens[0]), wantExe) {
		return false
	}

	var hasServiceHost, hasRole, hasDataDir bool
	for i := 1; i < len(tokens); i++ {
		tok := tokens[i]
		lower := strings.ToLower(tok)
		switch {
		case lower == "--service-host":
			if hasServiceHost {
				return false
			}
			hasServiceHost = true
		case lower == "--role":
			if hasRole || i+1 >= len(tokens) {
				return false
			}
			i++
			if !strings.EqualFold(tokens[i], role) {
				return false
			}
			hasRole = true
		case strings.HasPrefix(lower, "--role="):
			if hasRole {
				return false
			}
			val := tok[len("--role="):]
			if !strings.EqualFold(val, role) {
				return false
			}
			hasRole = true
		case lower == "--data-dir":
			if hasDataDir || i+1 >= len(tokens) {
				return false
			}
			i++
			if tokens[i] == "" || !strings.EqualFold(cleanWindowsPath(tokens[i]), wantDir) {
				return false
			}
			hasDataDir = true
		case strings.HasPrefix(lower, "--data-dir="):
			if hasDataDir {
				return false
			}
			val := tok[len("--data-dir="):]
			if val == "" || !strings.EqualFold(cleanWindowsPath(val), wantDir) {
				return false
			}
			hasDataDir = true
		default:
			return false
		}
	}

	return hasServiceHost && hasRole && hasDataDir
}

func cleanWindowsPath(p string) string {
	sepNormalized := strings.ReplaceAll(p, `\`, string(filepath.Separator))
	norm := strings.ReplaceAll(filepath.Clean(sepNormalized), "/", `\`)
	if len(norm) > 3 && strings.HasSuffix(norm, `\`) {
		norm = strings.TrimRight(norm, `\`)
	}
	return norm
}

// parseWindowsCommandLine splits a Windows command line into arguments,
// handling both quoted and unquoted tokens per Windows escaping rules.
func parseWindowsCommandLine(cmd string) ([]string, bool) {
	var args []string
	i := 0
	n := len(cmd)

	for i < n {
		for i < n && (cmd[i] == ' ' || cmd[i] == '\t') {
			i++
		}
		if i >= n {
			break
		}

		var b strings.Builder
		inQuotes := false
		for i < n {
			c := cmd[i]
			if !inQuotes && (c == ' ' || c == '\t') {
				break
			}
			if c == '\\' {
				bs := 0
				for i < n && cmd[i] == '\\' {
					bs++
					i++
				}
				if i < n && cmd[i] == '"' {
					for j := 0; j < bs/2; j++ {
						b.WriteByte('\\')
					}
					if bs%2 == 1 {
						b.WriteByte('"')
					} else {
						inQuotes = !inQuotes
					}
					i++
				} else {
					for j := 0; j < bs; j++ {
						b.WriteByte('\\')
					}
				}
				continue
			}
			if c == '"' {
				inQuotes = !inQuotes
				i++
				continue
			}
			b.WriteByte(c)
			i++
		}
		if inQuotes {
			return nil, false
		}
		args = append(args, b.String())
	}
	return args, true
}

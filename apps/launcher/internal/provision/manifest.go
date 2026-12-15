package provision

type Manifest struct {
	PGVersion     string
	PGDownloadURL string
	PGSHA256      string
	GitHubAPIBase string
	GitHubOwner   string
	GitHubRepo    string
}

// DefaultManifest pins the official EnterpriseDB PostgreSQL 18 portable archive
// and the Open POS GitHub Releases repository.
func DefaultManifest() Manifest {
	return Manifest{
		PGVersion:     "18.4-2",
		PGDownloadURL: "https://get.enterprisedb.com/postgresql/postgresql-18.4-2-windows-x64-binaries.zip",
		PGSHA256:      "02e239529ed7833d169f98d915d3feffe0813264b08b3ae353e78e8b9c97e1a6",
		GitHubAPIBase: "https://api.github.com",
		GitHubOwner:   "Mirai3103",
		GitHubRepo:    "open-pos",
	}
}

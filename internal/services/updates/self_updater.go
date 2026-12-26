package updates

import (
	"context"

	"github.com/IProxymate/GoZapret/internal/config"
)

// The release page is the only installation path until the publisher signs
// manifests and distributes a trusted verification key with the application.
type SelfUpdater struct {
	currentVersion string
	client         *GitHubClient
}

func NewSelfUpdater(version string) *SelfUpdater {
	return &SelfUpdater{currentVersion: version, client: NewGitHubClient(config.GetExternalConfig().GoZapretAPIURL())}
}

func (s *SelfUpdater) GetCurrentVersion() string { return s.currentVersion }

func (s *SelfUpdater) CheckForUpdates(ctx context.Context) (*VersionInfo, error) {
	return checkVersion(ctx, s.client, s.currentVersion)
}

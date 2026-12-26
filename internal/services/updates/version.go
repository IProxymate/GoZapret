package updates

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type VersionInfo struct {
	Current string
	Latest  string
	IsNewer bool
}

// Flowseal and GoZapret use dotted numeric tags, sometimes prefixed by v. or v.
func parseVersion(tag string) ([4]uint32, error) {
	var version [4]uint32
	parts := strings.Split(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(tag), "v."), "v"), ".")
	if len(parts) > len(version) {
		return version, fmt.Errorf("неизвестный формат версии %q", tag)
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 32)
		if err != nil {
			return version, fmt.Errorf("неизвестный формат версии %q", tag)
		}
		version[i] = uint32(n)
	}
	return version, nil
}

func newer(current, latest string) (bool, error) {
	a, err := parseVersion(current)
	if err != nil {
		return false, err
	}
	b, err := parseVersion(latest)
	if err != nil {
		return false, err
	}
	return slices.Compare(a[:], b[:]) < 0, nil
}

func checkVersion(ctx context.Context, client *GitHubClient, current string) (*VersionInfo, error) {
	release, err := client.GetLatestRelease(ctx)
	if err != nil {
		return nil, err
	}
	available, err := newer(current, release.TagName)
	if err != nil {
		return nil, err
	}
	return &VersionInfo{Current: current, Latest: release.TagName, IsNewer: available}, nil
}

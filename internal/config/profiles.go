package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/IProxymate/GoZapret/internal/domain"
	"github.com/IProxymate/GoZapret/internal/services/ipset"
)

// Profile keeps portable settings and user lists. Package paths, autostart and
// downloaded data belong to this machine and are never restored from a profile.
type Profile struct {
	Name             string                `json:"name"`
	Strategy         domain.StrategyName   `json:"strategy"`
	StrategyID       string                `json:"strategy_id,omitempty"`
	Engine           domain.EngineOptions  `json:"engine"`
	GameFilter       domain.GameFilterMode `json:"game_filter"`
	IpsetMode        string                `json:"ipset_mode"`
	Domains          string                `json:"domains"`
	Exclusions       string                `json:"exclusions"`
	Networks         string                `json:"networks"`
	ExcludedNetworks string                `json:"excluded_networks"`
}

// An explicit empty list is valid. Missing and null lists must never clear user files.
func (p *Profile) UnmarshalJSON(data []byte) error {
	type fields Profile
	var decoded fields
	wire := struct {
		*fields
		Domains          *string `json:"domains"`
		Exclusions       *string `json:"exclusions"`
		Networks         *string `json:"networks"`
		ExcludedNetworks *string `json:"excluded_networks"`
	}{fields: &decoded}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	if wire.Domains == nil || wire.Exclusions == nil || wire.Networks == nil || wire.ExcludedNetworks == nil {
		return fmt.Errorf("профиль «%s» не содержит все четыре пользовательских списка", decoded.Name)
	}
	decoded.Domains, decoded.Exclusions = *wire.Domains, *wire.Exclusions
	decoded.Networks, decoded.ExcludedNetworks = *wire.Networks, *wire.ExcludedNetworks
	if err := Profile(decoded).Validate(); err != nil {
		return err
	}
	*p = Profile(decoded)
	return nil
}

func (p *Profile) ResolveStrategy(catalog []domain.Strategy) error {
	for _, s := range catalog {
		if p.StrategyID != "" && s.Custom != nil && p.StrategyID == s.Custom.ID {
			p.Strategy = s.Name
			return nil
		}
		if p.StrategyID == "" && s.Custom == nil && p.Strategy == s.Name {
			return nil
		}
	}
	return fmt.Errorf("стратегия профиля «%s» не найдена", p.Strategy)
}

func (p Profile) Validate() error {
	if strings.TrimSpace(p.Name) == "" || len([]rune(p.Name)) > 80 || strings.ContainsAny(p.Name, "\r\n\x00") {
		return errors.New("введите имя профиля от 1 до 80 символов")
	}
	if err := p.Strategy.Validate(); err != nil {
		return err
	}
	if err := p.Engine.Validate(); err != nil {
		return err
	}
	if !slices.Contains(domain.AllIpsetModeStrings(), p.IpsetMode) || !slices.Contains(domain.AllGameFilterModeStrings(), p.GameFilter.String()) {
		return errors.New("неизвестный режим IPSet или Game Filter")
	}
	return nil
}

func (m *Manager) profilePath() string {
	return filepath.Join(filepath.Dir(m.configPath), "profiles.json")
}

func (m *Manager) Profiles() ([]Profile, error) {
	data, err := os.ReadFile(m.profilePath())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var profiles []Profile
	if err = json.Unmarshal(data, &profiles); err != nil {
		return nil, fmt.Errorf("список профилей: %w", err)
	}
	return profiles, nil
}

func (m *Manager) SaveProfile(p Profile) error {
	p.Name = strings.TrimSpace(p.Name)
	if err := p.Validate(); err != nil {
		return err
	}
	return m.editProfiles(p.Name, &p)
}

func (m *Manager) DeleteProfile(name string) error { return m.editProfiles(name, nil) }

func (m *Manager) editProfiles(name string, next *Profile) error {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	profiles, err := m.Profiles()
	if err != nil {
		return err
	}
	index := slices.IndexFunc(profiles, func(p Profile) bool { return strings.EqualFold(name, p.Name) })
	switch {
	case index < 0 && next == nil:
		return os.ErrNotExist
	case index < 0:
		profiles = append(profiles, *next)
	case next == nil:
		profiles = slices.Delete(profiles, index, index+1)
	default:
		profiles[index] = *next
	}
	data, err := json.MarshalIndent(profiles, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(m.profilePath(), data)
}

func (m *Manager) listFiles(p *Profile) []struct {
	path    string
	content *string
} {
	return []struct {
		path    string
		content *string
	}{
		{m.GetExtraListPath(), &p.Domains}, {m.GetExcludeListPath(), &p.Exclusions},
		{m.GetCustomIpsetPath(), &p.Networks}, {filepath.Join(m.GetHostsDir(), "ipset-exclusions.txt"), &p.ExcludedNetworks},
	}
}

func (m *Manager) SnapshotProfile(name string) (Profile, error) {
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	c := m.GetConfig()
	p := Profile{Name: strings.TrimSpace(name), Strategy: c.LastStrategyName, GameFilter: c.GetGameFilterMode(), Engine: c.Engine.Defaults(), IpsetMode: c.IpsetMode}
	for _, f := range m.listFiles(&p) {
		data, err := os.ReadFile(f.path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return Profile{}, err
		}
		if !utf8.Valid(data) {
			return Profile{}, fmt.Errorf("файл %s должен быть в UTF-8", f.path)
		}
		*f.content = string(data)
	}
	return p, nil
}

func (m *Manager) ApplyProfile(p Profile) (err error) {
	if err = p.Validate(); err != nil {
		return err
	}
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	c := m.GetConfig()
	if err = c.AssetsPath.Validate(); err != nil {
		return err
	}
	rebuild := c.WorkingDir == "" || c.Engine.GameBlob != p.Engine.GameBlob || c.Engine.DiscordBlob != p.Engine.DiscordBlob
	c.Engine, c.LastStrategyName, c.IpsetMode = p.Engine, p.Strategy, p.IpsetMode
	c.SetGameFilterMode(p.GameFilter)

	// Undo earlier list writes if a later step fails.
	var undo []func() error
	defer func() {
		if err != nil {
			for i := len(undo) - 1; i >= 0; i-- {
				err = errors.Join(err, undo[i]())
			}
		}
	}()
	backup := func(path string, data []byte, missing bool) {
		undo = append(undo, func() error {
			if missing {
				if e := os.Remove(path); !os.IsNotExist(e) {
					return e
				}
				return nil
			}
			return writeAtomic(path, data)
		})
	}
	for _, f := range m.listFiles(&p) {
		previous, readErr := os.ReadFile(f.path)
		if readErr != nil && !os.IsNotExist(readErr) {
			return readErr
		}
		if string(previous) == *f.content {
			continue
		}
		if err = writeAtomic(f.path, []byte(*f.content)); err != nil {
			return err
		}
		backup(f.path, previous, os.IsNotExist(readErr))
	}
	if rebuild {
		return m.install(c, c.AssetsPath, nil)
	}
	path := filepath.Join(c.WorkingDir, domain.ListsDirName, "ipset-all.txt")
	previous, readErr := os.ReadFile(path)
	if readErr != nil && !os.IsNotExist(readErr) {
		return readErr
	}
	backup(path, previous, os.IsNotExist(readErr))
	if err = ipset.NewFileManager(m.GetCustomIpsetPath()).UpdateMode(c.WorkingDir, p.IpsetMode); err != nil {
		return err
	}
	return m.commit(*c)
}

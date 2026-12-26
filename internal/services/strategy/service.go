package strategy

import (
	"github.com/IProxymate/GoZapret/internal/domain"
	"strings"
	"sync"
)

// Service управляет стратегиями
type Service struct {
	mu            sync.RWMutex
	repo          Repository
	strategies    []domain.Strategy
	loader        *Loader
	versionReader *VersionReader
}

// NewService создает новый сервис стратегий
func NewService(dirs ...string) *Service {
	descGenerator := NewDescriptionGenerator()
	var repo Repository
	if len(dirs) > 0 {
		repo.Dir = dirs[0]
	}
	return &Service{repo: repo,
		strategies:    make([]domain.Strategy, 0),
		loader:        NewLoader(descGenerator),
		versionReader: NewVersionReader(),
	}
}

// LoadFromPath загружает стратегии из указанного пути
func (s *Service) LoadFromPath(assetsPath domain.AssetsPath) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	strategies, err := s.loader.LoadFromPath(assetsPath)
	if err != nil {

		return err
	}

	custom, err := s.repo.List()
	if err != nil {
		return err
	}
	names := map[string]bool{}
	for _, v := range strategies {
		names[strings.ToLower(v.Name.String())] = true
	}
	for _, c := range custom {
		key := strings.ToLower(c.Name.String())
		if c.Draft || names[key] {
			continue
		}
		names[key] = true
		strategies = append(strategies, c.Strategy())
	}
	s.strategies = strategies
	return nil
}

// GetByName возвращает стратегию по имени
func (s *Service) GetByName(name domain.StrategyName) (*domain.Strategy, error) {
	if err := name.Validate(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.strategies {
		if s.strategies[i].Name == name {
			v := s.strategies[i]
			if v.Custom != nil {
				v = v.Custom.Strategy()
			}
			return &v, nil
		}
	}

	return nil, domain.ErrStrategyNotFound
}

// GetAll возвращает все загруженные стратегии
func (s *Service) GetAll() []domain.Strategy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]domain.Strategy, len(s.strategies))
	for i, v := range s.strategies {
		result[i] = v
		if v.Custom != nil {
			result[i] = v.Custom.Strategy()
		}
	}
	return result
}

// HasStrategies проверяет, есть ли загруженные стратегии
func (s *Service) HasStrategies() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.strategies) > 0
}

// ReadVersionFromServiceBat читает версию из файла service.bat
func (s *Service) ReadVersionFromServiceBat(assetsPath domain.AssetsPath) (string, error) {
	return s.versionReader.ReadFromServiceBat(assetsPath)
}

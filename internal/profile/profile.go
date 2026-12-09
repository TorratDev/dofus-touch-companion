package profile

import (
	"database/sql"
	"errors"

	"dofus-touch-companion/internal/store"
)

// Service manages character profiles and application settings over store.Store.
type Service struct {
	store *store.Store
}

func NewService(s *store.Store) *Service {
	return &Service{store: s}
}

// Active returns the currently selected character profile, creating a default
// starter profile if the database has none yet.
func (s *Service) Active() (store.Profile, error) {
	p, err := s.store.ActiveProfile()
	if errors.Is(err, sql.ErrNoRows) {
		p, err = s.store.CreateProfile(store.Profile{
			Name:        "Adventurer",
			Class:       "Cra",
			Elements:    []string{"fire"},
			Level:       1,
			Server:      "Talok",
			Playtime:    60,
			Prospection: 100,
			Locale:      "en",
		})
		if err != nil {
			return store.Profile{}, err
		}
		_ = s.store.SetActiveProfile(p.ID)
		return p, nil
	}
	return p, err
}

func (s *Service) List() ([]store.Profile, error) {
	if _, err := s.Active(); err != nil {
		return nil, err
	}
	return s.store.ListProfiles()
}

func (s *Service) Create(p store.Profile) (store.Profile, error) {
	created, err := s.store.CreateProfile(p)
	if err != nil {
		return store.Profile{}, err
	}
	return created, nil
}

func (s *Service) Update(p store.Profile) (store.Profile, error) {
	return s.store.UpdateProfile(p)
}

func (s *Service) Delete(id int64) error {
	if err := s.store.DeleteProfile(id); err != nil {
		return err
	}
	if cfg, err := s.store.GetAppSettings(); err == nil && cfg.ActiveProfileID == id {
		if remaining, err := s.store.ListProfiles(); err == nil && len(remaining) > 0 {
			_ = s.store.SetActiveProfile(remaining[0].ID)
		}
	}
	return nil
}

func (s *Service) Switch(id int64) (store.Profile, error) {
	if err := s.store.SetActiveProfile(id); err != nil {
		return store.Profile{}, err
	}
	return s.store.GetProfile(id)
}

func (s *Service) SwitchByName(name string) (store.Profile, error) {
	p, err := s.store.GetProfileByName(name)
	if err != nil {
		return store.Profile{}, err
	}
	if err := s.store.SetActiveProfile(p.ID); err != nil {
		return store.Profile{}, err
	}
	return p, nil
}

func (s *Service) Settings() (store.AppSettings, error) {
	return s.store.GetAppSettings()
}

func (s *Service) SaveSettings(cfg store.AppSettings) error {
	return s.store.SaveAppSettings(cfg)
}

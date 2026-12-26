package strategy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/IProxymate/GoZapret/internal/domain"
)

type Repository struct{ Dir string }

var writes sync.Mutex

const limit = 1 << 20

func Decode(r io.Reader) (domain.CustomStrategy, error) {
	var c domain.CustomStrategy
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return c, err
	}
	if len(data) > limit {
		return c, fmt.Errorf("размер стратегии превышает 1 МБ")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err = d.Decode(&c); err != nil {
		return c, err
	}
	if d.Decode(new(any)) != io.EOF {
		return c, fmt.Errorf("лишние данные после JSON")
	}
	return c, c.Validate()
}
func (r Repository) List() ([]domain.CustomStrategy, error) {
	if r.Dir == "" {
		return nil, nil
	}
	files, err := os.ReadDir(r.Dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []domain.CustomStrategy
	for _, f := range files {
		if !f.Type().IsRegular() || filepath.Ext(f.Name()) != ".json" {
			continue
		}
		file, err := os.Open(filepath.Join(r.Dir, f.Name()))
		if err != nil {
			return nil, err
		}
		c, err := Decode(file)
		file.Close()
		if err != nil || c.ID+".json" != f.Name() {
			slog.Warn("Пропущена некорректная стратегия", "file", f.Name(), "error", err)
			continue
		}
		out = append(out, c)
	}
	return out, nil
}
func (r Repository) Save(c domain.CustomStrategy, builtins []domain.Strategy) error {
	writes.Lock()
	defer writes.Unlock()
	if err := c.Validate(); err != nil {
		return err
	}
	existing, err := r.List()
	if err != nil {
		return err
	}
	for _, v := range existing {
		builtins = append(builtins, v.Strategy())
	}
	for _, v := range builtins {
		if strings.EqualFold(v.Name.String(), c.Name.String()) && (v.Custom == nil || v.Custom.ID != c.ID) {
			return fmt.Errorf("имя «%s» уже используется", c.Name)
		}
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > limit {
		return fmt.Errorf("размер стратегии превышает 1 МБ")
	}
	if err = os.MkdirAll(r.Dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(r.Dir, ".saving-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(r.Dir, c.ID+".json"))
}
func (r Repository) Delete(c domain.CustomStrategy) error {
	writes.Lock()
	defer writes.Unlock()
	if err := c.Validate(); err != nil {
		return err
	}
	return os.Remove(filepath.Join(r.Dir, c.ID+".json"))
}

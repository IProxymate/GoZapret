package domain

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// CustomStrategy references a template in the installed package. The JSON
// contains only editable fields, never shell commands or arbitrary engine flags.
type CustomStrategy struct {
	Schema      int          `json:"schema"`
	ID          string       `json:"id"`
	Name        StrategyName `json:"name"`
	Description string       `json:"description,omitempty"`
	Template    BatFileName  `json:"template,omitempty"`
	Rules       []Rule       `json:"rules,omitempty"`
	Directives  []Directive  `json:"directives,omitempty"`
	Draft       bool         `json:"draft,omitempty"`
}
type Rule struct {
	Source     string      `json:"source"`
	Disabled   bool        `json:"disabled,omitempty"`
	TCP        string      `json:"tcp,omitempty"`
	UDP        string      `json:"udp,omitempty"`
	Include    string      `json:"include,omitempty"`
	Exclude    string      `json:"exclude,omitempty"`
	Processing []Directive `json:"processing,omitempty"`
}

func CloneDirectives(ds []Directive) []Directive {
	out := slices.Clone(ds)
	for i := range out {
		out[i].Params = slices.Clone(ds[i].Params)
	}
	return out
}

func (r Rule) Clone() Rule {
	r.Processing = CloneDirectives(r.Processing)
	return r
}

func IsProcessing(kind string) bool {
	switch kind {
	case "lua-desync", "payload", "out-range", "in-range":
		return true
	}
	return false
}

func ValidateProcessing(ds []Directive) error {
	if len(ds) > 256 {
		return fmt.Errorf("слишком много строк обработки (максимум 256)")
	}
	hasAction := false
	for i, d := range ds {
		if !IsProcessing(d.Kind) {
			return fmt.Errorf("строка %d не относится к обработке пакетов", i+1)
		}
		if err := d.Validate(); err != nil {
			return fmt.Errorf("строка %d: %w", i+1, err)
		}
		hasAction = hasAction || d.Kind == "lua-desync"
	}
	if !hasAction {
		return fmt.Errorf("добавьте хотя бы одно действие")
	}
	return nil
}

func NewStrategyID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

var validID = regexp.MustCompile("^[a-f0-9]{32}$")
var listName = regexp.MustCompile(`^[\pL\pN_. -]+\.txt$`)

func (r Rule) Validate() error {
	if strings.TrimSpace(r.Source) == "" {
		return fmt.Errorf("не выбран шаблон правила")
	}
	if err := (EngineOptions{TCP: r.TCP, UDP: r.UDP}).Defaults().Validate(); err != nil {
		return err
	}
	for _, file := range []string{r.Include, r.Exclude} {
		if file != "" && (!listName.MatchString(file) || !filepath.IsLocal(file)) {
			return fmt.Errorf("некорректное имя списка %q", file)
		}
	}
	if r.Include != "" && strings.EqualFold(r.Include, r.Exclude) {
		return fmt.Errorf("списки включений и исключений совпадают")
	}
	if len(r.Processing) > 0 {
		return ValidateProcessing(r.Processing)
	}
	return nil
}

func (c CustomStrategy) Validate() error {
	if (c.Schema != 1 && c.Schema != 2) || !validID.MatchString(c.ID) {
		return fmt.Errorf("неизвестный формат или идентификатор стратегии")
	}
	if err := c.Name.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(c.Name.String()) != c.Name.String() || strings.ContainsAny(c.Name.String(), "\r\n\x00") || len([]rune(c.Name)) > 80 {
		return fmt.Errorf("проверьте имя стратегии (до 80 символов без пробелов по краям)")
	}
	if c.Schema == 2 {
		return c.validateDirectives()
	}
	if len(c.Directives) > 0 {
		return fmt.Errorf("формат 1 не поддерживает отдельные аргументы")
	}
	file := c.Template.String()
	if c.Template.Validate() != nil || !filepath.IsLocal(file) || filepath.Base(file) != file || strings.ContainsAny(file, ":/\\") {
		return fmt.Errorf("недопустимый шаблон %q", file)
	}
	if len(c.Rules) > 128 {
		return fmt.Errorf("слишком много правил (максимум 128)")
	}
	active := 0
	for i, r := range c.Rules {
		if err := r.Validate(); err != nil {
			return fmt.Errorf("правило %d: %w", i+1, err)
		}
		if !r.Disabled {
			active++
		}
	}
	if active == 0 && !c.Draft {
		return fmt.Errorf("добавьте хотя бы одно активное правило")
	}
	return nil
}

func (c CustomStrategy) Strategy() Strategy {
	c.Directives = CloneDirectives(c.Directives)
	c.Rules = append([]Rule(nil), c.Rules...)
	for i := range c.Rules {
		c.Rules[i] = c.Rules[i].Clone()
	}
	return Strategy{Name: c.Name, Description: c.Description, Custom: &c}
}

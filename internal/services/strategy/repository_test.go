package strategy

import (
	"github.com/IProxymate/GoZapret/internal/domain"
	"strings"
	"testing"
)

func TestRepository(t *testing.T) {
	r := Repository{Dir: t.TempDir()}
	c := domain.CustomStrategy{Schema: 1, ID: domain.NewStrategyID(), Template: "sample.bat", Name: "Моя", Rules: []domain.Rule{{Source: "a"}}}
	if err := r.Save(c, nil); err != nil {
		t.Fatal(err)
	}
	c.Description = "test"
	if err := r.Save(c, nil); err != nil {
		t.Fatal(err)
	}
	list, err := r.List()
	if err != nil || len(list) != 1 || list[0].Description != "test" {
		t.Fatal(list, err)
	}
	d := c
	d.ID = domain.NewStrategyID()
	d.Name = "моя"
	if err = r.Save(d, nil); err == nil {
		t.Fatal("duplicate accepted")
	}
	if err = r.Delete(c); err != nil {
		t.Fatal(err)
	}
	c.Template = "../sample.bat"
	if err = r.Save(c, nil); err == nil {
		t.Fatal("non-local template")
	}
}
func FuzzCustomJSON(f *testing.F) {
	f.Add(`{"schema":1,"id":"bad","args":["bad"]}`)
	f.Add("null")
	f.Fuzz(func(t *testing.T, v string) { _, _ = Decode(strings.NewReader(v)) })
}

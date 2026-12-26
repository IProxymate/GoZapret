package domain

import "testing"

func FuzzRulePorts(f *testing.F) {
	for _, seed := range []string{"1-65535", "443,80", "-1", "1-0", "80,,443", "65536"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, ports string) {
		r := Rule{Source: "sample", TCP: ports}
		if r.Validate() == nil {
			for _, ch := range ports {
				if (ch < '0' || ch > '9') && ch != ',' && ch != '-' {
					t.Fatalf("invalid input accepted: %q", ports)
				}
			}
		}
	})
}

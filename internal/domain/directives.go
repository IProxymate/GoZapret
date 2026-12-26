package domain

import (
	"fmt"
	"net/netip"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type Directive struct {
	Kind   string      `json:"kind"`
	Value  string      `json:"value,omitempty"`
	Params []Parameter `json:"params,omitempty"`
}
type Parameter struct {
	Key   string `json:"key"`
	Value string `json:"value,omitempty"`
}

var (
	directiveName   = regexp.MustCompile(`^[\pL\pN_. +()-]{1,100}$`)
	directiveRange  = regexp.MustCompile(`^([ax]|[npsbd][0-9]{1,9}-?|-?[npsbd][0-9]{1,9}|[npsbd][0-9]{1,9}-[npsbd][0-9]{1,9})$`)
	directiveTokens = regexp.MustCompile(`^[a-zA-Z0-9_]+(,[a-zA-Z0-9_]+)*$`)
	directiveDomain = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)
	directiveParam  = regexp.MustCompile(`^[-a-zA-Z0-9_+.,]+$`)
)

func isListDirective(kind string) bool {
	switch kind {
	case "hostlist", "hostlist-exclude", "ipset", "ipset-exclude":
		return true
	}
	return false
}

func (d Directive) Validate() error {
	bad := fmt.Errorf("некорректное значение параметра --%s", d.Kind)
	v := d.Value
	if len(v) > 4096 || len(d.Params) > 64 || d.Kind != "lua-desync" && len(d.Params) > 0 {
		return bad
	}
	if d.Kind == "new" && v == "" {
		return nil
	}
	if v == "" || strings.TrimSpace(v) != v {
		return bad
	}
	if isListDirective(d.Kind) {
		if len(v) > 255 || !listName.MatchString(v) || !filepath.IsLocal(v) || strings.Contains(v, "..") {
			return bad
		}
		return nil
	}
	switch d.Kind {
	case "name":
		if !directiveName.MatchString(v) {
			return bad
		}
	case "filter-l3":
		if v != "ipv4" && v != "ipv6" {
			return bad
		}
	case "filter-tcp", "filter-udp":
		return (EngineOptions{TCP: v}).Defaults().Validate()
	case "filter-l7", "payload":
		if !directiveTokens.MatchString(v) {
			return bad
		}
	case "in-range", "out-range":
		if !directiveRange.MatchString(v) {
			return bad
		}
	case "hostlist-domains", "hostlist-exclude-domains":
		for _, host := range strings.Split(v, ",") {
			if !validDirectiveHost(host) {
				return bad
			}
		}
	case "ipset-ip", "ipset-exclude-ip":
		for _, item := range strings.Split(v, ",") {
			addr, err := netip.ParseAddr(item)
			if err != nil {
				if _, e := netip.ParsePrefix(item); e != nil {
					return bad
				}
			} else if addr.Zone() != "" {
				return bad
			}
		}
	case "lua-desync":
		return d.validateAction()
	default:
		return fmt.Errorf("неподдерживаемая директива --%s", d.Kind)
	}
	return nil
}

func validDirectiveHost(host string) bool {
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !directiveDomain.MatchString(label) {
			return false
		}
	}
	return true
}

func validTLSMod(value string) bool {
	seenSNI := false
	for _, item := range strings.Split(value, ",") {
		if host, ok := strings.CutPrefix(item, "sni="); ok {
			if seenSNI || !validDirectiveHost(host) {
				return false
			}
			seenSNI = true
		} else if !directiveTokens.MatchString(item) {
			return false
		}
	}
	return true
}

// Only known, non-programmable actions and literal data parameters are allowed.
// Never pass code, action callbacks, paths, or engine variable substitutions.
func LuaActions() []string {
	return strings.Fields("fake multisplit multidisorder multidisorder_legacy fakedsplit fakeddisorder hostfakesplit tcpseg synack synack_split syndata wsize wssize http_hostcase http_domcase http_methodeol http_unixeol drop rst udplen dht_dn pktmod send oob tls_client_hello_clone quic_upgrade")
}

func (d Directive) validateAction() error {
	if !slices.Contains(LuaActions(), d.Value) {
		return fmt.Errorf("неподдерживаемое действие %q", d.Value)
	}
	seen := make(map[string]bool, len(d.Params))
	for _, p := range d.Params {
		if seen[p.Key] {
			return fmt.Errorf("параметр %q указан дважды", p.Key)
		}
		seen[p.Key] = true
		switch p.Key {
		case "nofake4":
			if p.Value != "" {
				return fmt.Errorf("флаг %q не принимает значение", p.Key)
			}
			continue
		case "increment", "min", "max":
			if _, err := strconv.ParseInt(p.Value, 10, 32); err != nil {
				return fmt.Errorf("параметр %q должен быть целым числом", p.Key)
			}
		case "badsum", "badseq", "md5sig", "tcp_md5", "tcp_ts_up", "optional", "nodrop", "ip6_hopbyhop", "ip6_destopt", "ip6_frag", "ip6_routing", "tcp_nots", "tcp_noack", "tcp_ack_flag", "tcp_noopt", "raw", "tls_rand", "tls_rndsni", "tls_dupsid":
			if p.Value == "" {
				continue
			}
		case "repeats":
			n, err := strconv.Atoi(p.Value)
			if err != nil || n < 1 || n > 100 || strconv.Itoa(n) != p.Value {
				return fmt.Errorf("repeats должен быть от 1 до 100")
			}
		case "blob", "pos", "ip_id", "ip_ttl", "ip6_ttl", "ip_autottl", "ip6_autottl", "ip6_flow", "tcp_seq", "tcp_ack", "tcp_ts", "tcp_flags", "tcp_win", "tcp_scale", "tcp_mss", "tcp_md5sig", "seqovl", "seqovl_pattern", "pattern", "host", "midhost", "strategy", "wsize", "scale", "split", "len", "tls_mod", "tls_sni", "ipfrag_pos_tcp", "ipfrag_pos_udp", "dir", "offset", "from", "to", "mode", "payload", "method", "spelling", "fake", "hostcase":
		default:
			return fmt.Errorf("неподдерживаемый параметр %q", p.Key)
		}
		valid := len(p.Value) <= 256
		if p.Key == "tls_mod" {
			valid = valid && validTLSMod(p.Value)
		} else {
			valid = valid && directiveParam.MatchString(p.Value)
		}
		if !valid {
			return fmt.Errorf("некорректное значение параметра %q", p.Key)
		}
	}
	return nil
}

// Arg returns a single ArgsBuilder input token, never a shell command.
func (d Directive) Arg() string {
	if d.Validate() != nil {
		return ""
	}
	if d.Kind == "new" {
		return "--new"
	}
	v := d.Value
	if isListDirective(d.Kind) {
		v = `"%LISTS%` + v + `"`
	} else if d.Kind == "name" && strings.ContainsAny(v, " ()") {
		v = `"` + v + `"`
	}
	var out strings.Builder
	out.WriteString("--" + d.Kind + "=" + v)
	for _, p := range d.Params {
		out.WriteString(":" + p.Key)
		if p.Value != "" {
			out.WriteString("=" + p.Value)
		}
	}
	return out.String()
}

func ParseDirective(input string) (Directive, error) {
	if !strings.HasPrefix(input, "--") || len(input) > 8192 {
		return Directive{}, fmt.Errorf("ожидалась директива --параметр=значение")
	}
	kind, v, hasValue := strings.Cut(input[2:], "=")
	if hasValue == (kind == "new") {
		return Directive{}, fmt.Errorf("неверная форма директивы --%s", kind)
	}
	if kind == "name" || isListDirective(kind) {
		if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
			v = v[1 : len(v)-1]
		}
		if isListDirective(kind) {
			v = strings.TrimPrefix(v, "%LISTS%")
		}
	}
	d := Directive{Kind: kind, Value: v}
	if kind == "lua-desync" {
		parts := strings.Split(v, ":")
		d.Value = parts[0]
		for _, part := range parts[1:] {
			key, val, eq := strings.Cut(part, "=")
			if eq && val == "" {
				return Directive{}, fmt.Errorf("пустое значение %s", key)
			}
			d.Params = append(d.Params, Parameter{Key: key, Value: val})
		}
	}
	if err := d.Validate(); err != nil {
		return Directive{}, err
	}
	return d, nil
}

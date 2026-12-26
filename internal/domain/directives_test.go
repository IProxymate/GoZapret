package domain

import (
	"reflect"
	"testing"
)

func TestDirectiveSerialization(t *testing.T) {
	for _, s := range []string{
		"--new", "--name=general", `--name="Мой профиль"`, `--hostlist="%LISTS%Мой список.txt"`, `--ipset-exclude="%LISTS%exc.txt"`,
		"--filter-l3=ipv6", "--filter-l7=tls,http", "--filter-tcp=80,443", "--filter-udp=1024-65535",
		"--ipset-ip=192.0.2.0/24,2001:db8::1", "--hostlist-exclude-domains=a.example,b.example",
		"--in-range=x", "--out-range=a", "--out-range=-s1", "--in-range=n2-n8", "--payload=tls_client_hello",
		"--lua-desync=fake:blob=quic_google2:repeats=2", "--lua-desync=multidisorder:pos=1,midsld-1:ip_id=zero", "--lua-desync=fake:badsum",
		"--lua-desync=fake:blob=fake_default_tls:tls_mod=rnd,dupsid,sni=www.example.org",
		"--lua-desync=udplen:increment=32:min=1200:max=1300", "--lua-desync=fakedsplit:nofake4",
	} {
		d, err := ParseDirective(s)
		if err != nil || d.Arg() != s {
			t.Fatalf("%s: %v, %q", s, err, d.Arg())
		}
	}
	d, err := ParseDirective("--lua-desync=fake:blob=quic_google2:repeats=2")
	if err != nil || !reflect.DeepEqual(d, Directive{Kind: "lua-desync", Value: "fake", Params: []Parameter{{"blob", "quic_google2"}, {"repeats", "2"}}}) {
		t.Fatal(d, err)
	}
}

func TestDirectiveRejectsUnsafeInput(t *testing.T) {
	for _, s := range []string{
		"--lua-desync=fake:tls_mod=sni=a..b", "--lua-desync=fake:tls_mod=sni=a,sni=b",
		"--lua-desync=fake:tls_mod=sni=x&cmd", "--lua-desync=fake:tls_mod=other=value",
		"--lua-desync=udplen:min=abc", "--lua-desync=fakedsplit:nofake4=1",
		"--new=", "--new=x", "--name=abc\n", "--name=a&b", "--name=%PATH%", "--hostlist=../hosts.txt", `--hostlist="%LISTS%..\x.txt"`, "--ipset=foo.bat", "--filter-tcp=70000", "--filter-udp=90-10", "--ipset-ip=foo", "--payload=all --new", "--lua-init=@evil", "--lua-desync=luaexec:code=test", "--lua-desync=fake:blob=xxx|cmd", "--lua-desync=fake:blob=%var", "--lua-desync=fake:repeats=99999", "--lua-desync=fake:repeats=2:repeats=3", "--lua-desync=fake:code=abc",
	} {
		if _, err := ParseDirective(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	d := Directive{Kind: "name", Value: "a", Params: []Parameter{{"bad", "value"}}}
	if d.Validate() == nil || d.Arg() != "" {
		t.Error("accepted parameters for name")
	}
}

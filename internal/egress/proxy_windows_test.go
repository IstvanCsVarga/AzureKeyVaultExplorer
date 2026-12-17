package egress

import (
	"testing"
	"time"
)

func TestProxySettingsOfWindows(t *testing.T) {
	served := serve(t, script)
	for _, c := range []struct{ target, script, proxy, bypass, want string }{
		{"https://a.vault.azure.net/", "", "", "", "<nil>"},
		{"https://a.vault.azure.net/", "", "proxy.example:8080", "", "http://proxy.example:8080"},
		{"https://a.vault.azure.net/", "", "http://proxy.example:8080", "", "http://proxy.example:8080"},
		{"https://a.vault.azure.net/", "", "http=plain.example:80;https=proxy.example:8080", "", "http://proxy.example:8080"},
		{"https://a.vault.azure.net/", "", "http=plain.example:80", "", "<nil>"},
		{"https://a.vault.azure.net/", "", "https://proxy.example:8443", "", "https://proxy.example:8443"},
		{"https://a.vault.azure.net/", "", "http=plain.example:80;https=https://proxy.example", "", "https://proxy.example"},
		{"https://a.vault.azure.net/", "", "socks5://proxy.example:1080", "", "socks5://proxy.example:1080"},
		{"https://a.vault.azure.net/", "", "http=plain.example:80;socks=socks.example:1080", "", "socks5://socks.example:1080"},
		{"https://a.vault.azure.net/", "", "socks=socks.example:1080;https=proxy.example:8080", "", "http://proxy.example:8080"},
		{"https://a.vault.azure.net/", "", "proxy.example:8080", "<local>;*.vault.azure.net", "<nil>"},
		{"https://a.vault.azure.net/", "", "proxy.example:8080", "https://*.Azure.net:443", "<nil>"},
		{"https://management.azure.com/", "", "proxy.example:8080", "<local>;*.vault.azure.net;azure.com;http://*;*:80", "http://proxy.example:8080"},
		{"https://a.vault.azure.net/", served, "", "", "http://vaults.example:8080"},
		{"https://direct-1.vault.azure.net/", served, "", "", "<nil>"},
		{"https://management.azure.com/", served, "fixed.example:1", "", "http://rest.example:3128"},
		{"https://a.vault.azure.net/", "http://127.0.0.1:1/proxy.pac", "fixed.example:1", "", "http://fixed.example:1"},
	} {
		got, err := bySettings(parse(t, c.target), c.script, c.proxy, c.bypass)
		if err != nil || show(got) != c.want {
			t.Errorf("%s goes through %v, %v, want %s by %q %q %q", c.target, show(got), err, c.want, c.script, c.proxy, c.bypass)
		}
	}
	for what, address := range map[string]string{
		"a script that is not there": "http://127.0.0.1:1/proxy.pac",
		"a script with a mistake":    serve(t, "function FindProxyForURL(url, host) { return nothing }"),
		"a script that never comes":  serve(t, "never"),
	} {
		start := time.Now()
		if got, err := bySettings(parse(t, "https://a.vault.azure.net/"), address, "", ""); err == nil {
			t.Errorf("%s: goes through %s", what, show(got))
		}
		if took := time.Since(start); took > scriptTimeout+time.Second {
			t.Errorf("%s: took %v", what, took)
		}
	}
	for _, odd := range []string{":8080", "http://", "https=", "socks=", "%zz", "ftp://proxy.example", "socks4://proxy.example:1080"} {
		if got, err := bySettings(parse(t, "https://a.vault.azure.net/"), "", odd, ""); err == nil {
			t.Errorf("%q became %s", odd, show(got))
		}
	}
	if _, err := askSystem(parse(t, "https://a.vault.azure.net/")); err != nil {
		t.Errorf("the settings of this computer: %v", err)
	}
}

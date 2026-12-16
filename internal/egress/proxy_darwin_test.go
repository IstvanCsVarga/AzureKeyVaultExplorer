package egress

import (
	"fmt"
	"html"
	"testing"
	"time"
)

func TestProxySettingsOfMacOS(t *testing.T) {
	fixed := `<key>HTTPSEnable</key><integer>1</integer><key>HTTPSProxy</key><string>proxy.example</string><key>HTTPSPort</key><integer>8080</integer>`
	pac := func(address string) string {
		return fmt.Sprintf(`<key>ProxyAutoConfigEnable</key><integer>1</integer><key>ProxyAutoConfigURLString</key><string>%s</string>`, address)
	}
	served := pac(serve(t, script))
	// Profiles of companies and VPN programs can put the script itself there.
	own := func(script string) string {
		return fmt.Sprintf(`<key>ProxyAutoConfigEnable</key><integer>1</integer><key>ProxyAutoConfigJavaScript</key><string>%s</string>`, html.EscapeString(script))
	}
	for _, c := range []struct{ settings, target, want string }{
		{"", "https://a.vault.azure.net/", "<nil>"},
		{fixed, "https://a.vault.azure.net/", "http://proxy.example:8080"},
		{`<key>HTTPSEnable</key><integer>0</integer><key>HTTPSProxy</key><string>proxy.example</string><key>HTTPSPort</key><integer>8080</integer>`, "https://a.vault.azure.net/", "<nil>"},
		{fixed + `<key>ExceptionsList</key><array><string>*.vault.azure.net</string></array>`, "https://a.vault.azure.net/", "<nil>"},
		{fixed + `<key>ExceptionsList</key><array><string>*.vault.azure.net</string></array>`, "https://management.azure.com/", "http://proxy.example:8080"},
		// What is only for unencrypted pages is not for us.
		{`<key>HTTPEnable</key><integer>1</integer><key>HTTPProxy</key><string>proxy.example</string><key>HTTPPort</key><integer>8080</integer>`, "https://a.vault.azure.net/", "<nil>"},
		{`<key>SOCKSEnable</key><integer>1</integer><key>SOCKSProxy</key><string>socks.example</string><key>SOCKSPort</key><integer>1080</integer>`, "https://a.vault.azure.net/", "socks5://socks.example:1080"},
		{`<key>HTTPSEnable</key><integer>1</integer><key>HTTPSProxy</key><string></string><key>HTTPSPort</key><integer>8080</integer>`, "https://a.vault.azure.net/", "<nil>"},
		{served, "https://a.vault.azure.net/", "http://vaults.example:8080"},
		{served, "https://direct-1.vault.azure.net/", "<nil>"},
		{served, "https://socks-1.vault.azure.net/", "socks5://socks.example:1080"},
		{served, "https://management.azure.com/", "http://rest.example:3128"},
		{own(script), "https://a.vault.azure.net/", "http://vaults.example:8080"},
		{own(script), "https://direct-1.vault.azure.net/", "<nil>"},
	} {
		got, err := bySettings(parse(t, c.target), "<dict>"+c.settings+"</dict>")
		if err != nil || show(got) != c.want {
			t.Errorf("%s\n\tgoes through %v, %v, want %s by %s", c.target, show(got), err, c.want, c.settings)
		}
	}
	mistake := "function FindProxyForURL(url, host) { return nothing }"
	for what, settings := range map[string]string{
		"a script that is not there":              pac("http://127.0.0.1:1/proxy.pac"),
		"a script with a mistake":                 pac(serve(t, mistake)),
		"a script that never comes":               pac(serve(t, "never")),
		"a script with a mistake in the settings": own(mistake),
	} {
		start := time.Now()
		if got, err := bySettings(parse(t, "https://a.vault.azure.net/"), "<dict>"+settings+"</dict>"); err == nil {
			t.Errorf("%s: goes through %s", what, show(got))
		}
		if took := time.Since(start); took > scriptTimeout+time.Second {
			t.Errorf("%s: took %v", what, took)
		}
	}
	if _, err := bySettings(parse(t, "https://a.vault.azure.net/"), ""); err != nil {
		t.Errorf("the settings of this Mac: %v", err)
	}
}

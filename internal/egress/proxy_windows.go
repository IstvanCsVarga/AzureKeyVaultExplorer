package egress

import (
	"fmt"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winhttp        = windows.NewLazySystemDLL("winhttp.dll")
	open           = winhttp.NewProc("WinHttpOpen")
	closeHandle    = winhttp.NewProc("WinHttpCloseHandle")
	getUserProxy   = winhttp.NewProc("WinHttpGetIEProxyConfigForCurrentUser")
	getProxyForURL = winhttp.NewProc("WinHttpGetProxyForUrl")
	globalFree     = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")
)

// userProxy is WINHTTP_CURRENT_USER_IE_PROXY_CONFIG.
type userProxy struct {
	autoDetect            int32
	script, proxy, bypass *uint16
}

// autoProxyOptions is WINHTTP_AUTOPROXY_OPTIONS.
type autoProxyOptions struct {
	flags, detect uint32
	script        *uint16
	_             uintptr
	_             uint32
	logOn         int32
}

// proxyInfo is WINHTTP_PROXY_INFO.
type proxyInfo struct {
	_             uint32
	proxy, bypass *uint16
}

// askSystem leaves out what Windows calls detecting the settings. It asks the
// network for a script, and anybody on the network could answer.
func askSystem(target *url.URL) (*url.URL, error) {
	var c userProxy
	if ok, _, err := getUserProxy.Call(uintptr(unsafe.Pointer(&c))); ok == 0 {
		return nil, fmt.Errorf("could not read the proxy settings: %w", err)
	}
	return bySettings(target, take(c.script), take(c.proxy), take(c.bypass))
}

// take returns a text that Windows has allocated, and frees it.
func take(s *uint16) string {
	if s == nil {
		return ""
	}
	defer globalFree.Call(uintptr(unsafe.Pointer(s)))
	return windows.UTF16PtrToString(s)
}

func bySettings(target *url.URL, script, proxy, bypass string) (*url.URL, error) {
	if script != "" {
		type answer struct {
			proxy *url.URL
			err   error
		}
		answered := make(chan answer, 1)
		go func() {
			u, err := byScript(target, script)
			answered <- answer{u, err}
		}()
		late := time.NewTimer(scriptTimeout)
		defer late.Stop()
		a := answer{err: fmt.Errorf("no script for proxies from %s within %v", script, scriptTimeout)}
		select {
		case a = <-answered:
		case <-late.C:
		}
		if a.err == nil || proxy == "" {
			return a.proxy, a.err
		}
	}
	if bypassed(target.Hostname(), bypass) {
		return nil, nil
	}
	return first(proxy)
}

func byScript(target *url.URL, script string) (*url.URL, error) {
	const scriptFromURL, inOtherProcess = 0x2, 0x20000
	session, _, err := open.Call(0, 0, 0, 0, 0)
	if session == 0 {
		return nil, err
	}
	defer closeHandle.Call(session)
	from, err := windows.UTF16PtrFromString(script)
	if err != nil {
		return nil, err
	}
	to, err := windows.UTF16PtrFromString(target.String())
	if err != nil {
		return nil, err
	}
	// Whoever serves the script does not get the user's password.
	options := autoProxyOptions{flags: scriptFromURL | inOtherProcess, script: from}
	var found proxyInfo
	if ok, _, err := getProxyForURL.Call(session, uintptr(unsafe.Pointer(to)), uintptr(unsafe.Pointer(&options)), uintptr(unsafe.Pointer(&found))); ok == 0 {
		return nil, fmt.Errorf("could not run the script for proxies: %w", err)
	}
	proxy := take(found.proxy)
	take(found.bypass)
	return first(proxy)
}

// separate splits the lists of Windows, such as "a:80;b:80".
func separate(list string) []string {
	return strings.FieldsFunc(strings.ToLower(list), func(r rune) bool { return r == ';' || unicode.IsSpace(r) })
}

// first returns the first proxy for encrypted connections in a list such as
// "a:80" or "http=a:80;https=b:80;socks=c:80", as browsers read it: socks is for
// what has no proxy of its own, and "https://b:443" means that the proxy itself
// wants an encrypted connection.
func first(list string) (*url.URL, error) {
	var socks []string
	for _, entry := range separate(list) {
		kind, address, ok := strings.Cut(entry, "=")
		switch {
		case !ok:
			return at(entry, "http")
		case kind == "https":
			return at(address, "http")
		case kind == "socks":
			socks = append(socks, address)
		}
	}
	if socks != nil {
		return at(socks[0], "socks5")
	}
	return nil, nil
}

func at(address, scheme string) (*url.URL, error) {
	if !strings.Contains(address, "://") {
		address = scheme + "://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || !slices.Contains([]string{"http", "https", "socks5"}, u.Scheme) {
		return nil, fmt.Errorf("%q is not the address of a proxy that can be used", address)
	}
	return &url.URL{Scheme: u.Scheme, Host: u.Host}, nil
}

// bypassed says whether host is on the list of those that need no proxy, such
// as "*.example.com;<local>".
func bypassed(host, list string) bool {
	for _, entry := range separate(list) {
		entry = strings.TrimSuffix(strings.TrimPrefix(entry, "https://"), ":443")
		if ok, _ := path.Match(entry, strings.ToLower(host)); ok {
			return true
		}
	}
	return false
}

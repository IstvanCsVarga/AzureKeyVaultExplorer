package egress

/*
#cgo LDFLAGS: -framework CFNetwork -framework CoreFoundation
#include <CFNetwork/CFNetwork.h>
#include <stdlib.h>

enum { proxyFailed, proxyNone, proxyHTTP, proxySOCKS };

static void scriptDone(void *list, CFArrayRef proxies, CFErrorRef error) {
	if (proxies != NULL) *(CFArrayRef *)list = CFRetain(proxies);
	CFRunLoopStop(CFRunLoopGetCurrent());
}

// runScript returns what a script says, or NULL. The settings have its address
// or the script itself. macOS runs it in a process of its own.
static CFArrayRef runScript(CFURLRef address, CFStringRef script, CFURLRef target, double timeout) {
	CFArrayRef list = NULL;
	CFStreamClientContext context = {0, &list};
	CFRunLoopSourceRef source = script != NULL
		? CFNetworkExecuteProxyAutoConfigurationScript(script, target, scriptDone, &context)
		: CFNetworkExecuteProxyAutoConfigurationURL(address, target, scriptDone, &context);
	if (source == NULL) return NULL;
	CFStringRef mode = CFSTR("io.github.istvancsvarga.strongroom.proxy");
	CFRunLoopAddSource(CFRunLoopGetCurrent(), source, mode);
	CFRunLoopRunInMode(mode, timeout, false);
	CFRunLoopSourceInvalidate(source);
	CFRelease(source);
	return list;
}

// findProxy says how to reach target by settings, an XML property list, or by
// those of the system if it is NULL. It gives up host for the caller to free.
static int findProxy(const char *target, const char *settings, double timeout, char **host, int *port) {
	int kind = proxyFailed;
	CFURLRef url = CFURLCreateWithBytes(NULL, (const UInt8 *)target, strlen(target), kCFStringEncodingUTF8, NULL);
	CFDictionaryRef dict = NULL;
	if (settings == NULL) {
		dict = CFNetworkCopySystemProxySettings();
	} else {
		CFDataRef xml = CFDataCreate(NULL, (const UInt8 *)settings, strlen(settings));
		dict = CFPropertyListCreateWithData(NULL, xml, kCFPropertyListImmutable, NULL, NULL);
		CFRelease(xml);
	}
	CFArrayRef list = url != NULL && dict != NULL ? CFNetworkCopyProxiesForURL(url, dict) : NULL;
	// The first one is the best, the others are for when it does not work.
	CFDictionaryRef first = list != NULL && CFArrayGetCount(list) > 0 ? CFArrayGetValueAtIndex(list, 0) : NULL;
	CFURLRef address = first != NULL ? CFDictionaryGetValue(first, kCFProxyAutoConfigurationURLKey) : NULL;
	CFStringRef script = first != NULL ? CFDictionaryGetValue(first, kCFProxyAutoConfigurationJavaScriptKey) : NULL;
	if (address != NULL || script != NULL) {
		CFArrayRef found = runScript(address, script, url, timeout);
		first = found != NULL && CFArrayGetCount(found) > 0 ? CFArrayGetValueAtIndex(found, 0) : NULL;
		CFRelease(list);
		list = found;
	}
	if (first != NULL) {
		CFStringRef type = CFDictionaryGetValue(first, kCFProxyTypeKey), name = CFDictionaryGetValue(first, kCFProxyHostNameKey);
		CFNumberRef number = CFDictionaryGetValue(first, kCFProxyPortNumberKey);
		if (CFEqual(type, kCFProxyTypeNone) || (name != NULL && CFStringGetLength(name) == 0)) {
			kind = proxyNone;
		} else if (name != NULL && number != NULL && CFNumberGetValue(number, kCFNumberIntType, port)) {
			CFIndex size = CFStringGetMaximumSizeForEncoding(CFStringGetLength(name), kCFStringEncodingUTF8) + 1;
			*host = malloc(size);
			if (CFStringGetCString(name, *host, size, kCFStringEncodingUTF8)) {
				if (CFEqual(type, kCFProxyTypeHTTP) || CFEqual(type, kCFProxyTypeHTTPS)) kind = proxyHTTP;
				if (CFEqual(type, kCFProxyTypeSOCKS)) kind = proxySOCKS;
			}
		}
	}
	if (list != NULL) CFRelease(list);
	if (dict != NULL) CFRelease(dict);
	if (url != NULL) CFRelease(url);
	return kind;
}
*/
import "C"

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"unsafe"
)

func askSystem(target *url.URL) (*url.URL, error) { return bySettings(target, "") }

// bySettings takes a property list in place of the system's settings, for tests.
func bySettings(target *url.URL, settings string) (*url.URL, error) {
	address := C.CString(target.String())
	defer C.free(unsafe.Pointer(address))
	var list *C.char
	if settings != "" {
		list = C.CString(settings)
		defer C.free(unsafe.Pointer(list))
	}
	var host *C.char
	var port C.int
	kind := C.findProxy(address, list, C.double(scriptTimeout.Seconds()), &host, &port)
	defer C.free(unsafe.Pointer(host))
	at := net.JoinHostPort(C.GoString(host), strconv.Itoa(int(port)))
	switch kind {
	case C.proxyNone:
		return nil, nil
	case C.proxyHTTP:
		return &url.URL{Scheme: "http", Host: at}, nil
	case C.proxySOCKS:
		return &url.URL{Scheme: "socks5", Host: at}, nil
	}
	return nil, errors.New("macOS could not say which proxy to use")
}

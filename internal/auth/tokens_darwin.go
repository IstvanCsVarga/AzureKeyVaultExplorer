package auth

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <stdlib.h>
#include <string.h>

// These functions are old. The new ones cannot delete what another version of
// the app has stored, and cannot tell whether macOS would ask the user.
#pragma clang diagnostic ignored "-Wdeprecated-declarations"

// What azidentity/cache calls the account of all its items.
static const char account[] = "MSALCache";

static OSStatus find(const char *name, UInt32 *size, void **data, SecKeychainItemRef *item) {
	return SecKeychainFindGenericPassword(NULL, strlen(name), name, strlen(account), account, size, data, item);
}

static OSStatus deleteItem(const char *name) {
	SecKeychainItemRef item = NULL;
	OSStatus status = find(name, NULL, NULL, &item);
	if (status == errSecSuccess) {
		status = SecKeychainItemDelete(item);
		CFRelease(item);
	}
	return status == errSecItemNotFound ? errSecSuccess : status;
}

// isForeign says whether macOS would ask the user before it lets us read an
// item, and not because the whole keychain is locked.
static int isForeign(const char *name) {
	SecKeychainItemRef item = NULL;
	if (find(name, NULL, NULL, &item) != errSecSuccess) return 0;
	SecKeychainRef keychain = NULL;
	SecKeychainStatus state = 0;
	if (SecKeychainItemCopyKeychain(item, &keychain) == errSecSuccess) {
		SecKeychainGetStatus(keychain, &state);
		CFRelease(keychain);
	}
	CFRelease(item);
	if (!(state & kSecUnlockStateStatus)) return 0;

	UInt32 size = 0;
	void *data = NULL;
	Boolean mayAsk = true;
	SecKeychainGetUserInteractionAllowed(&mayAsk);
	SecKeychainSetUserInteractionAllowed(false);
	OSStatus status = find(name, &size, &data, NULL);
	SecKeychainSetUserInteractionAllowed(mayAsk);
	if (data != NULL) {
		memset_s(data, size, 0, size);
		SecKeychainItemFreeContent(NULL, data);
	}
	return status == errSecAuthFailed;
}
*/
import "C"

import (
	"fmt"
	"os"
	"unsafe"
)

func tokenDir() (string, error) { return os.UserHomeDir() }

func deleteSecret(name string) error {
	s := C.CString(name)
	defer C.free(unsafe.Pointer(s))
	if status := C.deleteItem(s); status != 0 {
		return fmt.Errorf("macOS did not delete the stored sign-in (%d)", int(status))
	}
	return nil
}

func isForeign(name string) bool {
	s := C.CString(name)
	defer C.free(unsafe.Pointer(s))
	return C.isForeign(s) != 0
}

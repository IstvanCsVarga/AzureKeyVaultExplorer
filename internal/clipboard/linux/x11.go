//go:build linux

package linux

/*
#cgo pkg-config: xcb
#include <stdlib.h>
#include <xcb/xcb.h>
*/
import "C"

import (
	"errors"
	"sync"
	"unsafe"
)

// selection is a copy on an X server: a window that owns the clipboard and
// answers the apps that ask it for the text. It uses XCB, because Xlib ends the
// whole app when the server goes away.
type selection struct {
	window             C.xcb_window_t
	clipboard, targets C.xcb_atom_t
	content            map[C.xcb_atom_t]string // by what an app may ask for
	since              C.xcb_timestamp_t       // when the clipboard became ours
	gone               chan struct{}           // closed once it is not ours any more

	mu sync.Mutex // held to end the connection, and to use it outside serve
	c  *C.xcb_connection_t
}

// viaX11 is for X11 sessions and for GNOME on Wayland, which passes on what its
// X server, Xwayland, has on the clipboard, whichever window has the focus.
func viaX11(secret string) (held, error) {
	s := connect()
	if !s.take(secret) {
		C.xcb_disconnect(s.c)
		return held{}, errors.New("this desktop does not let Strongroom use the clipboard in the background, so it could not clear a secret again. On GNOME, install Xwayland")
	}
	go s.serve()
	return held{s.giveUp, s.gone}, nil
}

func connect() *selection {
	return &selection{c: C.xcb_connect(nil, nil), content: map[C.xcb_atom_t]string{}, gone: make(chan struct{})}
}

// take makes the clipboard ours.
func (s *selection) take(secret string) bool {
	if C.xcb_connection_has_error(s.c) != 0 {
		return false
	}
	s.clipboard, s.targets = s.atom("CLIPBOARD"), s.atom("TARGETS")
	for _, kind := range kinds {
		s.content[s.atom(kind)] = secret
	}
	s.content[s.atom(mark)] = skip
	root := C.xcb_setup_roots_iterator(C.xcb_get_setup(s.c)).data.root
	events := C.uint32_t(C.XCB_EVENT_MASK_PROPERTY_CHANGE)
	s.window = C.xcb_generate_id(s.c)
	C.xcb_create_window(s.c, 0, s.window, root, 0, 0, 1, 1, 0, C.XCB_WINDOW_CLASS_INPUT_ONLY, 0, C.XCB_CW_EVENT_MASK, unsafe.Pointer(&events))
	// Adding nothing to a property is how to ask the server for its time.
	C.xcb_change_property(s.c, C.XCB_PROP_MODE_APPEND, s.window, C.XCB_ATOM_WM_NAME, C.XCB_ATOM_STRING, 8, 0, nil)
	C.xcb_flush(s.c)
	e := C.xcb_wait_for_event(s.c)
	if e == nil {
		return false
	}
	defer C.free(unsafe.Pointer(e))
	if e.response_type != C.XCB_PROPERTY_NOTIFY {
		return false
	}
	s.since = (*C.xcb_property_notify_event_t)(unsafe.Pointer(e)).time
	C.xcb_set_selection_owner(s.c, s.window, s.clipboard, s.since)
	return s.owner() == s.window
}

func (s *selection) atom(name string) C.xcb_atom_t {
	n := C.CString(name)
	defer C.free(unsafe.Pointer(n))
	r := C.xcb_intern_atom_reply(s.c, C.xcb_intern_atom(s.c, 0, C.uint16_t(len(name)), n), nil)
	if r == nil {
		return C.XCB_NONE
	}
	defer C.free(unsafe.Pointer(r))
	return r.atom
}

func (s *selection) owner() C.xcb_window_t {
	r := C.xcb_get_selection_owner_reply(s.c, C.xcb_get_selection_owner(s.c, s.clipboard), nil)
	if r == nil {
		return C.XCB_NONE
	}
	defer C.free(unsafe.Pointer(r))
	return r.owner
}

// serve answers other apps until the clipboard is not ours any more.
func (s *selection) serve() {
	defer close(s.gone)
	for ours := true; ours; {
		e := C.xcb_wait_for_event(s.c)
		if e == nil {
			break // the server is gone
		}
		switch e.response_type {
		case C.XCB_SELECTION_REQUEST:
			s.answer((*C.xcb_selection_request_event_t)(unsafe.Pointer(e)))
		case C.XCB_SELECTION_CLEAR:
			ours = false
		}
		C.free(unsafe.Pointer(e))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	C.xcb_disconnect(s.c)
	s.c = nil
}

func (s *selection) answer(r *C.xcb_selection_request_event_t) {
	where := r.property
	if where == C.XCB_NONE {
		where = r.target // very old apps expect that
	}
	if text, ok := s.content[r.target]; ok {
		C.xcb_change_property(s.c, C.XCB_PROP_MODE_REPLACE, r.requestor, where, r.target, 8, C.uint32_t(len(text)), unsafe.Pointer(unsafe.StringData(text)))
	} else if r.target == s.targets {
		all := []C.xcb_atom_t{s.targets}
		for kind := range s.content {
			all = append(all, kind)
		}
		C.xcb_change_property(s.c, C.XCB_PROP_MODE_REPLACE, r.requestor, where, C.XCB_ATOM_ATOM, 32, C.uint32_t(len(all)), unsafe.Pointer(&all[0]))
	} else {
		where = C.XCB_NONE
	}
	var event [8]uint32 // XCB sends 32 bytes, and the struct is smaller
	done := (*C.xcb_selection_notify_event_t)(unsafe.Pointer(&event))
	done.response_type = C.XCB_SELECTION_NOTIFY
	done.time, done.requestor, done.selection, done.target, done.property = r.time, r.requestor, r.selection, r.target, where
	C.xcb_send_event(s.c, 0, r.requestor, 0, (*C.char)(unsafe.Pointer(&event)))
	C.xcb_flush(s.c)
}

// giveUp tells the server that the clipboard has no owner any more. Just going
// away is not enough: GNOME would bring the text back. The server ignores the
// request if something was copied after since.
func (s *selection) giveUp() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.c != nil {
		C.xcb_set_selection_owner(s.c, C.XCB_NONE, s.clipboard, s.since)
		s.owner() // the answer comes after the server has done it
	}
}

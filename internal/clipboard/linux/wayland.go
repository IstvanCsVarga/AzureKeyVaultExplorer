//go:build linux

package linux

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// The objects of a connection. The client numbers them.
const (
	display  uint32 = 1 + iota // wl_display
	registry                   // wl_registry
	listed                     // wl_callback, called once everything is in the registry
	seat                       // wl_seat
	manager                    // ext_data_control_manager_v1 or its forerunner
	device                     // ext_data_control_device_v1
	source                     // ext_data_control_source_v1
	taken                      // wl_callback, called once the clipboard is ours
)

// wayland is a connection to a Wayland compositor. It speaks the protocol
// itself, which takes no more code than calling the C library would.
type wayland struct {
	*net.UnixConn
	in  []byte // what has arrived after the last event
	fds []int  // and the file descriptors that came with it
}

// viaWayland is for compositors that let an app use the clipboard without
// having the focus: KDE's, Sway, Hyprland and others, but not GNOME's.
func viaWayland(secret string) (held, error) {
	name := os.Getenv("WAYLAND_DISPLAY")
	if name == "" {
		return held{}, errors.New("this is not a Wayland session")
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), name)
	}
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: name, Net: "unix"})
	if err != nil {
		return held{}, err
	}
	w := &wayland{UnixConn: conn}
	_ = w.SetDeadline(time.Now().Add(2 * time.Second))
	if err := w.take(); err != nil {
		w.Close()
		return held{}, err
	}
	result, gone := make(chan error, 2), make(chan struct{})
	go func() {
		defer close(gone)
		w.serve(secret, result)
	}()
	if err := <-result; err != nil {
		return held{}, err
	}
	_ = w.SetDeadline(time.Time{})
	// The compositor empties the clipboard when its owner goes away. That
	// cannot hit what somebody else has copied since.
	return held{func() { w.Close() }, gone}, nil
}

// take asks the compositor for the clipboard.
func (w *wayland) take() error {
	if _, err := w.Write(append(request(display, 1, registry), request(display, 0, listed)...)); err != nil { // get_registry, sync
		return err
	}
	var protocol string
	var managerName, seatName uint32 // the compositor's numbers for them
	for {
		object, event, body, err := w.next()
		if err != nil {
			return err
		}
		if object == listed {
			break
		}
		if object != registry || event != 0 { // global
			continue
		}
		switch kind := text(body, 4); kind {
		case "wl_seat":
			seatName = number(body, 0)
		case "ext_data_control_manager_v1", "zwlr_data_control_manager_v1":
			if protocol != "ext_data_control_manager_v1" {
				protocol, managerName = kind, number(body, 0)
			}
		}
	}
	if protocol == "" || seatName == 0 {
		return errors.New("only the app in front may use the clipboard")
	}
	out := append(request(registry, 0, seatName, "wl_seat", uint32(1), seat), // bind
		request(registry, 0, managerName, protocol, uint32(1), manager)...) // bind
	out = append(out, request(manager, 1, device, seat)...) // get_data_device
	out = append(out, request(manager, 0, source)...)       // create_data_source
	for _, kind := range append(kinds, mark) {
		out = append(out, request(source, 0, kind)...) // offer
	}
	out = append(out, request(device, 0, source)...) // set_selection
	_, err := w.Write(append(out, request(display, 0, taken)...))
	return err
}

// serve answers other apps until the clipboard is not ours any more. The first
// result tells whether it ever was.
func (w *wayland) serve(secret string, result chan<- error) {
	defer w.Close()
	for {
		object, event, body, err := w.next()
		switch {
		case err != nil:
			result <- err
			return
		case object == display && event == 0: // error
			result <- fmt.Errorf("the compositor refused the clipboard: %s", text(body, 8))
			return
		case object == source && event == 1: // cancelled: something else has been copied
			result <- nil
			return
		case object == taken:
			result <- nil
		case object == source && event == 0 && len(w.fds) > 0: // send
			to := os.NewFile(uintptr(w.fds[0]), "clipboard")
			w.fds = w.fds[1:]
			content := secret
			if text(body, 0) == mark {
				content = skip
			}
			go func() { // the app may never read it
				defer to.Close()
				_, _ = io.WriteString(to, content)
			}()
		}
	}
}

// next waits for the next event.
func (w *wayland) next() (object uint32, event uint16, body []byte, err error) {
	for {
		if size := int(number(w.in, 4) >> 16); size >= 8 && size <= len(w.in) {
			object, event, body = number(w.in, 0), uint16(number(w.in, 4)), w.in[8:size]
			w.in = w.in[size:]
			return object, event, body, nil
		}
		more, rights := make([]byte, 4096), make([]byte, unix.CmsgSpace(28*4)) // libwayland sends no more at once
		n, r, _, _, err := w.ReadMsgUnix(more, rights)
		if err != nil {
			return 0, 0, nil, err
		}
		w.in = append(w.in, more[:n]...)
		messages, err := unix.ParseSocketControlMessage(rights[:r])
		if err != nil {
			return 0, 0, nil, err
		}
		for _, m := range messages {
			fds, err := unix.ParseUnixRights(&m)
			if err != nil {
				return 0, 0, nil, err
			}
			w.fds = append(w.fds, fds...)
		}
	}
}

// request is a call of one of an object's methods. A number goes as it is, a
// text with its length in front, a zero at the end, and up to a multiple of four.
func request(object uint32, method uint16, args ...any) []byte {
	var body []byte
	for _, a := range args {
		switch v := a.(type) {
		case uint32:
			body = binary.NativeEndian.AppendUint32(body, v)
		case string:
			body = binary.NativeEndian.AppendUint32(body, uint32(len(v)+1))
			body = append(append(body, v...), make([]byte, 4-len(v)%4)...)
		}
	}
	head := binary.NativeEndian.AppendUint32(nil, object)
	head = binary.NativeEndian.AppendUint32(head, uint32(len(body)+8)<<16|uint32(method))
	return append(head, body...)
}

// number reads a number out of an event. It is 0 if the event ends before it.
func number(b []byte, at int) uint32 {
	if len(b) < at+4 {
		return 0
	}
	return binary.NativeEndian.Uint32(b[at:])
}

// text reads a text out of an event. It is empty if the event ends before it.
func text(b []byte, at int) string {
	n := int(number(b, at))
	if n < 1 || len(b) < at+4+n {
		return ""
	}
	return string(b[at+4 : at+4+n-1])
}

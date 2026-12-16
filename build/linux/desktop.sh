#!/bin/bash
# Runs a command in a desktop of its own that nobody sees:
#
#   build/linux/desktop.sh x11|gnome|sway go test -tags demo .
#
# They need, in Ubuntu's words: dbus and
#   x11:   xvfb xauth openbox
#   gnome: mutter xwayland
#   sway:  sway
set -e

if [ "$1" != inside ]; then
	exec dbus-run-session -- "$0" inside "$@"
fi
desktop=$2
shift 2

if [ "$desktop" = x11 ]; then
	# Without a window manager no window would get the keyboard.
	exec xvfb-run -a -s '-screen 0 1600x1000x24' bash -c 'openbox & sleep 1; exec "$@"' x11 "$@"
fi

XDG_RUNTIME_DIR=$(mktemp -d)
export XDG_RUNTIME_DIR LIBGL_ALWAYS_SOFTWARE=1
log=$XDG_RUNTIME_DIR/log
case $desktop in
gnome)
	export XDG_CURRENT_DESKTOP=GNOME XDG_SESSION_TYPE=wayland
	mutter --headless --wayland --wayland-display wayland-1 --virtual-monitor 1280x800 >"$log" 2>&1 &
	;;
sway)
	export SWAYSOCK=$XDG_RUNTIME_DIR/sway
	WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1 WLR_RENDERER=pixman sway -c /dev/null >"$log" 2>&1 &
	;;
esac
trap 'kill %1' EXIT

export WAYLAND_DISPLAY=wayland-1
for _ in {1..100}; do
	[ -S "$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" ] && break
	sleep 0.1
done
sleep 1
if [ "$desktop" = gnome ]; then # X11 programs run there as well
	DISPLAY=$(sed -n 's/.*X11 display \(:[0-9]*\).*/\1/p' "$log")
	XAUTHORITY=$(ls "$XDG_RUNTIME_DIR"/.mutter-Xwaylandauth.*)
	export DISPLAY XAUTHORITY
fi
"$@"

#!/bin/bash
# Starts the installed app and checks that the page is in WebKit's sandbox. Saves
# a picture of the screen:
#
#   build/linux/desktop.sh x11 build/linux/check.sh bin/picture.png
#
# It needs xdotool and imagemagick.
set -e

strongroom &
app=$!
for _ in {1..60}; do
	xdotool search --name '^Strongroom$' >/dev/null && break
	sleep 0.5
done
sleep 5
import -window root "$1"

page=$(pgrep -x WebKitWebProces) # Linux cuts names after 15 letters
grep '^Seccomp:.*2$' "/proc/$page/status"
if [ "$(readlink "/proc/$page/ns/user")" = "$(readlink "/proc/$app/ns/user")" ]; then
	echo "the page is not in a sandbox"
	exit 1
fi
echo "the page is in a sandbox"

kill $app
wait $app

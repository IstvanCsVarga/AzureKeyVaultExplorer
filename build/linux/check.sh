#!/bin/bash
# Starts the installed app and checks that its window comes up with a page that
# works, and that the page is in WebKit's sandbox. Saves a picture of the screen:
#
#   build/linux/desktop.sh x11 build/linux/check.sh bin/picture.png
#
# It needs xdotool and imagemagick.
set -e

# While nobody has signed in, the page starts by asking for the session of az.
# This az shows that the page has loaded and can talk to the program.
folder=$(mktemp -d)
printf '#!/bin/sh\ntouch "%s/asked"\nexit 1\n' "$folder" >"$folder/az"
chmod +x "$folder/az"

PATH=$folder:$PATH XDG_CONFIG_HOME=$folder strongroom &
app=$!
for _ in {1..60}; do
	window=$(xdotool search --onlyvisible --name '^Strongroom$') && [ -e "$folder/asked" ] && break
	sleep 0.5
done
if [ -z "$window" ]; then
	echo "there is no window"
	exit 1
fi
if [ ! -e "$folder/asked" ]; then
	echo "the page does not work"
	exit 1
fi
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
rm -r "$folder"

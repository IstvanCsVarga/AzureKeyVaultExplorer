#!/bin/bash
# Starts the app from its disk image, checks that its page works, and quits it.
# With a second name it also saves a picture of the screen:
#
#   build/darwin/check.sh bin/Strongroom-2.0.0.dmg [bin/picture.png]
#
# Nobody may have signed in to Strongroom on this Mac.
set -e

folder=$(mktemp -d)
app=$folder/Strongroom.app
hdiutil attach -quiet -readonly -nobrowse -mountpoint "$folder/image" "$1"
cp -R "$folder/image/Strongroom.app" "$app"
hdiutil detach -quiet "$folder/image"

codesign --verify --strict "$app"
codesign --display --verbose "$app" 2>&1 | grep 'flags=.*runtime'

# While nobody has signed in, the page starts by asking for the session of az.
# This az shows that the page has loaded and can talk to the program.
printf '#!/bin/sh\ntouch "%s/asked"\nexit 1\n' "$folder" >"$folder/az"
chmod +x "$folder/az"
open -n --env "PATH=$folder:$PATH" "$app"
for _ in {1..60}; do
	[ -e "$folder/asked" ] && break
	sleep 0.5
done
process=$(pgrep -f "$app/Contents/MacOS/strongroom")
if [ ! -e "$folder/asked" ]; then
	echo "the page does not work"
	kill "$process"
	exit 1
fi
if [ -n "$2" ]; then
	sleep 5
	screencapture -x "$2"
fi
kill "$process"
for _ in {1..20}; do
	if ! kill -0 "$process" 2>/dev/null; then
		echo "the app has started and quit"
		rm -r "$folder"
		exit
	fi
	sleep 0.5
done
echo "the app does not quit"
exit 1

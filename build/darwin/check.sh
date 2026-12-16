#!/bin/bash
# Starts the app from its disk image and quits it. With a second name it also
# saves a picture of the screen:
#
#   build/darwin/check.sh bin/Strongroom-2.0.0.dmg [bin/picture.png]
set -e

folder=$(mktemp -d)
app=$folder/Strongroom.app
hdiutil attach -quiet -readonly -nobrowse -mountpoint "$folder/image" "$1"
cp -R "$folder/image/Strongroom.app" "$app"
hdiutil detach -quiet "$folder/image"

codesign --verify --strict "$app"
codesign --display --verbose "$app" 2>&1 | grep 'flags=.*runtime'

open -n "$app"
sleep 8
process=$(pgrep -f "$app/Contents/MacOS/strongroom")
if [ -n "$2" ]; then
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

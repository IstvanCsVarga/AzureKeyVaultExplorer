#!/bin/sh
# Loads the profile now, and not only after the next restart.
set -e
if [ "$1" = configure ] && aa-enabled --quiet 2>/dev/null; then
	apparmor_parser --replace --write-cache --skip-read-cache /etc/apparmor.d/strongroom || true
fi

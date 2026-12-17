#!/bin/sh
# SPDX-FileCopyrightText: 2026 Erik Axel Broberg
# SPDX-License-Identifier: AGPL-3.0-only
#
# Prints an image reference rewritten to pull through the Google mirror of
# Docker Hub (mirror.gcr.io), so that CI does not exhaust Docker Hub's pull
# quota. The tag and digest are kept, so the same bytes are pulled. References
# that do not name Docker Hub are printed unchanged.
#
#   scripts/ci-image.sh postgres:18@sha256:...  -> mirror.gcr.io/library/postgres:18@sha256:...
#   scripts/ci-image.sh redocly/cli:2@sha256:... -> mirror.gcr.io/redocly/cli:2@sha256:...
set -eu
ref=${1:?usage: ci-image.sh IMAGE}
first=${ref%%/*}
case $ref in
*/*)
	case $first in
	*.* | *:* | localhost) printf '%s\n' "$ref" ;;
	*) printf 'mirror.gcr.io/%s\n' "$ref" ;;
	esac
	;;
*) printf 'mirror.gcr.io/library/%s\n' "$ref" ;;
esac

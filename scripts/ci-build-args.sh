#!/bin/sh
# SPDX-FileCopyrightText: 2026 Erik Axel Broberg
# SPDX-License-Identifier: AGPL-3.0-only
#
# Prints the docker build arguments that make the Dockerfile's Docker Hub base
# images (ARG GO_IMAGE, ARG NODE_IMAGE) pull through mirror.gcr.io. The
# versions and digests come from the Dockerfile, so Renovate keeps them current.
set -eu
dir=$(dirname "$0")
for name in GO_IMAGE NODE_IMAGE; do
	ref=$(sed -n "s/^ARG $name=//p" "$dir/../Dockerfile")
	printf -- '--build-arg %s=%s\n' "$name" "$("$dir/ci-image.sh" "$ref")"
done

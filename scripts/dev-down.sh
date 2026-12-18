#!/usr/bin/env bash
# Stops the local chain; VOLUMES=1 also deletes the node volumes.
. "$(dirname "$0")/lib.sh"
[ -f .local/compose.env ] || bash scripts/gen-keys.sh
if [ "${VOLUMES:-}" = 1 ]; then "${COMPOSE[@]}" down -v; else "${COMPOSE[@]}" down; fi

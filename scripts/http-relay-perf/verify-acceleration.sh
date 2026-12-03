#!/bin/sh
set -eu
fixture_dir=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
exec python3 "$fixture_dir/acceleration_matrix.py" "$@"

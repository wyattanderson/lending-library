#!/bin/sh
# Atlas calls this on the new migration before computing atlas.sum. sqlc's
# SQLite parser needs double-quoted identifiers and implicit nullability.
set -eu
sed -E 's/`([[:alnum:]_]+)`/"\1"/g; s/ (integer|text) NULL([, ]|$)/ \1\2/g' "$1" > "$1.tmp"
mv "$1.tmp" "$1"

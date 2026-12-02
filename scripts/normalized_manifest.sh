#!/bin/sh
set -eu

if [ "$#" -eq 0 ]; then
  echo "usage: $0 PATH..." >&2
  exit 2
fi

find "$@" -type f -exec sh -c '
  for file do
    tr -d "\r" < "$file" | cksum | awk -v file="$file" "{ print \$1, \$2, file }"
  done
' sh {} + | sort

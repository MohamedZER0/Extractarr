#!/bin/bash
# Run from the repository root against a fresh, disposable Compose sandbox.
set -euo pipefail
(
  cd sandbox
  set -C
  echo 'Extractarr synthetic test' > sample.txt
  for x in zip 7z tar gz bz2 xz; do 7zz a "sample-$x.$x" sample.txt; done
  for x in gz bz2 xz; do 7zz a "bundle-$x.tar.$x" sample-tar.tar; done
  7zz a -v60b game.7z sample.txt
  printf 'example\nexample\n' | 7zz a -p -mhe protected.7z sample.txt
  # libarchive test suite (BSD), fetched for testing only
  for x in test_read_format_rar5_compressed.rar test_rar_multivolume_single_file.part{1,2,3}.rar; do
    curl -fsSL "https://raw.githubusercontent.com/libarchive/libarchive/v3.8.1/libarchive/test/$x.uu" |
      python3 -c 'import sys,binascii;lines=sys.stdin.buffer.readlines();open(sys.argv[1],"xb").writelines(binascii.a2b_uu(l) for l in lines[1:-1])' "$x"
  done
  cp test_rar_multivolume_single_file.part1.rar legacy.rar
  cp test_rar_multivolume_single_file.part2.rar legacy.r00
  cp test_rar_multivolume_single_file.part3.rar legacy.r01
  chmod 644 sample* bundle* game.* protected.7z test_*.rar legacy.*
)
python3 tests/formats.py

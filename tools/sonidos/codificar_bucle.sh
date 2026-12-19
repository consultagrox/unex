#!/bin/sh
# Codifica bucles ya exactos (gen_arcade.py) para web/static/audio: mide la
# sonoridad, la lleva a -20 LUFS con una ganancia fija (sin compresion
# dinamica, para no cambiar el nivel en la union del bucle) y codifica MP3
# estereo 112 kbps (requiere ffmpeg).
#
#   tools/sonidos/codificar_bucle.sh <carpeta_wav> <salida>
set -eu
src=$1
out=$2
mkdir -p "$out"
for w in "$src"/*.wav; do
  n=$(basename "$w" .wav)
  i=$(ffmpeg -hide_banner -nostats -i "$w" -af ebur128 -f null - 2>&1 | awk '/I:/ {v=$2} END {print v}')
  g=$(awk -v i="$i" 'BEGIN {printf "%.2f", -20 - i}')
  ffmpeg -loglevel error -y -i "$w" -af "volume=${g}dB" -ar 44100 -ac 2 -c:a libmp3lame -b:a 112k "$out/$n.mp3"
  echo "$n: $i LUFS -> ganancia ${g} dB"
done

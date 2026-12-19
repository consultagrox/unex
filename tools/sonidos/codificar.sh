#!/bin/sh
# Codifica los audios de Avalancha para web/static/audio (requiere ffmpeg).
#
#   tools/sonidos/codificar.sh <carpeta_sfx_wav> <musica.wav> <nombre> [...] <salida>
#
# Efectos: MP3 mono 96 kbps a pico -3 dBFS (ya viene de sintetizar.py).
# Musica (LOOP, XF y START en segundos enteros): recorta LOOP segundos desde el segundo 4 (evita la entrada y el
# final con fundido del generador), funde los ultimos XF segundos sobre el
# comienzo para que el bucle no tenga corte, normaliza a -20 LUFS y codifica
# MP3 estereo 112 kbps.
set -eu
LOOP=${LOOP:-84}
XF=${XF:-3}
START=${START:-4}

sfx=$1; shift
out=$(eval echo "\${$#}")
mkdir -p "$out"
for w in "$sfx"/*.wav; do
  [ -e "$w" ] || continue # carpeta sin efectos: solo musica
  n=$(basename "$w" .wav)
  ffmpeg -loglevel error -y -i "$w" -ac 1 -ar 44100 -c:a libmp3lame -b:a 96k "$out/$n.mp3"
done

while [ $# -gt 1 ]; do
  src=$1; name=$2; shift 2
  end=$((START + LOOP))
  endxf=$((end + XF))
  bodys=$((START + XF))
  ffmpeg -loglevel error -y -i "$src" -filter_complex "
    [0:a]atrim=$START:$bodys,asetpts=PTS-STARTPTS,afade=t=in:d=$XF:curve=qsin[head];
    [0:a]atrim=$end:$endxf,asetpts=PTS-STARTPTS,afade=t=out:d=$XF:curve=qsin[tail];
    [head][tail]amix=inputs=2:normalize=0[xf];
    [0:a]atrim=$bodys:$end,asetpts=PTS-STARTPTS[body];
    [xf][body]concat=n=2:v=0:a=1,loudnorm=I=-20:TP=-2:LRA=11[o]" \
    -map "[o]" -ar 44100 -ac 2 -c:a libmp3lame -b:a 112k "$out/$name.mp3"
done
ls -l "$out"

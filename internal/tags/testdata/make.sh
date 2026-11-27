#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Diamond Bond
#
# Makes the test songs: a second of silence in each format ffmpeg writes, tagged, some with a cover.
# DSF, DSDIFF and APE, which ffmpeg can't write, are built byte by byte in the tests instead.
set -eu
cd "$(dirname "$0")"
F="ffmpeg -v error -y"
SRC="-f lavfi -t 1 -i anullsrc=r=44100:cl=stereo"
PCM="-f lavfi -t 1 -i anullsrc=r=8000:cl=mono" # uncompressed: small
META="-metadata title=Song -metadata artist=Artist -metadata album=Album -metadata album_artist=Band
  -metadata genre=Rock -metadata track=3/12 -metadata disc=2/2 -metadata date=2001-05-02"
$F -f lavfi -i color=c=red:s=8x8 -frames:v 1 cover.jpg
$F $SRC -i cover.jpg -map 0 -map 1 -c:a libmp3lame -q:a 4 -id3v2_version 3 $META -disposition:v attached_pic song-v23.mp3
$F $SRC -c:a libmp3lame -b:a 128k -write_xing 0 -id3v2_version 4 $META -metadata title='Ünïcode ½' song-v24-cbr.mp3
$F $SRC -i cover.jpg -map 0 -map 1 -c:a flac $META -disposition:v attached_pic song.flac
$F $SRC -c:a libvorbis $META song.ogg
$F $SRC -c:a libopus $META song.opus
$F $SRC -i cover.jpg -map 0 -map 1 -c:a aac -c:v copy $META -disposition:v attached_pic song.m4a
$F $SRC -c:a alac $META song-alac.m4a
$F $PCM -c:a pcm_s16le $META song.wav
$F $PCM -c:a pcm_s24be -write_id3v2 1 $META song.aiff
$F $SRC -c:a wavpack $META song.wv
$F $SRC -c:a wmav2 $META song.wma
rm cover.jpg

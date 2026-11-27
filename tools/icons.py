#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-only
# Copyright (C) 2026 Diamond Bond
"""Draws card/icon.png (52 px) and card/icon-40.png: a click wheel's ring with a play triangle in
its centre, in white on a flat coral rounded square. Each size is laid out on its own pixel grid,
drawn 8 times over and boxed down, so the ring's edges fall on whole pixels and only its curves are
smoothed.

    python3 tools/icons.py"""
import pathlib
from PIL import Image, ImageDraw

S = 8  # drawn this many times over, then boxed down
FILL = (242, 84, 45, 255)  # #F2542D
MARK = (255, 255, 255, 255)


def icon(size):
    im = Image.new('RGBA', (size * S, size * S), (0, 0, 0, 0))
    d = ImageDraw.Draw(im, 'RGBA')
    d.rounded_rectangle((0, 0, size * S - 1, size * S - 1), radius=round(size * 0.22) * S, fill=FILL)
    c = size * S // 2
    outer = round(size * 0.35) * S  # 18 px at 52, 14 at 40
    inner = round(size * 0.2) * S   # 10 px at 52, 8 at 40
    d.ellipse((c - outer, c - outer, c + outer - 1, c + outer - 1), fill=MARK)
    d.ellipse((c - inner, c - inner, c + inner - 1, c + inner - 1), fill=FILL)
    h = round(size * 0.19) * S  # the triangle's height; its width is 0.87 of it, nudged right to look centred
    w = h * 87 // 100
    left = c - w // 2 + w // 8
    d.polygon([(left, c - h // 2), (left, c + h // 2), (left + w, c)], fill=MARK)
    return im.resize((size, size), Image.Resampling.BOX)


card = pathlib.Path(__file__).resolve().parent.parent / 'card'
icon(52).save(card / 'icon.png', optimize=True)
icon(40).save(card / 'icon-40.png', optimize=True)

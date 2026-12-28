"""Draws the icon: a sheet of an input file with an arrow up. Needs the Python package Pillow.

    python packaging/icon.py        writes icon.png and packaging/icon.ico
    cd packaging && windres icon.rc -O coff -o ../icon_windows_amd64.syso        puts it in the Windows program
"""
from pathlib import Path

from PIL import Image, ImageDraw

HERE = Path(__file__).parent
S = 4  # drawn larger, for smooth edges
image = Image.new("RGBA", (512 * S, 512 * S))
draw = ImageDraw.Draw(image)


def scaled(*points):
    return [(x * S, y * S) for x, y in points]


draw.rounded_rectangle(scaled((16, 16), (496, 496)), 96 * S, "#1f6feb")
draw.polygon(scaled((136, 80), (304, 80), (376, 152), (376, 432), (136, 432)), "white")
draw.polygon(scaled((304, 80), (376, 152), (304, 152)), "#b6d2fb")
draw.polygon(scaled((256, 184), (336, 280), (284, 280), (284, 384), (228, 384), (228, 280), (176, 280)), "#1a7f4b")
image = image.resize((512, 512), Image.LANCZOS)
image.save(HERE.parent / "icon.png", optimize=True)
image.save(HERE / "icon.ico", sizes=[(n, n) for n in (16, 24, 32, 48, 64, 128, 256)])

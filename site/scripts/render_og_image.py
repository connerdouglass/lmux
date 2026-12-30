#!/usr/bin/env python3
"""Render docs/public/og-image.png from scripts/snippets/hero.conf."""

from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parents[2]
SNIPPET = (Path(__file__).resolve().parent / "snippets" / "hero.conf").read_text().strip()
OUT = ROOT / "docs" / "public" / "og-image.png"

W, H = 1200, 630
img = Image.new("RGB", (W, H), "#0c4a4e")
draw = ImageDraw.Draw(img)

font_dir = "/usr/share/fonts/truetype/dejavu"
title = ImageFont.truetype(f"{font_dir}/DejaVuSans-Bold.ttf", 52)
sub = ImageFont.truetype(f"{font_dir}/DejaVuSans.ttf", 26)
code = ImageFont.truetype(f"{font_dir}/DejaVuSansMono.ttf", 17)
note = ImageFont.truetype(f"{font_dir}/DejaVuSans.ttf", 18)

draw.rounded_rectangle((480, 72, 1160, 558), radius=16, fill="#0f172a", outline="#2dd4bf", width=2)

draw.text((56, 78), "lmux", fill="#2dd4bf", font=title)
draw.text((56, 148), "A programmable LLM gateway", fill="#ecfeff", font=sub)
draw.text((56, 182), "for local and cloud inference", fill="#ecfeff", font=sub)
draw.text((56, 236), "Snippet passes lmux validate", fill="#99f6e4", font=note)

y = 108
for line in SNIPPET.splitlines():
    color = "#e2e8f0"
    if line.strip().startswith("upstream"):
        color = "#7dd3fc"
    elif "public model" in line:
        color = "#a5f3fc"
    elif "priority" in line or "healthy" in line:
        color = "#fde68a"
    elif "baseurl" in line or "apikey" in line:
        color = "#c4b5fd"
    elif "env." in line:
        color = "#bbf7d0"
    elif '"' in line:
        color = "#fda4af"
    draw.text((508, y), line, fill=color, font=code)
    y += 26

OUT.parent.mkdir(parents=True, exist_ok=True)
img.save(OUT)
print(f"render_og_image: wrote {OUT}")
#!/usr/bin/env python3
"""Render docs/public/og-image.png from scripts/snippets/hero.conf (manual use only)."""

from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parents[2]
SNIPPET = (Path(__file__).resolve().parent / "snippets" / "hero.conf").read_text().strip()
OUT = ROOT / "docs" / "public" / "og-image.png"

W, H = 1200, 630
PAD = 56
CARD_X = 472
CARD_Y = 80
CARD_W = W - CARD_X - PAD
CARD_H = H - CARD_Y - PAD

img = Image.new("RGB", (W, H), "#0c4a4e")
draw = ImageDraw.Draw(img)

font_dir = "/usr/share/fonts/truetype/dejavu"
title_font = ImageFont.truetype(f"{font_dir}/DejaVuSans-Bold.ttf", 52)
sub_font = ImageFont.truetype(f"{font_dir}/DejaVuSans.ttf", 26)
tag_font = ImageFont.truetype(f"{font_dir}/DejaVuSans.ttf", 20)
code_font = ImageFont.truetype(f"{font_dir}/DejaVuSansMono.ttf", 16)

lines = SNIPPET.splitlines()
line_h = 24
card_inner_top = CARD_Y + 28
card_inner_h = 28 + len(lines) * line_h + 20
card_h = min(max(card_inner_h, 320), CARD_H)
draw.rounded_rectangle(
    (CARD_X, CARD_Y, CARD_X + CARD_W, CARD_Y + card_h),
    radius=16,
    fill="#0f172a",
    outline="#2dd4bf",
    width=2,
)

title = "lmux"
sub_a = "A programmable LLM gateway"
sub_b = "for local and cloud inference"
tag_lines = [
    "Declarative routing across Ollama,",
    "homelab GPUs, and cloud APIs",
]

# Vertically center the left text block against the code card.
text_heights = [58, 36, 36, 28, 28]
text_block_h = sum(text_heights)
text_top = CARD_Y + max(0, (card_h - text_block_h) // 2)

y = text_top
draw.text((PAD, y), title, fill="#2dd4bf", font=title_font)
y += 58
draw.text((PAD, y), sub_a, fill="#ecfeff", font=sub_font)
y += 36
draw.text((PAD, y), sub_b, fill="#ecfeff", font=sub_font)
y += 44
for line in tag_lines:
    draw.text((PAD, y), line, fill="#99f6e4", font=tag_font)
    y += 28

y = card_inner_top
for line in lines:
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
    draw.text((CARD_X + 24, y), line, fill=color, font=code_font)
    y += line_h

OUT.parent.mkdir(parents=True, exist_ok=True)
img.save(OUT)
print(f"render_og_image: wrote {OUT}")
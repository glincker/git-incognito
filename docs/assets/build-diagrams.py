#!/usr/bin/env python3
"""Build light and dark SVGs from the sources in src/. Run: python3 docs/assets/build-diagrams.py"""
import pathlib
import re

HERE = pathlib.Path(__file__).parent

# Source colors are the original dark palette. Each map recolors them for one page tone.
DARK = {
    "#0b1220": "#161b22", "#111827": "#161b22", "#1f2937": "#21262d",
    "#475569": "#30363d", "#64748b": "#6e7681", "#94a3b8": "#8b949e",
    "#cbd5e1": "#c9d1d9", "#e2e8f0": "#e6edf3", "#f1f5f9": "#e6edf3",
    "#f8fafc": "#f0f6fc", "#60a5fa": "#58a6ff", "#3b82f6": "#388bfd",
    "#4ade80": "#3fb950", "#22c55e": "#3fb950", "#ef4444": "#f85149",
}
LIGHT = {
    "#0b1220": "#f6f8fa", "#111827": "#f6f8fa", "#1f2937": "#eaeef2",
    "#0d1526": "#f6f8fa", "#475569": "#d0d7de", "#64748b": "#6e7781",
    "#94a3b8": "#57606a", "#cbd5e1": "#424a53", "#e2e8f0": "#1f2328",
    "#f1f5f9": "#1f2328", "#f8fafc": "#1f2328", "#60a5fa": "#0969da",
    "#3b82f6": "#0969da", "#1d4ed8": "#ddf4ff", "#15803d": "#dafbe1",
    "#0f1d3a": "#f0f7ff", "#0c2018": "#f1fbf4", "#4ade80": "#1a7f37",
    "#22c55e": "#1a7f37", "#ef4444": "#cf222e", "#7f1d1d": "#ffebe9",
    "#450a0a": "#ffebe9", "#fbbf24": "#9a6700", "#a78bfa": "#8250df",
    "#86efac": "#1a7f37", "#14532d": "#dafbe1", "#052e16": "#ffffff",
    "#1e1b4b": "#eeeaff",
}
PAGE = {"dark": "#0d1117", "light": "#ffffff"}
HEX = re.compile(r"#[0-9a-fA-F]{3,6}\b")


def recolor(text, table):
    return HEX.sub(lambda m: table.get(m.group(0).lower(), m.group(0)), text)


def build(src, mode):
    text = recolor(src.read_text(), DARK if mode == "dark" else LIGHT)
    text = re.sub(r"(<svg\b[^>]*>)", rf'\1\n  <rect width="100%" height="100%" fill="{PAGE[mode]}"/>', text, count=1)
    return text


for src in sorted((HERE / "src").glob("*.svg")):
    for mode in ("light", "dark"):
        (HERE / f"{src.stem}-{mode}.svg").write_text(build(src, mode))

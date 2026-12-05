#!/usr/bin/env python3
"""Draws the .Xboot progress snail: a sprite sheet of one straining cycle (24 frames).

The snail pushes forward with effort: head and neck lean in and out, the shell
rocks, sweat drops fly off, and a wave runs along its foot from front to back.
Usage: mksnail.py <out.png> [preview.png]
"""
import math, sys
from PIL import Image, ImageDraw

FW, FH = 320, 240          # frame size (px)
SS = 3                     # supersampling
NF, COLS = 24, 8
BASE = 214                 # y of the sole

BODY = (255, 190, 72)
BELLY = (255, 214, 122)
SOLE = (238, 150, 52)
SHELL = (232, 54, 143)
SHELL_L = (247, 118, 180)
SHELL_D = (176, 28, 106)
INK = (34, 28, 46)
SWEAT = (116, 200, 255)


def bez(p0, p1, p2, p3, n=24):
    out = []
    for i in range(n + 1):
        t = i / n
        a = (1 - t) ** 3; b = 3 * (1 - t) ** 2 * t; c = 3 * (1 - t) * t * t; d = t ** 3
        out.append((a * p0[0] + b * p1[0] + c * p2[0] + d * p3[0], a * p0[1] + b * p1[1] + c * p2[1] + d * p3[1]))
    return out


def ease(t):
    return t * t * (3 - 2 * t)


def effort(u):
    """0..1: slow, tense push forward, quick release"""
    if u < 0.62:
        return ease(u / 0.62)
    return 1 - ease((u - 0.62) / 0.38)


def rot(pts, ang, cx, cy):
    c, s = math.cos(ang), math.sin(ang)
    return [(cx + (x - cx) * c - (y - cy) * s, cy + (x - cx) * s + (y - cy) * c) for x, y in pts]


def frame(k):
    u = k / NF
    e = effort(u)
    W, H = FW * SS, FH * SS
    im = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    P = lambda pts: [(x * SS, y * SS) for x, y in pts]

    def poly(pts, fill):
        d.polygon(P(pts), fill=fill)

    def disc(cx, cy, r, fill, outline=None, w=0):
        d.ellipse([(cx - r) * SS, (cy - r) * SS, (cx + r) * SS, (cy + r) * SS], fill=fill, outline=outline, width=int(w * SS))

    def line(pts, fill, w):
        d.line(P(pts), fill=fill, width=int(w * SS), joint="curve")
        for x, y in (pts[0], pts[-1]):
            disc(x, y, w / 2, fill)

    # ---- foot / body: pointed tail, flat sole, rounded toe
    hx_lean = 12 * e
    top = bez((22, BASE - 1), (50, BASE - 20), (90, BASE - 38), (140, BASE - 42), 20)
    top += bez((140, BASE - 42), (190, BASE - 46), (212 + 0.4 * hx_lean, BASE - 40), (226 + hx_lean * 0.6, BASE - 38), 16)[1:]
    toe = bez((226 + hx_lean * 0.6, BASE - 38), (250 + hx_lean * 0.5, BASE - 34), (258 + hx_lean * 0.4, BASE - 6), (240 + hx_lean * 0.3, BASE), 14)[1:]
    body = top + toe + [(22, BASE)]
    poly(body, BODY)
    belly = bez((60, BASE - 14), (120, BASE - 24), (190, BASE - 24), (238 + hx_lean * 0.3, BASE - 12), 18)
    belly += [(238 + hx_lean * 0.3, BASE - 2), (60, BASE - 2)]
    poly(belly, BELLY)
    # sole with a wave running from the front to the back (loops once per cycle)
    lam = 34.0
    for i in range(-2, 10):
        x0 = 28 + i * lam - u * lam
        seg = [(x0 + 4, BASE - 8), (x0 + lam * 0.5 + 4, BASE - 8), (x0 + lam * 0.5 - 4, BASE + 0.5), (x0 - 4, BASE + 0.5)]
        seg = [(min(max(x, 24), 246 + hx_lean * 0.3), y) for x, y in seg]
        poly(seg, SOLE)
    # ---- shell: pointed, not round; rocks with the effort
    ang = math.radians(-4 + 8 * e)
    cx, cy = 122, BASE - 40
    outline = bez((-6, 0), (-22, -52), (4, -104), (48, -112), 24)
    outline += bez((48, -112), (92, -118), (112, -70), (96, -30), 20)[1:]
    outline += bez((96, -30), (86, -6), (40, 4), (-6, 0), 20)[1:]
    sh = rot([(cx + x, cy + y) for x, y in outline], ang, cx + 46, cy)
    poly(sh, SHELL_D)
    inner = [(cx + 46 + (x - 46) * 0.93, cy + (y + 4) * 0.93 + 3) for x, y in outline]
    poly(rot(inner, ang, cx + 46, cy), SHELL)
    for sc, w in ((0.74, 6), (0.5, 5.5), (0.26, 5)):
        ln = [(cx + 46 + (x - 46) * sc, cy + (y + 50) * sc - 50) for x, y in outline]
        ln = ln[4:-4]
        line(rot(ln, ang, cx + 46, cy), SHELL_L, w)
    shine = bez((14, -64), (18, -88), (36, -100), (56, -104), 10)
    line(rot([(cx + x, cy + y) for x, y in shine], ang, cx + 46, cy), (255, 220, 240), 5)

    # ---- neck + head: stretches and leans forward while pushing
    nx0, ny0 = 218, BASE - 36
    hx = 252 + hx_lean * 1.5
    hy = BASE - 92 + 5 * e
    neck = bez((nx0 - 14, ny0 + 8), (nx0 + 12, ny0 - 20), (hx - 26, hy + 24), (hx - 4, hy + 8), 20)
    d.line(P(neck), fill=BODY, width=int(30 * SS), joint="curve")
    for x, y in (neck[0], neck[-1]):
        disc(x, y, 15, BODY)
    disc(hx, hy, 25, BODY)
    disc(hx + 6, hy + 8, 17, BELLY)
    disc(hx - 8, hy + 8, 6, (255, 150, 120))
    for ex, ey, off in ((hx - 4, hy - 20, -2), (hx + 17, hy - 22, 3)):
        stalk = bez((ex, ey + 6), (ex + 2, ey - 8), (ex + off + 4, ey - 18), (ex + off + 8, ey - 28), 10)
        d.line(P(stalk), fill=BODY, width=int(8 * SS), joint="curve")
        ecx, ecy = ex + off + 8, ey - 34
        disc(ecx, ecy, 15, (255, 255, 255), INK, 2)
        disc(ecx + 5, ecy + 2 + e * 1.5, 7, INK)
        disc(ecx + 8, ecy - 1, 2.4, (255, 255, 255))
        bx0, bx1 = ecx - 15, ecx + 15
        if off < 0:
            line([(bx0, ecy - 22 + 2 * e), (bx1 + 1, ecy - 14 + 4 * e)], INK, 4.5)
        else:
            line([(bx0 - 1, ecy - 14 + 4 * e), (bx1, ecy - 22 + 2 * e)], INK, 4.5)
    mx, my = hx + 14, hy + 12
    mw, mh = 20, 8 + 2 * e
    d.rounded_rectangle([(mx - mw / 2) * SS, (my - mh / 2) * SS, (mx + mw / 2) * SS, (my + mh / 2) * SS], radius=3 * SS, fill=(255, 255, 255), outline=INK, width=2 * SS)
    for t in (-0.2, 0.2):
        d.line(P([(mx + t * mw, my - mh / 2), (mx + t * mw, my + mh / 2)]), fill=INK, width=int(1.3 * SS))
    d.line(P([(mx - mw / 2, my), (mx + mw / 2, my)]), fill=INK, width=int(1.3 * SS))

    # ---- sweat drops, flung up and back; they fall and fade
    for off in (0.0, 0.34, 0.67):
        p = (u * 1.0 + off) % 1.0
        if e < 0.15 and p < 0.1:
            continue
        sx0, sy0 = hx - 22, hy - 28
        vx, vy, g = -70 - 30 * off, -75 + 20 * off, 190
        x = sx0 + vx * p
        y = sy0 + vy * p + 0.5 * g * p * p
        alpha = int(255 * (1 - ease(max(0, (p - 0.55) / 0.45))))
        sz = 7.5 - 2 * p
        drop = Image.new("RGBA", (W, H), (0, 0, 0, 0))
        dd = ImageDraw.Draw(drop)
        pts = [(x, y - sz * 1.7), (x + sz * 0.9, y - sz * 0.2), (x, y + sz), (x - sz * 0.9, y - sz * 0.2)]
        dd.polygon([(a * SS, b * SS) for a, b in pts], fill=SWEAT + (alpha,))
        dd.ellipse([(x - sz) * SS, (y - sz * 0.55) * SS, (x + sz) * SS, (y + sz * 1.05) * SS], fill=SWEAT + (alpha,))
        dd.ellipse([(x - sz * 0.45) * SS, (y - sz * 0.2) * SS, (x - sz * 0.05) * SS, (y + sz * 0.3) * SS], fill=(255, 255, 255, int(alpha * 0.85)))
        im.alpha_composite(drop)
    return im.resize((FW, FH), Image.LANCZOS)


if __name__ == "__main__":
    out = sys.argv[1]
    rows = (NF + COLS - 1) // COLS
    sheet = Image.new("RGBA", (FW * COLS, FH * rows), (0, 0, 0, 0))
    frames = [frame(k) for k in range(NF)]
    for k, f in enumerate(frames):
        sheet.paste(f, ((k % COLS) * FW, (k // COLS) * FH))
    sheet.save(out, optimize=True)
    if len(sys.argv) > 2:
        pv = Image.new("RGBA", (FW * 4, FH * 2), (246, 246, 250, 255))
        for i, k in enumerate((0, 4, 8, 13, 16, 20, 2, 10)):
            pv.alpha_composite(frames[k], ((i % 4) * FW, (i // 4) * FH))
        pv.convert("RGB").save(sys.argv[2])

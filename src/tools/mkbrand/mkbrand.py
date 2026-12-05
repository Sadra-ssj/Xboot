#!/usr/bin/env python3
"""Renders the .Xboot brand assets: logo_light.png, logo_dark.png, icon_master.png.

Logo : black dot, deep-pink X (Roboto Bold glyph), and a "boot" that is half the
       height of the X: b-bowl + o + o as interlocked gold / silver / bronze rings,
       gold b-stem and t.
Icon : ".X" on a light tile, one stroke of the X is an arrow.
"""
import math, sys, os
import numpy as np
from PIL import Image, ImageDraw, ImageFont, ImageFilter

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = sys.argv[1] if len(sys.argv) > 1 else os.path.join(HERE, "..", "..")
FONT = os.path.join(HERE, "..", "..", "fonts", "Roboto-Bold.ttf")

PINK = np.array([232, 54, 143], float)       # X colour (from the reference image)
GOLD = np.array([246, 180, 22], float)
SILVER = np.array([140, 160, 196], float)
BRONZE = np.array([218, 104, 42], float)

L = np.array([-0.5, -0.7, 0.55]); L /= np.linalg.norm(L)
Hh = L + np.array([0, 0, 1.0]); Hh /= np.linalg.norm(Hh)


def shade(base, nx, ny):
    nz = np.sqrt(np.clip(1 - nx * nx - ny * ny, 0, 1))
    diff = np.clip(nx * L[0] + ny * L[1] + nz * L[2], 0, None)
    spec = np.clip(nx * Hh[0] + ny * Hh[1] + nz * Hh[2], 0, None) ** 36
    k = 0.46 + 0.74 * diff + 0.09 * np.cos(3.6 * ny + 0.8)
    return np.clip(base[None, None, :] * k[..., None] + (spec * 0.6 * 255)[..., None], 0, 255)


def cov(d, aa):
    return np.clip(0.5 - d / aa, 0, 1)


def capsule(X, Y, ax, ay, bx, by, hw):
    dx, dy = bx - ax, by - ay
    t = np.clip(((X - ax) * dx + (Y - ay) * dy) / (dx * dx + dy * dy), 0, 1)
    ox, oy = X - (ax + t * dx), Y - (ay + t * dy)
    l = np.hypot(ox, oy)
    nx, ny = ox / hw, oy / hw
    m = np.maximum(np.hypot(nx, ny), 1)
    return l - hw, nx / m, ny / m


def ring(X, Y, cx, cy, ro, ri):
    ox, oy = X - cx, Y - cy
    l = np.hypot(ox, oy) + 1e-9
    mid, hw = (ro + ri) / 2, (ro - ri) / 2
    u = np.clip((l - mid) / hw, -1, 1)
    return np.abs(l - mid) - hw, ox / l * u, oy / l * u


def over(acc, a, rgb):
    for i in range(3):
        acc[..., i] = rgb[..., i] * a + acc[..., i] * (1 - a)
    acc[..., 3] = a + acc[..., 3] * (1 - a)


def glyph_mask(ch, cap_px):
    """Roboto Bold glyph, scaled so that its height is cap_px; returns (mask float, offset)"""
    f = ImageFont.truetype(FONT, 1000)
    x0, y0, x1, y1 = f.getbbox(ch)
    sc = cap_px / (y1 - y0)
    f = ImageFont.truetype(FONT, int(round(1000 * sc)))
    x0, y0, x1, y1 = f.getbbox(ch)
    im = Image.new("L", (x1 - x0 + 4, y1 - y0 + 4), 0)
    ImageDraw.Draw(im).text((-x0 + 2, -y0 + 2), ch, font=f, fill=255)
    return np.asarray(im, float) / 255


def logo(path, dot_rgb, SS=4, PX=2.4):
    """The X is the icon's X (one stroke is a USB arrow); "boot" is half as high as the X: a gold b whose bowl is
    a flat ball, a silver and a bronze ball, each with a dot in its middle, and a flat gold t."""
    S = SS * PX                                # pixels per logo unit (the X is 100 units high)
    U_W, U_H = 276.0, 110.0
    W, H = int(U_W * S), int(U_H * S)
    kx = 100.0 / 69.5                          # icon units -> logo units
    u = S * kx
    lx0 = 6.0                                  # left of the dot
    parts = xparts(W, H, u, lx0 * S - 9.0 * u, 4.0 * S - 21.0 * u, small=False)
    base_y = 104.0
    x_right = lx0 + (84.0 - 9.0) * kx          # right foot of the X
    def L(m):
        return np.asarray(m, float) / 255
    acc = np.zeros((H, W, 4))
    def paint(mask, rgb):
        over(acc, mask, np.broadcast_to(np.array(rgb, float), (H, W, 3)))
    paint(L(parts["back_m"]), PINK)
    paint(L(parts["front"]), PINK)
    paint(L(parts["dot"]), PINK)                 # the dot is pink too (dot_rgb is kept for compatibility)

    def mk():
        im = Image.new("L", (W, H), 0)
        return im, ImageDraw.Draw(im)
    def disc(cx, cy, r):
        im, d = mk()
        d.ellipse([(cx - r) * S, (cy - r) * S, (cx + r) * S, (cy + r) * S], fill=255)
        return im
    def rrect(x0, y0, x1, y1, r):
        im, d = mk()
        d.rounded_rectangle([x0 * S, y0 * S, x1 * S, y1 * S], radius=r * S, fill=255)
        return im
    def lmax(*ms):
        return Image.fromarray(np.maximum.reduce([np.asarray(m) for m in ms]))
    D = 40.0
    R = D / 2
    stem_w = 9.4
    bx = x_right + 3.0
    cy = base_y - R
    stem = rrect(bx, base_y - 50.0, bx + stem_w, base_y, 3.2)
    cx1 = bx + stem_w + R - 3.0
    step = D * 0.84
    centres = [cx1, cx1 + step, cx1 + 2 * step]
    cols = [GOLD, SILVER, BRONZE]
    darks = [np.array([150, 98, 8.0]), np.array([84, 98, 128.0]), np.array([120, 52, 14.0])]
    balls = [disc(cx, cy, R) for cx in centres]
    # gold b: stem and ball in one piece
    b_mask = lmax(stem, balls[0])
    layers = [(L(b_mask), cols[0]), (L(balls[1]), cols[1]), (L(balls[2]), cols[2])]
    # thin transparent gap where a ball lies over its neighbour
    gaps = [np.asarray(parts["grow"](balls[i], 1.1 * S / u)) / 255.0 for i in range(3)]
    cov = [layers[0][0] * (1 - gaps[1]), layers[1][0] * (1 - gaps[2]), layers[2][0]]
    for i in range(3):
        paint(cov[i], cols[i])
    for i in range(3):
        dm = L(disc(centres[i], cy, R * 0.27)) * (cov[i] > 0.5)
        paint(dm, darks[i])
    # t: flat and low, crossbar and a curled foot
    tx = centres[2] + R + 5.0
    tw = 9.4
    top = base_y - 45.0
    # one stroke: down the stem, round the bend, out to a rounded tip
    t_im = Image.new("L", (W, H), 0)
    td = ImageDraw.Draw(t_im)
    xm = tx + tw / 2
    ra = 11.0
    ybase = base_y - tw / 2
    tpath = [(xm, top + 1.0), (xm, ybase - ra)]
    for i in range(1, 19):
        ang = math.radians(180 - i * 5)
        tpath.append((xm + ra + ra * math.cos(ang), ybase - ra + ra * math.sin(math.radians(i * 5))))
    tpath.append((xm + ra + 7.0, ybase))
    pp = [(x * S, y * S) for x, y in tpath]
    td.line(pp, fill=255, width=int(tw * S), joint="curve")
    for (x, y) in (pp[0], pp[-1]):
        td.ellipse([x - tw * S / 2, y - tw * S / 2, x + tw * S / 2, y + tw * S / 2], fill=255)
    cross = rrect(tx - 8.0, top + 9.0, tx + tw + 9.5, top + 18.0, 3.6)
    t_mask = lmax(t_im, cross)
    paint(L(t_mask), GOLD)

    ow, oh = int(U_W * PX), int(U_H * PX)
    pm = acc[:oh * SS, :ow * SS].reshape(oh, SS, ow, SS, 4).mean(axis=(1, 3))
    a = pm[..., 3]
    rgb = np.where(a[..., None] > 1e-6, pm[..., :3] / np.maximum(a[..., None], 1e-6), 0)
    out = np.dstack([np.clip(rgb, 0, 255), a * 255]).astype(np.uint8)
    im = Image.fromarray(out, "RGBA")
    bb = im.getbbox()
    im = im.crop((max(bb[0] - 4, 0), max(bb[1] - 4, 0), min(bb[2] + 4, im.width), min(bb[3] + 4, im.height)))
    im.save(path)
    return im


def xparts(W, H, u, ox, oy, small=False, wb_k=1.0):
    """The X of the brand, as masks on a W x H pixel canvas. Geometry is in icon units (1 unit = u px, origin
    (ox, oy) px): a "\\" stroke and a "/" stroke that is a shaft ending in a small USB stick. The stick is exactly as
    wide as the shaft and sits on the same centre line, so the edges run on in one straight line."""
    def poly(pts):
        im = Image.new("L", (W, H), 0)
        ImageDraw.Draw(im).polygon([(ox + x * u, oy + y * u) for x, y in pts], fill=255)
        return im
    def disc(cx, cy, r):
        im = Image.new("L", (W, H), 0)
        ImageDraw.Draw(im).ellipse([ox + (cx - r) * u, oy + (cy - r) * u, ox + (cx + r) * u, oy + (cy + r) * u], fill=255)
        return im
    def grow(m, r):
        k = int(r * u) // 2 * 2 + 1
        return m.filter(ImageFilter.MaxFilter(max(k, 1)))
    def comb(*ms):
        return Image.fromarray(np.maximum.reduce([np.asarray(m) for m in ms]))
    Wg, Hg = 60.0, 69.5
    wh = Wg * 168 / 613                      # horizontal stroke width of Roboto Bold's X
    x0, y0 = 24.0, 21.0
    x1, y1 = x0 + Wg, y0 + Hg
    dot = disc(x0 - 1.0 - 7.0, y1 - 7.0, 7.0)
    back = poly([(x0, y0), (x0 + wh, y0), (x1, y1), (x1 - wh, y1)])
    P0 = np.array([x0 + wh / 2, y1])
    d = np.array([(x1 - wh / 2) - P0[0], y0 - P0[1]]); d /= np.linalg.norm(d)
    n = np.array([-d[1], d[0]])
    t = wh * abs(d[1])                       # thickness of the stroke, measured across it
    Lu = 25.0
    gap_len = 3.6 if small else 1.5
    T = P0 + d * ((P0[1] - (y0 + 3.0)) / -d[1])      # tip of the stick: level with the top of the X
    wb = t * wb_k                                     # body: exactly the width of the shaft
    wc = t * 0.62
    con_len = 8.2
    # the stick is built along the centre line: (s along d, q across) -> point
    def at(s, q):
        return T - d * (Lu - s) + n * q
    sBot, sTop = 0.0, Lu - con_len
    stick = poly([at(sTop - 0.6, -wc / 2), at(sTop - 0.6, wc / 2), at(Lu, wc / 2), at(Lu, -wc / 2)])
    r = 3.4
    hw = wb / 2
    pts = []
    for (cs, cq, a0) in ((sTop - r, hw - r, 0), (sBot + r, hw - r, 90), (sBot + r, -hw + r, 180), (sTop - r, -hw + r, 270)):
        for i in range(10):
            a = math.radians(a0 + i * 10)
            pts.append(at(cs + r * math.cos(a), cq + r * math.sin(a)))
    body = poly(pts)
    head = comb(stick, body)
    hd = np.asarray(head).copy()
    for sx in (-1, 1):                                # the two contacts, cut out of the connector
        c0 = at(Lu - 6.4, sx * wc * 0.24); c1 = at(Lu - 2.2, sx * wc * 0.24)
        cut = poly([tuple(c0 + n * 1.15), tuple(c0 - n * 1.15), tuple(c1 - n * 1.15), tuple(c1 + n * 1.15)])
        hd = np.where(np.asarray(cut) > 0, 0, hd)
    head = Image.fromarray(hd.astype(np.uint8))
    Q = T - d * (Lu + gap_len)
    shaft = poly([(x0, y1), (x0 + wh, y1), tuple(Q + n * t / 2), tuple(Q - n * t / 2)])
    front = comb(shaft, head)
    gap = grow(front, 4.6 if small else 2.6)
    back_m = Image.fromarray((np.asarray(back).astype(float) * (1 - np.asarray(gap).astype(float) / 255)).astype(np.uint8))
    return dict(back=back, back_m=back_m, front=front, dot=dot, grow=grow, comb=comb, box=(x0 - 9, y0, x1, y1))


def icon(path, N=512, SS=4, small=False):
    """.X on one baseline, no tile (transparent), one stroke of the X is an arrow."""
    S = N * SS
    u = S / 100.0
    parts = xparts(S, S, u, 0, 0, small)
    back, back_m, front, dot, grow, comb = (parts[k] for k in ("back", "back_m", "front", "dot", "grow", "comb"))
    canvas = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    def paint(mask, rgb):
        canvas.paste(Image.new("RGBA", (S, S), tuple(int(v) for v in rgb) + (255,)), (0, 0), mask)
    # flat and borderless: one solid pink, nothing white around it, the USB contacts are real holes
    pink = (232, 54, 143)
    paint(dot, pink)
    paint(back_m, pink)
    paint(front, pink)
    bb = canvas.getbbox()
    art = canvas.crop(bb)
    f = 0.97 * S / max(art.width, art.height)
    art = art.resize((int(art.width * f), int(art.height * f)), Image.LANCZOS)
    full = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    full.paste(art, ((S - art.width) // 2, (S - art.height) // 2))
    full.resize((N, N), Image.LANCZOS).save(path)


if __name__ == "__main__":
    os.makedirs(OUT, exist_ok=True)
    logo(os.path.join(OUT, "logo_light.png"), np.array([22, 22, 26.0]))
    logo(os.path.join(OUT, "logo_dark.png"), np.array([240, 240, 246.0]))
    icon(os.path.join(OUT, "icon_master.png"))
    icon(os.path.join(OUT, "icon_small.png"), small=True)

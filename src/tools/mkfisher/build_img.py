#!/usr/bin/env python3
"""Ice-wall sprite sheet using the user's own character illustration (cut out and animated).
Usage: build_img.py <character.png> <outdir> [--preview]"""
import json, math, sys, os
import numpy as np
from PIL import Image
from scipy import ndimage as ndi
from rig import *
import wall as Wl

PPU, SS = 1.7, 3
X0, Y0, WU, HU = -80, -125, 200, 141
FW, FH = int(round(WU * PPU)), int(round(HU * PPU))
HOME = -20.0
CH_U = 72.0                  # character height in world units (hat to shoe sole)
SRC_TOP, SRC_BOT = 135, 957  # in source pixels
PIV = (322, 955)             # feet centre in the source (pivot)
SRC_TIP = (226, 640)         # where the stream leaves the trousers
UPP = CH_U / (SRC_BOT - SRC_TOP)       # units per source pixel
K2 = UPP * PPU * 2                      # source px -> 2x frame px


def cutout(path):
    im = Image.open(path).convert("RGBA")
    a = np.array(im).astype(np.float32)
    rgb = a[..., :3]
    near_white = (rgb.min(-1) >= 241)
    grey = (rgb.max(-1) - rgb.min(-1) <= 14) & (rgb.min(-1) >= 168)
    h, w = near_white.shape
    cand = near_white.copy()
    cand[900:] |= grey[900:]                     # the floor shadow
    lab, n = ndi.label(cand)
    border = set(np.unique(np.concatenate([lab[0], lab[-1], lab[:, 0], lab[:, -1]]))) - {0}
    bg = np.isin(lab, list(border))
    bg[505:625, 486:] = True                     # stray grey mark at the right edge
    fg = ndi.binary_fill_holes(~bg)
    fg = ndi.binary_opening(fg, iterations=1)
    fg = ndi.binary_erosion(fg, iterations=1)
    alpha = ndi.gaussian_filter(fg.astype(np.float32), 0.9)
    out = rgb.copy()
    # replace background colours inside the edge band with the nearest foreground colour (no white halo)
    idx = ndi.distance_transform_edt(~fg, return_distances=False, return_indices=True)
    out = out[idx[0], idx[1]]
    res = np.dstack([out, alpha * 255]).clip(0, 255).astype(np.uint8)
    return Image.fromarray(res, "RGBA")


SRC = None


def sprite2x():
    s = SRC.resize((int(SRC.width * K2), int(SRC.height * K2)), Image.LANCZOS)
    return s


def place(spr, X, dy=0.0, rot=0.0, sx=1.0, sy=1.0, flip=False, dx=0.0):
    """Returns (RGBA frame layer at FW x FH, tip in frame px). rot in degrees, + = tips forward (to the left)."""
    pw = (PIV[0] * K2, PIV[1] * K2)
    px = ((X + dx) - X0) * PPU * 2
    py = (Wl.TOP + dy - Y0) * PPU * 2
    th = math.radians(rot)
    fx = -1.0 if flip else 1.0
    # forward map: p_dst = piv_dst + R * S * (p - piv_src)
    c, s = math.cos(th), math.sin(th)
    def fwd(x, y):
        u, v = (x - pw[0]) * sx * fx, (y - pw[1]) * sy
        return px + c * u + s * v, py - s * u + c * v    # rot>0 turns the head to the left (CCW on screen)
    # inverse for the transform
    det = (c * sx * fx) * (c * sy) - (s * sy) * (-s * sx * fx)
    def inv(X_, Y_):
        a, b = X_ - px, Y_ - py
        # solve [c s; -s c] [u v]^T = [a b]^T  -> u = c a - s b, v = s a + c b
        u, v = c * a - s * b, s * a + c * b
        return pw[0] + u / (sx * fx), pw[1] + v / sy
    x0, y0 = inv(0, 0)
    x1, y1 = inv(1, 0)
    x2, y2 = inv(0, 1)
    coeffs = (x1 - x0, x2 - x0, x0, y1 - y0, y2 - y0, y0)
    arr = np.array(spr).astype(np.float32)
    arr[..., :3] *= arr[..., 3:4] / 255.0
    pm = Image.fromarray(arr.clip(0, 255).astype(np.uint8), "RGBA")
    d = pm.transform((FW * 2, FH * 2), Image.AFFINE, coeffs, Image.BICUBIC)
    a = np.array(d).astype(np.float32)
    al = a[..., 3:4]
    a[..., :3] = np.where(al > 0, a[..., :3] * 255.0 / np.maximum(al, 1), 0)
    d = Image.fromarray(a.clip(0, 255).astype(np.uint8), "RGBA").resize((FW, FH), Image.LANCZOS)
    tip = fwd(SRC_TIP[0] * K2, SRC_TIP[1] * K2)
    return d, (tip[0] / 2, tip[1] / 2)


def render(spr, **kw):
    c = Canvas(WU, HU, X0, Y0, PPU, SS)
    Wl.wall(c)
    Wl.mist(c)
    bg = c.result()
    ch, tip = place(spr, **kw)
    bg.alpha_composite(ch)
    return bg, tip


def hop(t, f, h):
    return -h * abs(math.sin(t * f))


def intro(spr):
    out = []
    for k in range(42):
        t = k / 12.0
        lm = lu = 0.0
        kw = dict(X=HOME)
        if t < 1.5:
            u = sstep(t / 1.5) ** 0.8
            w = t * 9.5
            kw.update(X=HOME + 150 * (1 - u), dy=hop(t, 9.5, 2.2), rot=-3 + 4 * math.sin(w), sy=1 + 0.02 * math.sin(w * 2))
            kw["flip"] = False
        elif t < 1.9:
            u = seg(t, 1.5, 1.9)
            kw.update(rot=-3 * (1 - u) + 1.0 * math.sin(u * 3), dy=0)
        elif t < 2.6:                     # leans over the edge and looks down
            u = seg(t, 1.9, 2.6)
            kw.update(rot=4.5 * sstep(u * 1.6), sy=1 - 0.01 * u)
        elif t < 3.2:                     # little hesitation / wobble
            u = seg(t, 2.6, 3.2)
            kw.update(rot=4.5 * (1 - sstep(u)) + 1.2 * math.sin(u * 9) * (1 - u), sy=1 + 0.012 * math.sin(u * 7))
        else:                             # relief
            u = seg(t, 3.2, 3.5)
            kw.update(rot=1.5 * u, sy=1 - 0.02 * u)
            lm, lu = 1, u
        img, tip = render(spr, **kw)
        out.append((img, dict(src=tip, lm=lm, lu=lu, t=t)))
    return out


def loop(spr):
    out = []
    for k in range(24):
        u = k / 24
        ph = 2 * math.pi * u
        kw = dict(X=HOME, rot=1.6 + 0.9 * math.sin(ph), sy=1 + 0.012 * math.sin(ph), sx=1 - 0.006 * math.sin(ph),
                  dy=-0.5 * abs(math.sin(ph * 2)) * 0.6, dx=0.25 * math.sin(ph * 2))
        img, tip = render(spr, **kw)
        out.append((img, dict(src=tip, lm=1, lu=1.0, t=u * 1.5)))
    return out


def outro(spr):
    out = []
    for i in range(64):
        t = i / 12.0
        lm, lu = 0, 0.0
        kw = dict(X=HOME)
        if t < 0.5:
            kw.update(rot=1.6 + 1.0 * math.sin(t * 8.4))
            lm, lu = 1, 1 - sstep(seg(t, 0.15, 0.5))
        elif t < 1.1:                     # shake it off
            kw.update(rot=2.0 + 2.6 * math.sin(t * 37), dx=0.5 * math.sin(t * 45), dy=hop(t, 22, 0.8), sy=1 + 0.015 * math.sin(t * 30))
        elif t < 1.7:                     # straightens up with a sigh
            u = seg(t, 1.1, 1.7)
            kw.update(rot=2.0 * (1 - sstep(u)) - 1.5 * sstep(u), sy=1 + 0.03 * sstep(u))
        elif t < 2.6:                     # two happy hops
            u = seg(t, 1.7, 2.6)
            kw.update(rot=-1.5 + 1.5 * u, dy=-4.5 * abs(math.sin(u * 2 * math.pi)) , sy=1 + 0.04 * math.sin(u * 4 * math.pi), sx=1 - 0.03 * math.sin(u * 4 * math.pi))
        elif t < 3.0:                     # turns around
            u = seg(t, 2.6, 3.0)
            f = math.cos(math.pi * sstep(u))
            kw.update(sx=max(abs(f), 0.04), flip=f < 0)
        else:                             # walks off to the right
            u = t - 3.0
            w = u * 9.5
            kw.update(X=HOME + u * 56 + (u ** 2) * 6, flip=True, dy=hop(u, 9.5, 2.2), rot=3 - 4 * math.sin(w), sy=1 + 0.02 * math.sin(w * 2))
        img, tip = render(spr, **kw)
        out.append((img, dict(src=tip, lm=lm, lu=lu, t=t)))
    return out


def sheet(frames, cols):
    rows = (len(frames) + cols - 1) // cols
    im = Image.new("RGBA", (FW * cols, FH * rows), (0, 0, 0, 0))
    for i, (f, _) in enumerate(frames):
        im.paste(f, ((i % cols) * FW, (i // cols) * FH))
    return im


if __name__ == "__main__":
    SRC = cutout(sys.argv[1])
    outdir = sys.argv[2]
    os.makedirs(outdir, exist_ok=True)
    SRC.save(os.path.join(outdir, "cutout.png"))
    spr = sprite2x()
    a, b, c3 = intro(spr), loop(spr), outro(spr)
    allf = a + b + c3
    im = sheet(allf, 8)
    im.quantize(colors=255, method=Image.Quantize.FASTOCTREE, dither=Image.Dither.NONE).save(os.path.join(outdir, "fisher_sheet.png"), optimize=True)
    meta = dict(fw=FW, fh=FH, cols=8, ppu=PPU, nIntro=len(a), nReel=len(b), nOutro=len(c3), outroT=[m["t"] for _, m in c3],
                tips=[list(m["src"]) for _, m in allf], lm=[m["lm"] for _, m in allf], lu=[m["lu"] for _, m in allf],
                dockY=(0 - Y0) * PPU, dockX=(Wl.WALL_X0 - X0) * PPU)
    json.dump(meta, open(os.path.join(outdir, "fisher_meta.json"), "w"))
    if "--preview" in sys.argv:
        pick = [0, 8, 14, 20, 28, 34, 41, 46, 52, 66, 72, 78, 86, 94, 100, 108, 116, 122, 128]
        pick = [i for i in pick if i < len(allf)]
        cols = 5
        rows = (len(pick) + cols - 1) // cols
        pv = Image.new("RGB", (FW * cols, FH * rows), (236, 240, 248))
        for j, i in enumerate(pick):
            tile = Image.new("RGBA", (FW, FH), (236, 240, 248, 255)); tile.alpha_composite(allf[i][0])
            pv.paste(tile.convert("RGB"), ((j % cols) * FW, (j // cols) * FH))
        pv.save(os.path.join(outdir, "fisher_preview.png"))
    print(len(allf), FW, FH, os.path.getsize(os.path.join(outdir, "fisher_sheet.png")) // 1024, "KB")

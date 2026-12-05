#!/usr/bin/env python3
"""Ice-wall sprite sheet from the user's own illustration (man + wall in one picture): cut apart and animated.
Usage: build_img2.py <scene.png> <outdir> [--preview]"""
import json, math, sys, os
import numpy as np
from PIL import Image
from scipy import ndimage as ndi
from rig import sstep, seg

FW, FH = 340, 240
S = 0.39                      # source px -> frame px
DOCK_X, DOCK_Y = 69.7, 212.5  # wall's left face / water line in the frame
FEET_Y = 144.5                # y of the shoe soles in the frame
WX0 = 18                      # wall's left face in the source
PIV = (375.0, 304.0)          # feet centre in the source
TIP = (381.0, 238.0)          # where the stream leaves
HOME = DOCK_X + 36 + 8        # feet centre x in the frame
K2 = S * 2


def split(path):
    im = Image.open(path).convert("RGBA")
    a = np.array(im).astype(np.float32)
    rgb = a[..., :3]
    h, w = rgb.shape[:2]
    white = rgb.min(-1) >= 240
    blue = (rgb[..., 2] - rgb[..., 0] > 55) & (rgb[..., 2] > 150)
    # --- man: region above the soles
    man_zone = np.zeros((h, w), bool); man_zone[:307, 250:500] = True
    cand = (white | (blue & (np.arange(h)[:, None] >= 290))) & man_zone
    lab, n = ndi.label(cand | ~man_zone)
    bgl = lab[0, 0]
    bg = (lab == bgl) & man_zone
    mfg = man_zone & ~bg
    mfg = ndi.binary_fill_holes(mfg)
    lab2, n2 = ndi.label(mfg)
    sizes = ndi.sum(mfg, lab2, range(1, n2 + 1))
    mfg = lab2 == (1 + int(np.argmax(sizes)))
    mfg = ndi.binary_erosion(ndi.binary_opening(mfg, iterations=1), iterations=1)
    malpha = ndi.gaussian_filter(mfg.astype(np.float32), 0.8)
    idx = ndi.distance_transform_edt(~mfg, return_distances=False, return_indices=True)
    mrgb = rgb[idx[0], idx[1]]
    man = Image.fromarray(np.dstack([mrgb, malpha * 255]).clip(0, 255).astype(np.uint8), "RGBA")
    # --- wall: border flood on near-white, man erased and the strip refilled from a clean neighbour
    cand = rgb.min(-1) >= 244
    lab, n = ndi.label(cand)
    border = set(np.unique(np.concatenate([lab[0], lab[-1], lab[:, 0], lab[:, -1]]))) - {0}
    wbg = np.isin(lab, list(border))
    wfg = ~wbg
    wfg[:292] = False
    wfg = ndi.binary_opening(wfg, iterations=1)
    wrgb = rgb.copy()
    erase = ndi.binary_dilation(mfg, iterations=3) | ((np.arange(h)[:, None] < 308) & (np.arange(w)[None, :] > 300) & (np.arange(w)[None, :] < 470))
    rows = np.arange(h)
    for y in range(292, 312):
        xs = np.where(erase[y] & (np.arange(w) >= 280) & (np.arange(w) < 480))[0]
        for x in xs:
            sx = x + 175
            wrgb[y, x] = rgb[y, sx]
            wfg[y, x] = wfg[y, sx] if y >= 296 else False
    wfg[:296, 280:480] &= False
    wfg[:, :WX0] = False
    walpha = ndi.gaussian_filter(wfg.astype(np.float32), 0.7)
    widx = ndi.distance_transform_edt(~wfg, return_distances=False, return_indices=True)
    wrgb = wrgb[widx[0], widx[1]]
    wall = Image.fromarray(np.dstack([wrgb, walpha * 255]).clip(0, 255).astype(np.uint8), "RGBA")
    return man, wall


def scene_wall(wall):
    # wall: source -> frame; the left face goes to DOCK_X, soles row to FEET_Y
    sw, sh = int(wall.width * S), int(wall.height * S)
    w2 = wall.resize((sw, sh), Image.LANCZOS)
    bg = Image.new("RGBA", (FW, FH), (0, 0, 0, 0))
    bg.alpha_composite(w2, (int(round(DOCK_X - WX0 * S)), int(round(FEET_Y - PIV[1] * S))), ) if False else None
    ox = int(round(DOCK_X - WX0 * S)); oy = int(round(FEET_Y - PIV[1] * S))
    tile = Image.new("RGBA", (FW, FH), (0, 0, 0, 0))
    tile.paste(w2, (ox, oy))
    return tile


def place(man2, X, dy=0.0, rot=0.0, sx=1.0, sy=1.0, flip=False, dx=0.0):
    pw = (PIV[0] * K2, PIV[1] * K2)
    px, py = (X + dx) * 2, (FEET_Y + dy) * 2
    th = math.radians(rot)
    c, s = math.cos(th), math.sin(th)
    fx = -1.0 if flip else 1.0
    def fwd(x, y):
        u, v = (x - pw[0]) * sx * fx, (y - pw[1]) * sy
        return px + c * u + s * v, py - s * u + c * v
    def inv(X_, Y_):
        a, b = X_ - px, Y_ - py
        u, v = c * a - s * b, s * a + c * b
        return pw[0] + u / (sx * fx), pw[1] + v / sy
    x0, y0 = inv(0, 0); x1, y1 = inv(1, 0); x2, y2 = inv(0, 1)
    coeffs = (x1 - x0, x2 - x0, x0, y1 - y0, y2 - y0, y0)
    arr = np.array(man2).astype(np.float32)
    arr[..., :3] *= arr[..., 3:4] / 255.0
    pm = Image.fromarray(arr.clip(0, 255).astype(np.uint8), "RGBA")
    d = pm.transform((FW * 2, FH * 2), Image.AFFINE, coeffs, Image.BICUBIC)
    a = np.array(d).astype(np.float32)
    al = a[..., 3:4]
    a[..., :3] = np.where(al > 0, a[..., :3] * 255.0 / np.maximum(al, 1), 0)
    d = Image.fromarray(a.clip(0, 255).astype(np.uint8), "RGBA").resize((FW, FH), Image.LANCZOS)
    tip = fwd(TIP[0] * K2, TIP[1] * K2)
    return d, (tip[0] / 2, tip[1] / 2)


def hop(t, f, h):
    return -h * abs(math.sin(t * f))


def frames(man2, wall_t):
    def render(**kw):
        im = wall_t.copy()
        ch, tip = place(man2, **kw)
        im.alpha_composite(ch)
        return im, tip
    A, B, C = [], [], []
    for k in range(42):
        t = k / 12.0
        lm = lu = 0.0
        kw = dict(X=HOME)
        if t < 1.5:
            u = sstep(t / 1.5) ** 0.8
            w = t * 9.5
            kw.update(X=HOME + 270 * (1 - u), dy=hop(t, 9.5, 3.0), rot=4 * math.sin(w), sy=1 + 0.02 * math.sin(w * 2))
        elif t < 1.9:
            u = seg(t, 1.5, 1.9); kw.update(rot=2 * math.sin(u * 3) * (1 - u))
        elif t < 2.6:
            u = seg(t, 1.9, 2.6); kw.update(rot=-3.0 * sstep(u * 1.6))   # leans back a little, looks around
        elif t < 3.2:
            u = seg(t, 2.6, 3.2); kw.update(rot=-3.0 * (1 - sstep(u)) + 1.4 * math.sin(u * 9) * (1 - u), sy=1 + 0.012 * math.sin(u * 7))
        else:
            u = seg(t, 3.2, 3.5); kw.update(rot=-1.2 * u, sy=1 - 0.02 * u); lm, lu = 1, u
        im, tip = render(**kw); A.append((im, dict(src=tip, lm=lm, lu=lu, t=t)))
    for k in range(24):
        u = k / 24; ph = 2 * math.pi * u
        kw = dict(X=HOME, rot=-1.2 + 1.2 * math.sin(ph), sy=1 + 0.012 * math.sin(ph), sx=1 - 0.006 * math.sin(ph), dx=0.5 * math.sin(ph * 2))
        im, tip = render(**kw); B.append((im, dict(src=tip, lm=1, lu=1.0, t=u * 1.5)))
    for i in range(64):
        t = i / 12.0
        lm, lu = 0, 0.0
        kw = dict(X=HOME)
        if t < 0.5:
            kw.update(rot=-1.2 + 1.0 * math.sin(t * 8.4)); lm, lu = 1, 1 - sstep(seg(t, 0.15, 0.5))
        elif t < 1.1:
            kw.update(rot=2.8 * math.sin(t * 37), dx=1.2 * math.sin(t * 45), dy=hop(t, 22, 1.4), sy=1 + 0.015 * math.sin(t * 30))
        elif t < 1.7:
            u = seg(t, 1.1, 1.7); kw.update(rot=-1.5 * sstep(u), sy=1 + 0.03 * sstep(u))
        elif t < 2.6:
            u = seg(t, 1.7, 2.6); kw.update(rot=-1.5 + 1.5 * u, dy=-9 * abs(math.sin(u * 2 * math.pi)), sy=1 + 0.04 * math.sin(u * 4 * math.pi), sx=1 - 0.03 * math.sin(u * 4 * math.pi))
        elif t < 3.0:
            u = seg(t, 2.6, 3.0); f = math.cos(math.pi * sstep(u)); kw.update(sx=max(abs(f), 0.05), flip=f < 0)
        else:
            u = t - 3.0; w = u * 9.5
            kw.update(X=HOME + (u * 56 + u * u * 6) * 1.7, flip=True, dy=hop(u, 9.5, 3.0), rot=-4 * math.sin(w), sy=1 + 0.02 * math.sin(w * 2))
        im, tip = render(**kw); C.append((im, dict(src=tip, lm=lm, lu=lu, t=t)))
    return A, B, C


if __name__ == "__main__":
    man, wall = split(sys.argv[1])
    outdir = sys.argv[2]; os.makedirs(outdir, exist_ok=True)
    man.save(os.path.join(outdir, "man_cut.png")); wall.save(os.path.join(outdir, "wall_cut.png"))
    man2 = man.resize((int(man.width * K2), int(man.height * K2)), Image.LANCZOS)
    wall_t = scene_wall(wall)
    a, b, c3 = frames(man2, wall_t)
    allf = a + b + c3
    rows = (len(allf) + 7) // 8
    sh = Image.new("RGBA", (FW * 8, FH * rows), (0, 0, 0, 0))
    for i, (f, _) in enumerate(allf):
        sh.paste(f, ((i % 8) * FW, (i // 8) * FH))
    sh.quantize(colors=255, method=Image.Quantize.FASTOCTREE, dither=Image.Dither.NONE).save(os.path.join(outdir, "fisher_sheet.png"), optimize=True)
    meta = dict(fw=FW, fh=FH, cols=8, nIntro=len(a), nReel=len(b), nOutro=len(c3), outroT=[m["t"] for _, m in c3],
                tips=[list(m["src"]) for _, m in allf], lm=[m["lm"] for _, m in allf], lu=[m["lu"] for _, m in allf],
                dockY=DOCK_Y, dockX=DOCK_X)
    json.dump(meta, open(os.path.join(outdir, "fisher_meta.json"), "w"))
    pick = [0, 8, 14, 20, 28, 34, 41, 46, 52, 66, 72, 78, 86, 94, 100, 108, 116, 122, 128]
    cols = 5; rws = (len(pick) + cols - 1) // cols
    pv = Image.new("RGB", (FW * cols, FH * rws), (236, 240, 248))
    for j, i in enumerate(pick):
        tile = Image.new("RGBA", (FW, FH), (236, 240, 248, 255)); tile.alpha_composite(allf[i][0])
        pv.paste(tile.convert("RGB"), ((j % cols) * FW, (j // cols) * FH))
    pv.save(os.path.join(outdir, "fisher_preview.png"))
    print(len(allf), os.path.getsize(os.path.join(outdir, "fisher_sheet.png")) // 1024, "KB")

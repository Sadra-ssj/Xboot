#!/usr/bin/env python3
"""Ice-wall sprite sheet from the user's own illustration (man + wall in one picture): cut apart and animated.
Usage: build_img2.py <scene.png> <outdir> [--preview]"""
import json, math, sys, os
import numpy as np
from PIL import Image, ImageDraw
from scipy import ndimage as ndi
from rig import sstep, seg
import scratch as SCR
import legs as LG

FW, FH = 340, 240
PAD = 4                       # transparent gutter between sheet cells
S = 0.2                       # source px -> frame px
DOCK_X, DOCK_Y = 69.7, 212.5  # wall's left face / water line in the frame
FEET_Y = 144.5                # y of the shoe soles in the frame
WX0 = 62                      # wall's left face (at the water line) in the source
PIV = (850.0, 562.0)          # feet centre in the source (pivot)
TIP = (860.0, 418.0)          # where the stream leaves
HOME = 98.0                   # feet centre x in the frame: toes at the very edge of the wall
K2 = S * 2


def split(path):
    import cv2
    src = Image.open(path).convert("RGB")
    rgb = np.array(src)
    im = cv2.cvtColor(rgb, cv2.COLOR_RGB2BGR)
    h, w = im.shape[:2]
    OX = 520
    hull = [(168,62),(205,14),(250,0),(300,8),(324,45),(336,85),(344,122),(352,150),(382,172),(416,225),(424,256),(438,290),(442,340),(444,395),(444,428),(424,432),(406,428),(392,460),(376,500),(372,516),(345,520),(338,532),(410,540),(414,570),(298,570),(298,540),(308,520),(262,520),(236,520),(222,538),(214,570),(120,570),(120,540),(138,526),(142,505),(150,470),(150,440),(165,432),(100,434),(80,425),(84,385),(50,340),(48,300),(58,262),(68,246),(100,212),(148,182),(160,150),(168,125),(162,95)]
    poly = np.array([[x + OX, y] for x, y in hull], np.int32)
    hm = np.zeros((h, w), np.uint8); cv2.fillPoly(hm, [poly], 1)
    mask = np.full((h, w), cv2.GC_BGD, np.uint8)
    mask[hm == 1] = cv2.GC_PR_BGD
    core = cv2.erode(hm, np.ones((41, 41), np.uint8))
    mask[core == 1] = cv2.GC_PR_FGD
    mask[250:420, OX + 130:OX + 420] = cv2.GC_FGD
    mask[60:200, OX + 210:OX + 330] = cv2.GC_FGD
    for (x0, x1, y0, y1) in ((150, 200, 440, 500), (320, 370, 440, 500)):
        mask[y0:y1, OX + x0:OX + x1] = cv2.GC_PR_FGD
    for (x0, x1, y0, y1) in ((186, 206, 508, 534), (314, 330, 508, 536)):      # socks
        mask[y0:y1, OX + x0:OX + x1] = cv2.GC_FGD
    for pts in (((419, 240), (452, 240), (452, 335), (437, 312), (429, 285), (422, 262)), ((334, 84), (362, 84), (362, 165), (343, 152), (339, 130), (336, 100))):
        cv2.fillPoly(mask, [np.array([[x + OX, y] for x, y in pts], np.int32)], cv2.GC_BGD)
    for (x0, x1, y0, y1) in ((130, 212, 538, 562), (310, 402, 534, 562)):      # shoes
        mask[y0:y1, OX + x0:OX + x1] = cv2.GC_FGD
    bg = np.zeros((1, 65)); fg = np.zeros((1, 65))
    cv2.grabCut(im, mask, None, bg, fg, 6, cv2.GC_INIT_WITH_MASK)
    mfg = ((mask == cv2.GC_FGD) | (mask == cv2.GC_PR_FGD))
    mfg[567:] = False
    mfg = ndi.binary_fill_holes(mfg)
    lab2, n2 = ndi.label(mfg)
    sizes = ndi.sum(mfg, lab2, range(1, n2 + 1))
    mfg = np.isin(lab2, [i + 1 for i, z in enumerate(sizes) if z > 400])
    mfg = ndi.binary_erosion(ndi.binary_opening(mfg, iterations=1), iterations=1)
    malpha = ndi.gaussian_filter(mfg.astype(np.float32), 1.0)
    idx = ndi.distance_transform_edt(~mfg, return_distances=False, return_indices=True)
    mrgb = rgb[idx[0], idx[1]]
    man = Image.fromarray(np.dstack([mrgb, malpha * 255]).clip(0, 255).astype(np.uint8), "RGBA")
    # --- wall: everything from the top edge (y>=549) and right of the left face; the man's strip is refilled from a clean neighbour
    wrgb = rgb.copy()
    yy = slice(546, 576)
    ex = ndi.binary_dilation(mfg, iterations=4)
    for y in range(546, 576):
        for x in np.where(ex[y] | ((np.arange(w) > 620) & (np.arange(w) < 960) & (y < 570)))[0]:
            wrgb[y, x] = rgb[y, x + 345 if x + 345 < w else x - 345]
    # natural silhouette: the snow lip overhangs, the face leans in and out, the lower mound sticks out
    outline = [(300, 549), (1500, 549), (1500, 1024), (44, 1024), (52, 960), (62, 900), (70, 856), (78, 836), (100, 812), (99, 780), (98, 740),
               (97, 700), (84, 676), (64, 668), (54, 660), (52, 636), (62, 612), (80, 592), (100, 579), (120, 570), (150, 563), (190, 560),
               (225, 556), (260, 550)]
    SSM = 4
    mk = Image.new("L", (w * SSM, h * SSM), 0)
    ImageDraw.Draw(mk).polygon([(x * SSM, y * SSM) for x, y in outline], fill=255)
    walpha = np.asarray(mk.resize((w, h), Image.LANCZOS), np.float32) / 255.0
    wfg = walpha > 0.5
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
    bottom = oy + w2.height
    if bottom < FH:
        strip = tile.crop((0, bottom - 1, FW, bottom))
        for yy in range(bottom, FH):
            tile.paste(strip, (0, yy))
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


def frames(man2, wall_t, man=None):
    lp = LG.cut(man)
    cache = {}
    def stepman(lL, lR):
        key = (round(lL, 1), round(lR, 1))
        if key not in cache:
            m = LG.compose(lp, lL, lR, 9.0)
            cache[key] = m.resize((int(m.width * K2), int(m.height * K2)), Image.LANCZOS)
        return cache[key]
    def render(**kw):
        im = wall_t.copy()
        lL, lR = kw.pop("lL", 0.0), kw.pop("lR", 0.0)
        ch, tip = place(stepman(lL, lR) if (lL or lR) else man2, **kw)
        im.alpha_composite(ch)
        return im, tip
    A, B, C = [], [], []
    for k in range(42):
        t = k / 12.0
        lm = lu = 0.0
        kw = dict(X=HOME, flip=True)
        if t < 1.5:
            u = sstep(t / 1.5) ** 0.8
            w = t * 9.5
            amp = min(1.0, (1.5 - t) / 0.3)
            kw.update(X=HOME + 270 * (1 - u), dy=hop(t, 9.5, 1.3), rot=3 * math.sin(w), sy=1 + 0.012 * math.sin(w * 2),
                      lL=24 * amp * max(0, math.sin(w)), lR=24 * amp * max(0, -math.sin(w)))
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
        kw = dict(X=HOME, flip=True, rot=-1.2 + 1.2 * math.sin(ph), sy=1 + 0.012 * math.sin(ph), sx=1 - 0.006 * math.sin(ph), dx=0.5 * math.sin(ph * 2))
        im, tip = render(**kw); B.append((im, dict(src=tip, lm=1, lu=1.0, t=u * 1.5)))
    for i in range(64):
        t = i / 12.0
        lm, lu = 0, 0.0
        kw = dict(X=HOME, flip=True)
        if t < 0.5:
            kw.update(rot=-1.2 + 1.0 * math.sin(t * 8.4)); lm, lu = 1, 1 - sstep(seg(t, 0.15, 0.5))
        elif t < 1.1:
            kw.update(rot=2.8 * math.sin(t * 37), dx=1.2 * math.sin(t * 45), dy=hop(t, 22, 1.4), sy=1 + 0.015 * math.sin(t * 30))
        elif t < 1.7:
            u = seg(t, 1.1, 1.7); kw.update(rot=-1.5 * sstep(u), sy=1 + 0.03 * sstep(u))
        elif t < 2.6:
            u = seg(t, 1.7, 2.6); kw.update(rot=-1.5 + 1.5 * u, dy=-9 * abs(math.sin(u * 2 * math.pi)), sy=1 + 0.04 * math.sin(u * 4 * math.pi), sx=1 - 0.03 * math.sin(u * 4 * math.pi))
        elif t < 3.0:
            u = seg(t, 2.6, 3.0); f = math.cos(math.pi * sstep(u)); kw.update(sx=max(abs(f), 0.05), flip=f >= 0)
        else:
            u = t - 3.0; w = u * 9.5
            amp = min(1.0, u / 0.25)
            kw.update(X=HOME + (u * 56 + u * u * 6) * 1.7, flip=False, dy=hop(u, 9.5, 1.3), rot=-3 * math.sin(w), sy=1 + 0.012 * math.sin(w * 2),
                      lL=24 * amp * max(0, math.sin(w)), lR=24 * amp * max(0, -math.sin(w)))
        im, tip = render(**kw); C.append((im, dict(src=tip, lm=lm, lu=lu, t=t)))
    return A, B, C


def scratch_frames(man, wall_t, n=30):
    parts = SCR.cut(man)
    out = []
    for kind in ("head", "belly"):
        for i in range(n):
            t = i / 12.0
            if t < 0.55:
                k = sstep(t / 0.55); rub = 0.0
            elif t < 2.0:
                k = 1.0; rub = math.sin((t - 0.55) / 1.45 * 3 * 2 * math.pi)
            else:
                k = 1 - sstep(min((t - 2.0) / 0.5, 1.0)); rub = 0.0
            m = SCR.pose(parts, kind, k, rub * k)
            m2 = m.resize((int(m.width * K2), int(m.height * K2)), Image.LANCZOS)
            im = wall_t.copy()
            if kind == "head":
                rot, sy = -1.2 - 2.2 * k * (1 + 0.25 * rub), 1.0
            else:   # leans forward a little and the belly jiggles
                rot, sy = -1.2 - 1.5 * k, 1.0 + 0.012 * k * abs(rub)
            ch, tip = place(m2, X=HOME, flip=True, rot=rot, sy=sy)
            im.alpha_composite(ch)
            out.append((im, dict(src=tip, lm=1, lu=1.0, t=t)))
    return out


if __name__ == "__main__":
    man, wall = split(sys.argv[1])
    outdir = sys.argv[2]; os.makedirs(outdir, exist_ok=True)
    man.save(os.path.join(outdir, "man_cut.png")); wall.save(os.path.join(outdir, "wall_cut.png"))
    man = man.crop((480, 0, 1050, 570)) if False else man
    man2 = man.resize((int(man.width * K2), int(man.height * K2)), Image.LANCZOS)
    wall_t = scene_wall(wall)
    a, b, c3 = frames(man2, wall_t, man)
    sc = scratch_frames(man, wall_t)
    allf = a + b + c3 + sc
    rows = (len(allf) + 7) // 8
    sh = Image.new("RGBA", ((FW + PAD) * 8, (FH + PAD) * rows), (0, 0, 0, 0))
    for i, (f, _) in enumerate(allf):
        sh.paste(f, ((i % 8) * (FW + PAD), (i // 8) * (FH + PAD)))
    sh.quantize(colors=255, method=Image.Quantize.FASTOCTREE, dither=Image.Dither.NONE).save(os.path.join(outdir, "fisher_sheet.png"), optimize=True)
    meta = dict(fw=FW, fh=FH, cols=8, nIntro=len(a), nReel=len(b), nOutro=len(c3), nScratch=len(sc) // 2, nScratchSeq=2, pad=PAD, outroT=[m["t"] for _, m in c3],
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

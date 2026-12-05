#!/usr/bin/env python3
"""Renders the ice-wall wanderer sprite sheet. Usage: build_wall.py <outdir> [--preview]"""
import json, math, sys, os
from PIL import Image
from rig import *
import wall as Wl

PPU, SS = 1.7, 3
X0, Y0, WU, HU = -80, -104, 200, 120
FW, FH = int(round(WU * PPU)), int(round(HU * PPU))
HOME = -18.0
W0 = 2 * math.pi / 1.5


def render(P, extra=None):
    c = Canvas(WU, HU, X0, Y0, PPU, SS)
    Wl.wall(c)
    Wl.mist(c)
    info = Wl.draw_man(c, P)
    if extra:
        extra(c, info)
    return c.result(), info


def base(t):
    return dict(X=HOME, face=1, t=t, hands="belt", blink=False, mouth=0)


def intro():
    n, out = 42, []
    for k in range(n):
        t = k / 12.0
        P = base(t)
        lm = lu = 0.0
        if t < 1.5:
            u = sstep(t / 1.5) ** 0.8
            P.update(X=HOME + 150 * (1 - u), walk=t * 9.5, amp=1, hands="swing", bob=1.0 * abs(math.sin(t * 9.5)), lean=-1.0 + 0.8 * math.sin(t * 9.5), jig=1.0)
        elif t < 1.9:
            P.update(hands="swing", lean=-1.0 * (1 - seg(t, 1.5, 1.9)))
            P["hands"] = "swing" if t < 1.7 else "belt"
        elif t < 2.6:
            u = seg(t, 1.9, 2.6)
            P.update(tilt=0.36 * sstep(u * 1.6), brow=1.0 * sstep(u), look=0.9 * sstep(u))
        elif t < 3.2:
            u = seg(t, 2.6, 3.2)
            P.update(tilt=0.36 * (1 - sstep(u * 1.5)) + 0.3 * math.sin(u * 9) * (1 - u), brow=1.0 - u, lean=0.6 * math.sin(u * 7))
        else:
            u = seg(t, 3.2, 3.5)
            P.update(bliss=sstep(u * 2), tilt=-0.1 * u, lean=0.4, mouth=1 if u > 0.4 else 0)
            lm, lu = 1, u
        P["breath"] = (t * 0.7) % 1 if t > 1.5 else None
        P["blink"] = (t % 2.9) < 0.1 and P.get("bliss", 0) < 0.5
        img, info = render(P)
        out.append((img, dict(src=info["src"], lm=lm, lu=lu, t=t)))
    return out


def loop():
    n, out = 24, []
    for k in range(n):
        u = k / n
        t = u * 1.5
        P = base(t)
        P.update(lean=1.1 * math.sin(2 * math.pi * u), tilt=-0.13 + 0.06 * math.sin(2 * math.pi * u + 0.5),
                 bliss=0.0 if 10 <= k <= 12 else 1.0, breath=u, bob=0.4 * math.sin(2 * math.pi * u * 2), hat=0.0, hands="pat", pat=u, jig=0.6, mouth=1)
        P["brow"] = 0.0
        img, info = render(P)
        out.append((img, dict(src=info["src"], lm=1, lu=1.0, t=t)))
    return out


def outro():
    times = [i / 12.0 for i in range(64)]
    out = []
    for t in times:
        P = base(t)
        lm, lu = 0, 0.0
        if t < 0.5:
            P.update(bliss=1, tilt=-0.1, lean=1.0 * math.sin(t * 8.4), mouth=1, jig=0.6)
            lm, lu = 1, 1 - sstep(seg(t, 0.15, 0.5))
        elif t < 1.1:
            P.update(bliss=1 if t < 0.9 else 0, bob=1.1 * math.sin(t * 45), lean=1.4 * math.sin(t * 37), tilt=0.05, jig=2.5, mouth=1)
        elif t < 1.7:
            P.update(hands="pat", pat=(t - 1.1) * 1.4, bliss=0, tilt=-0.08, brow=-0.6, mouth=1, jig=1.0)
        elif t < 2.6:
            u = seg(t, 1.7, 2.6)
            P.update(hands="up", thumb=True, wave=False, bliss=0, tilt=-0.1, brow=-0.5, mouth=1, jig=0.5)
            P["blink"] = 0.62 < u < 0.74
        elif t < 3.0:
            u = seg(t, 2.6, 3.0)
            P.update(face=math.cos(math.pi * sstep(u)), hands="swing")
        else:
            u = t - 3.0
            walk = u * 9.5
            P.update(X=HOME + u * 56 + (u ** 2) * 6, face=-1, walk=walk, amp=1, hands="swing", bob=1.0 * abs(math.sin(walk)), lean=-1.0 + 0.8 * math.sin(walk), jig=1.0, mouth=1)
            P["notes"] = [(-16 - 6 * i, -58 - ((u * 0.9 + i * 0.5) % 1) * 20, (u * 0.9 + i * 0.5) % 1) for i in range(2)]
        P["breath"] = None if t > 3.0 else (t * 0.8) % 1
        img, info = render(P)
        out.append((img, dict(src=info["src"], lm=lm, lu=lu, t=t)))
    return out


def sheet(frames, cols):
    rows = (len(frames) + cols - 1) // cols
    im = Image.new("RGBA", (FW * cols, FH * rows), (0, 0, 0, 0))
    for i, (f, _) in enumerate(frames):
        im.paste(f, ((i % cols) * FW, (i // cols) * FH))
    return im


if __name__ == "__main__":
    outdir = sys.argv[1]
    os.makedirs(outdir, exist_ok=True)
    a, b, c3 = intro(), loop(), outro()
    allf = a + b + c3
    im = sheet(allf, 8)
    im.quantize(colors=255, method=Image.Quantize.FASTOCTREE, dither=Image.Dither.NONE).save(os.path.join(outdir, "fisher_sheet.png"), optimize=True)
    meta = dict(fw=FW, fh=FH, cols=8, ppu=PPU, nIntro=len(a), nReel=len(b), nOutro=len(c3), outroT=[m["t"] for _, m in c3],
                tips=[m["src"] for _, m in allf], lm=[m["lm"] for _, m in allf], lu=[m["lu"] for _, m in allf],
                dockY=(0 - Y0) * PPU, dockX=(Wl.WALL_X0 - X0) * PPU)
    # px
    meta["tips"] = [[(x - X0) * PPU, (y - Y0) * PPU] for x, y in meta["tips"]]
    json.dump(meta, open(os.path.join(outdir, "fisher_meta.json"), "w"))
    if "--preview" in sys.argv:
        n = len(allf)
        pick = [0, 6, 12, 17, 21, 25, 30, 36, 41, 44, 50, 54, 58, 66, 72, 78, 84, 90, 96, 104, 112, 120, 126]
        pick = [i for i in pick if i < n]
        cols = 4
        rows = (len(pick) + cols - 1) // cols
        pv = Image.new("RGB", (FW * cols, FH * rows), (236, 240, 248))
        for j, i in enumerate(pick):
            tile = Image.new("RGBA", (FW, FH), (236, 240, 248, 255)); tile.alpha_composite(allf[i][0])
            pv.paste(tile.convert("RGB"), ((j % cols) * FW, (j // cols) * FH))
        pv.save(os.path.join(outdir, "fisher_preview.png"))
    print(len(allf), FW, FH, os.path.getsize(os.path.join(outdir, "fisher_sheet.png")) // 1024, "KB")

#!/usr/bin/env python3
"""Renders the fisherman sprite sheets and their metadata.
Usage: build.py <outdir> [--preview]"""
import json, math, sys, os
from PIL import Image
from rig import *
import fisher as F

PPU, SS = 1.7, 3
X0, Y0, WU, HU = -80, -96, 200, 112
FW, FH = int(round(WU * PPU)), int(round(HU * PPU))

OFF_READY = (-47, -33)
OFF_CARRY = (15, -42)
OFF_WIND, OFF_FWD, OFF_UP = (8, -50), (-52, -20), (-30, -58)
FISH_LEN = 17.5  # mouth distance from the fish centre (units), as in fish()
BX0 = -32        # bucket on the ground


def base_pose():
    return dict(face=1, ox=0, sit=1, carry=0, amp=0, wph=0, lean=0, strain=0, crank=0, t=0, reeling=False,
                rod=OFF_READY, bend=5, smoke=0, blink=False, tap=False)


def mixp(a, b, t):
    return (lerp(a[0], b[0], t), lerp(a[1], b[1], t))


def render(P, bucket_carry=0.0, fish_pose=None, extras=None, lm=0, lu=0.0):
    """-> (image, meta)"""
    c = Canvas(WU, HU, X0, Y0, PPU, SS)
    F.dock(c)
    F.chair(c)
    has_fish_in_bucket = fish_pose is not None and fish_pose.get("in_bucket")
    # the man first to know where the hand is, but the ground bucket must be behind his legs: draw it first
    ground = (BX0, 0)
    if bucket_carry < 0.5 and not has_fish_in_bucket:
        F.bucket(c, ground[0], ground[1])
    elif bucket_carry < 0.5 and has_fish_in_bucket:
        fp = fish_pose
        F.fish(c, fp["x"], fp["y"], fp["ang"], fp["wag"], None, mouth_open=fp.get("mo", 0.2), eye_roll=fp.get("er", 0), sc=fp.get("sc", 0.8), fright=0)
        F.bucket(c, ground[0], ground[1])
    info = F.draw_man(c, P)
    meta = {"tip": [info["tip"][0] - X0, info["tip"][1] - Y0], "lm": lm, "lu": lu, "mouth": [0, 0]}
    if bucket_carry >= 0.5:
        hand = info["hand"]
        bot = (hand[0], hand[1] + 6 + 14)
        if has_fish_in_bucket:
            fp = fish_pose
            F.fish(c, bot[0], bot[1] - 17, fp["ang"], fp["wag"], None, mouth_open=0.2, eye_roll=fp.get("er", 0), sc=0.8, fright=0)
        F.bucket(c, bot[0], bot[1], hand=(hand[0], hand[1] + 1))
    if fish_pose is not None and not has_fish_in_bucket:
        fp = fish_pose
        m = F.fish(c, fp["x"], fp["y"], fp["ang"], fp["wag"], None, mouth_open=fp.get("mo", 0.6), eye_roll=fp.get("er", 0), sc=fp.get("sc", 1.0), fright=fp.get("fr", 1))
        meta["mouth"] = [m[0] - X0, m[1] - Y0]
    if extras:
        extras(c, info)
    return c.result(), meta


def sweat(c, info, u, a=230):
    hx, hy = info["head"]
    for i in range(2):
        uu = (u + i * 0.5) % 1
        x, y = hx + 11 + 3 * uu, hy - 8 + uu * 16
        al = int(a * (1 - uu * uu))
        c.layer_alpha(lambda cc, x=x, y=y: (cc.poly([(x, y - 3.4), (x + 2.0, y + 0.6), (x - 2.0, y + 0.6)], F.SWEAT, ol=None),
                                            cc.disc(x, y + 1.1, 2.1, F.SWEAT, ol=None)), al)


def note(c, x, y, a):
    c.layer_alpha(lambda cc: (cc.disc(x, y, 2.4, (232, 54, 143), ol=INK, ow=0.5),
                              cc.cap((x + 2.2, y), (x + 2.2, y - 9), 1.2, (232, 54, 143), ol=INK, ow=0.4),
                              cc.cap((x + 2.2, y - 9), (x + 5.8, y - 6.4), 1.2, (232, 54, 143), ol=INK, ow=0.4)), a)


def sparkle(c, x, y, r, a):
    pts = []
    for i in range(8):
        rr = r if i % 2 == 0 else r * 0.3
        ang = i * math.pi / 4
        pts.append((x + rr * math.sin(ang), y - rr * math.cos(ang)))
    c.layer_alpha(lambda cc: cc.poly(pts, (255, 214, 60), ol=(190, 120, 20, 255), ow=0.5), a)


# ---------------------------------------------------------------- intro (12 fps)
def intro_frames():
    out = []
    n = 31
    for k in range(n):
        t = k / 12.0
        P = base_pose()
        P["t"] = t
        P["smoke"] = (t * 0.8) % 1
        P["blink"] = (t % 3.2) < 0.1
        bk, lm, lu = 0.0, 0, 0.0
        if t < 1.0:
            P.update(sit=0, carry=1, amp=1, wph=t * 9.4, ox=(1 - t / 1.0) * 120, rod=OFF_CARRY, bend=2)
            bk = 1.0
        elif t < 1.3:
            u = sstep(seg(t, 1.0, 1.3))
            P.update(sit=0, carry=1 - u, rod=mixp(OFF_CARRY, OFF_READY, u), bend=2)
            bk = 1.0 - u
        elif t < 1.6:
            P.update(sit=sstep(seg(t, 1.3, 1.6)), carry=0, rod=OFF_READY)
        else:
            P.update(sit=1, carry=0)
            if t < 1.85:
                P["rod"] = mixp(OFF_READY, OFF_WIND, sstep(seg(t, 1.6, 1.85))); lm = 1
            elif t < 2.05:
                P["rod"] = mixp(OFF_WIND, OFF_FWD, sstep(seg(t, 1.85, 2.05))); lm = 1
            else:
                u = seg(t, 2.05, 2.5)
                P["rod"] = mixp(OFF_FWD, OFF_READY, sstep(u)); lm, lu = 2, u
        # carried bucket (blended) or on the ground
        P["tap"] = False
        img, meta = render(P, bucket_carry=bk if bk >= 0.5 else (0.0 if bk < 0.05 else 0.0), lm=lm, lu=lu)
        meta["t"] = t
        out.append((img, meta))
    return out


# ---------------------------------------------------------------- reel loop (24 frames, one crank turn)
def reel_frames():
    out = []
    n = 24
    for k in range(n):
        u = k / n
        crank = 2 * math.pi * u
        P = base_pose()
        strain = 0.5 + 0.5 * math.sin(crank)
        P.update(reeling=True, crank=crank, strain=strain, lean=3.2 * math.sin(crank - 1.2), tap=True, smoke=u,
                 blink=(k in (20, 21)))
        P["rod"] = (OFF_READY[0] + 1.4 * math.sin(2 * crank), OFF_READY[1] + 3.4 * strain)
        P["bend"] = 6 + 8 * strain
        extras = lambda c, info, u=u, strain=strain: sweat(c, info, u, int(255 * min(1, strain * 1.4)))
        img, meta = render(P, lm=3, extras=extras)
        meta["t"] = u * 1.5
        out.append((img, meta))
    return out


# ---------------------------------------------------------------- outro
def outro_frames():
    out = []
    times = []
    # (start, end, frames)
    segs = [(0.0, 1.2, 14), (1.2, 1.7, 6), (1.7, 2.3, 7), (2.3, 2.65, 4), (2.65, 4.55, 23)]
    for a, b, n in segs:
        for i in range(n):
            times.append(a + (b - a) * i / n)
    reel_fish = (-46 - 14, -6)  # fish centre when the bar is full (units)
    bx0 = BX0
    for t in times:
        P = base_pose()
        P["t"] = t
        P["smoke"] = (t * 0.8) % 1
        P["blink"] = (t % 3.2) < 0.1
        fp, bk, lm, ext = None, 0.0, 0, None
        lean, strain = 0.0, 0.0
        if t < 1.2:
            lean = 3.6 * sstep(seg(t, 0, 0.45)) * (1 - sstep(seg(t, 0.8, 1.15)))
            strain = 1 - sstep(seg(t, 0.5, 0.9))
            P["rod"] = mixp(OFF_READY, OFF_UP, sstep(seg(t, 0, 0.5))) if t < 0.8 else mixp(OFF_UP, OFF_READY, sstep(seg(t, 0.8, 1.15)))
            P.update(lean=lean, strain=strain, reeling=True, crank=t * 14, bend=10 * (1 - sstep(seg(t, 0.8, 1.2))) + 4)
            u = sstep(seg(t, 0, 0.9))
            p0 = reel_fish
            p1 = (bx0, -24)
            ctl = ((p0[0] + p1[0]) / 2, min(p0[1], p1[1]) - 56)
            q = lambda s: ((1 - s) ** 2 * p0[0] + 2 * (1 - s) * s * ctl[0] + s * s * p1[0], (1 - s) ** 2 * p0[1] + 2 * (1 - s) * s * ctl[1] + s * s * p1[1])
            pos = q(u)
            nx = q(min(1, u + 0.02))
            ang = math.atan2(nx[1] - pos[1] + 1e-9, nx[0] - pos[0] + 1e-9)
            y = pos[1]
            if u >= 1:
                ang = math.pi / 2
                y += 14 * sstep(seg(t, 0.9, 1.2))
            fp = dict(x=pos[0], y=y, ang=ang, wag=0.95 * math.sin(t * 26), mo=0.9, er=t * 12, fr=1.5, sc=1.0)
            if t >= 1.0:
                fp.update(in_bucket=True, sc=0.8, y=-16)
            lm = 3 if t < 0.9 else 0
            ext = (lambda c, info, t=t: sweat(c, info, (t * 2) % 1)) if t < 0.9 else None
            if 0.85 < t < 1.2:
                ext = lambda c, info, t=t: [sparkle(c, bx0 + dx, -34 - dy - ((t * 3 + i * 0.3) % 1) * 4, 2 + 3.4 * math.sin(((t * 3 + i * 0.3) % 1) * math.pi), 230)
                                              for i, (dx, dy) in enumerate([(-13, 0), (13, 4), (2, 12), (-6, -6)])]
        elif t < 1.7:
            P.update(sit=1 - sstep(seg(t, 1.2, 1.7)), rod=OFF_READY, bend=4)
            fp = dict(x=bx0, y=-16, ang=math.pi / 2, wag=0.6 * math.sin(t * 9), in_bucket=True)
        elif t < 2.3:
            u = sstep(seg(t, 1.7, 2.3))
            P.update(sit=0, carry=u, rod=mixp(OFF_READY, OFF_CARRY, u), bend=4 - 2 * u)
            fp = dict(x=bx0, y=-16, ang=math.pi / 2, wag=0.6 * math.sin(t * 9), in_bucket=True)
            bk = u
        elif t < 2.65:
            P.update(sit=0, carry=1, rod=OFF_CARRY, bend=2, face=math.cos(math.pi * seg(t, 2.3, 2.65)))
            fp = dict(x=0, y=0, ang=math.pi / 2, wag=0.6 * math.sin(t * 9), in_bucket=True)
            bk = 1.0
        else:
            u = t - 2.65
            P.update(sit=0, carry=1, amp=1, wph=u * 9.4, face=-1, ox=u / 1.9 * 165, rod=OFF_CARRY, bend=2)
            fp = dict(x=0, y=0, ang=math.pi / 2, wag=0.6 * math.sin(t * 9), in_bucket=True)
            bk = 1.0
            ext = lambda c, info, u=u, P=P: [note(c, P["ox"] + 18 + 8 * i - 0, -50 - ((u * 0.9 + i * 0.5) % 1) * 26, int(230 * (1 - ((u * 0.9 + i * 0.5) % 1))))
                                              for i in range(2)]
        img, meta = render(P, bucket_carry=bk if bk >= 0.5 else 0.0, fish_pose=fp, extras=ext, lm=lm)
        meta["t"] = t
        out.append((img, meta))
    return out


# ---------------------------------------------------------------- fish sheet (12 frames)
def fish_frames():
    out = []
    FWU, FHU = 70, 44
    for k in range(12):
        u = k / 12
        c = Canvas(FWU, FHU, -38, -22, PPU, SS)
        m = F.fish(c, 0, 0, 0.0, 0.7 * math.sin(2 * math.pi * u * 2), None, mouth_open=0.5 + 0.5 * math.sin(2 * math.pi * u * 2 + 1), eye_roll=2 * math.pi * u, sc=1.0, fright=1.2)
        out.append((c.result(), {"mouth": [m[0] + 38, m[1] + 22]}))
    return out, int(round(FWU * PPU)), int(round(FHU * PPU))


def sheet(frames, cols):
    rows = (len(frames) + cols - 1) // cols
    fw, fh = frames[0][0].size
    im = Image.new("RGBA", (fw * cols, fh * rows), (0, 0, 0, 0))
    for i, (f, _) in enumerate(frames):
        im.paste(f, ((i % cols) * fw, (i // cols) * fh))
    return im


if __name__ == "__main__":
    outdir = sys.argv[1]
    os.makedirs(outdir, exist_ok=True)
    which = sys.argv[2] if len(sys.argv) > 2 else "all"
    intro, reel, outro = intro_frames(), reel_frames(), outro_frames()
    fishf, ffw, ffh = fish_frames()
    allf = intro + reel + outro
    COLS = 8
    im = sheet(allf, COLS)
    # keep the file small: quantise to 8 bit with alpha
    q = im.quantize(colors=255, method=Image.Quantize.FASTOCTREE, dither=Image.Dither.NONE)
    q.save(os.path.join(outdir, "fisher_sheet.png"), optimize=True)
    fim = sheet(fishf, 4)
    fim.quantize(colors=255, method=Image.Quantize.FASTOCTREE, dither=Image.Dither.NONE).save(os.path.join(outdir, "fish_sheet.png"), optimize=True)
    meta = dict(fw=FW, fh=FH, cols=COLS, ppu=PPU, x0=X0, y0=Y0, nIntro=len(intro), nReel=len(reel), nOutro=len(outro),
                introT=[m["t"] for _, m in intro], outroT=[m["t"] for _, m in outro],
                tips=[m["tip"] for _, m in allf], lm=[m["lm"] for _, m in allf], lu=[m["lu"] for _, m in allf],
                mouth=[m["mouth"] for _, m in allf], fishW=ffw, fishH=ffh, fishMouth=fishf[0][1]["mouth"], fishCols=4)
    json.dump(meta, open(os.path.join(outdir, "fisher_meta.json"), "w"))
    # contact sheet for review (composited on a light background)
    if "--preview" in sys.argv:
        pick = [0, 4, 8, 11, 13, 16, 20, 24, 28, 30, 31, 34, 37, 40, 43, 50, 55, 58, 62, 65, 70, 75, 80, 90, 100, 108]
        pick = [i for i in pick if i < len(allf)]
        cols = 4
        rows = (len(pick) + cols - 1) // cols
        pv = Image.new("RGB", (FW * cols, FH * rows), (238, 240, 248))
        for j, i in enumerate(pick):
            tile = Image.new("RGBA", (FW, FH), (238, 240, 248, 255))
            tile.alpha_composite(allf[i][0])
            pv.paste(tile.convert("RGB"), ((j % cols) * FW, (j // cols) * FH))
        pv.save(os.path.join(outdir, "fisher_preview.png"))
        fp = sheet(fishf, 4)
        bg = Image.new("RGBA", fp.size, (238, 240, 248, 255)); bg.alpha_composite(fp); bg.convert("RGB").save(os.path.join(outdir, "fish_preview.png"))
    print(len(allf), "frames", FW, FH, os.path.getsize(os.path.join(outdir, "fisher_sheet.png")) // 1024, "KB")

"""Arm rig for the head-scratch: cuts the man's near arm into two pieces and poses them."""
import math
import numpy as np
from PIL import Image, ImageDraw
from scipy import ndimage as ndi

ARM = [(598, 246), (620, 250), (645, 262), (665, 282), (668, 300), (666, 330), (668, 365), (680, 372), (692, 395), (690, 415),
       (675, 430), (640, 432), (612, 428), (608, 400), (600, 383), (580, 360), (574, 330), (576, 300), (585, 270)]
SLEEVE = [(540, 200), (730, 200), (730, 300), (668, 300), (665, 282), (645, 262), (620, 250), (598, 246), (540, 246)]
S0, E0, H0 = (625.0, 268.0), (630.0, 340.0), (650.0, 402.0)     # shoulder, elbow, hand in the source
CUT = 342
SLV = [(560, 180), (720, 180), (720, 300), (668, 300), (665, 282), (645, 262), (620, 250), (598, 246), (560, 246)]
SLV_X = 700
SLV_F = 0.92
FILL = [(640, 196), (704, 186), (704, 296), (668, 298), (650, 270), (636, 240)]


def _mask(size, poly, y0=None, y1=None, feather=0):
    m = Image.new("L", size, 0)
    ImageDraw.Draw(m).polygon(poly, fill=255)
    a = np.array(m)
    if y0 is not None:
        a[:y0] = 0
    if y1 is not None:
        a[y1:] = 0
    return a


def _piece(man, a):
    arr = np.array(man).copy()
    alpha = arr[..., 3].astype(np.float32) * (a / 255.0)
    fg = alpha > 8
    idx = ndi.distance_transform_edt(~fg, return_distances=False, return_indices=True)
    rgb = arr[..., :3][idx[0], idx[1]]
    return Image.fromarray(np.dstack([rgb, alpha]).clip(0, 255).astype(np.uint8), "RGBA")


def cut(man):
    sz = man.size
    arm = _mask(sz, ARM)
    arr = np.array(man).copy()
    big = ndi.binary_dilation(arm > 0, iterations=4)
    big[:, 690:] &= False                      # never touch the belly side
    big[:240] = False
    arr[..., 3] = np.where(big, 0, arr[..., 3])
    base = Image.fromarray(arr, "RGBA")
    bd = ImageDraw.Draw(base)
    bd.line([(668, 296), (666, 330), (668, 365), (680, 372), (693, 395)], fill=(150, 52, 40, 255), width=4, joint="curve")
    upper = _piece(man, _mask(sz, ARM, None, CUT + 4))
    fore = _piece(man, _mask(sz, ARM, CUT - 4, None))
    jm = Image.new('L', sz, 0); ImageDraw.Draw(jm).ellipse([E0[0] - 46, E0[1] - 46, E0[0] + 46, E0[1] + 46], fill=255)
    joint = _piece(man, (np.array(jm) * (arm / 255.0)).astype(np.uint8))
    # the shirt sleeve is its own piece: it is lifted off the body, the gap is filled with shirt, and it swings along with the arm
    sm = _mask(sz, SLV)
    sm = np.where(ndi.gaussian_filter(sm.astype(np.float32), 1.2) > 100, ndi.gaussian_filter(sm.astype(np.float32), 1.2), 0)
    fx = np.arange(sz[0])[None, :]
    sm = (sm * np.clip((SLV_X - fx) / 14.0, 0, 1)).astype(np.uint8)          # soft right edge
    sleeve = _piece(base, sm)
    barr = np.array(base).copy()
    barr[..., 3] = (barr[..., 3] * (1 - sm / 255.0)).astype(np.uint8)
    hole = _mask(sz, FILL) > 0
    col = barr[:, SLV_X + 4, :]                                                # shirt colour just right of the sleeve, row by row
    barr[hole] = np.where(hole[..., None], col[:, None, :].repeat(sz[0], 1), barr)[hole]
    barr[..., 3][hole] = 255
    base2 = Image.fromarray(barr, "RGBA")
    return base2, upper, fore, sleeve, joint


def _xf(img, pivot, ang_deg, sc, dst, sl=1.0):
    """rotate (+ = clockwise on screen) and scale about pivot, then move the pivot to dst"""
    th = math.radians(ang_deg)
    c, s = math.cos(th), math.sin(th)
    # forward: p' = dst + sc*R(p - pivot); R rotates clockwise on screen (y down): [c -s; s c]
    def inv(X, Y):
        a, b = (X - dst[0]) / sc, (Y - dst[1]) / sc
        return pivot[0] + c * a + s * b, pivot[1] + (-s * a + c * b) / sl
    x0, y0 = inv(0, 0); x1, y1 = inv(1, 0); x2, y2 = inv(0, 1)
    arr = np.array(img).astype(np.float32)
    arr[..., :3] *= arr[..., 3:4] / 255.0
    pm = Image.fromarray(arr.clip(0, 255).astype(np.uint8), "RGBA")
    d = pm.transform(img.size, Image.AFFINE, (x1 - x0, x2 - x0, x0, y1 - y0, y2 - y0, y0), Image.BICUBIC)
    a = np.array(d).astype(np.float32)
    al = a[..., 3:4]
    a[..., :3] = np.where(al > 0, a[..., :3] * 255.0 / np.maximum(al, 1), 0)
    return Image.fromarray(a.clip(0, 255).astype(np.uint8), "RGBA")


def ik(S, l1, l2, T, sign=1):
    dx, dy = T[0] - S[0], T[1] - S[1]
    d = min(math.hypot(dx, dy), l1 + l2 - 0.5)
    d = max(d, abs(l1 - l2) + 0.5)
    a = math.atan2(dy, dx)
    cosb = (l1 * l1 + d * d - l2 * l2) / (2 * l1 * d)
    b = math.acos(max(-1, min(1, cosb)))
    th1 = a + sign * b
    E = (S[0] + l1 * math.cos(th1), S[1] + l1 * math.sin(th1))
    th2 = math.atan2(T[1] - E[1], T[0] - E[0]) if d < l1 + l2 - 0.6 else th1
    return E, th1, th2


TARGETS = {"head": (698.0, 160.0), "belly": (800.0, 372.0)}


def _wrap(a):
    return (a + math.pi) % (2 * math.pi) - math.pi


def _solve(T, l1, l2):
    """joint angles that put the hand on T; the elbow stays on the outer (left) side"""
    best = None
    for sg in (1, -1):
        E, th1, th2 = ik(S0, l1, l2, T, sg)
        if best is None or E[0] < best[0][0]:
            best = (E, th1, th2)
    return best[1], best[2]


def pose(parts, kind, k, rub=0.0):
    """kind: 'head' | 'belly'; k 0..1 = how far the arm has gone (0 = hanging); rub -1..1 = the scratching motion."""
    base, upper, fore, sleeve, joint = parts
    out = base.copy()
    if k <= 0.001:
        out.alpha_composite(upper); out.alpha_composite(fore); out.alpha_composite(joint); out.alpha_composite(sleeve)
        return out
    l1, l2 = math.dist(S0, E0), math.dist(E0, H0)
    a0 = math.atan2(E0[1] - S0[1], E0[0] - S0[0]); b0 = math.atan2(H0[1] - E0[1], H0[0] - E0[0])
    T = TARGETS[kind]
    stretch = max(1.0, min(1.5, math.dist(S0, T) / (l1 + l2) * 1.03))          # the cartoon arm grows a little to reach the belly
    t1, t2 = _solve(T, l1 * stretch, l2 * stretch)
    d1, d2 = _wrap(t1 - a0), _wrap(t2 - b0)
    wob1, wob2 = (math.radians(3), math.radians(12)) if kind == "head" else (math.radians(7), math.radians(16))
    sl = 1 + (stretch - 1) * k
    th1 = a0 + d1 * k + rub * wob1 * k
    th2 = b0 + d2 * k + rub * wob2 * k
    E = (S0[0] + l1 * sl * math.cos(th1), S0[1] + l1 * sl * math.sin(th1))
    up = _xf(upper, S0, math.degrees(th1 - a0), 1.0, S0, sl)
    fo = _xf(fore, E0, math.degrees(th2 - b0), 1.0, E, sl)
    jt = _xf(joint, E0, math.degrees((th1 - a0 + th2 - b0) / 2), 1.0, E)
    sv = _xf(sleeve, S0, math.degrees(th1 - a0) * SLV_F, 1.0, S0)
    out.alpha_composite(up)
    out.alpha_composite(fo)
    out.alpha_composite(jt)
    out.alpha_composite(sv)
    return out

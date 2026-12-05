"""An original, jolly pot-bellied man on the edge of a rugged natural ice wall. y=0 is the water (bar),
the snowy top of the wall is y=TOP."""
import math, random
from rig import *

TOP = -40.0
WALL_X0 = -39.0
SNOW = (248, 251, 255)
SKIN, SKIN_D, SKIN_L = (247, 208, 164), (214, 128, 98), (255, 230, 200)
RIM = (205, 112, 84)
HAIR, HAIR_D, HAIR_L = (92, 46, 42), (58, 28, 30), (140, 78, 66)
SHIRT, SHIRT_D = (248, 248, 252), (196, 204, 222)
SHORTS, SHORTS_D = (150, 196, 236), (104, 150, 204)
TANK, TANK_D, TANK_S = (250, 250, 252), (200, 208, 226), (226, 70, 84)
SHOE, SHOE_D = (96, 106, 126), (66, 74, 92)
NOSEC, BLUSHC = (232, 96, 92), (240, 140, 124)
WHITE_ = (255, 255, 255)
GOLD = (250, 200, 60)
BAND = (60, 120, 220)
CREAM = (250, 240, 214)


# ------------------------------------------------------------------ ice wall
def _edge(y):
    return (WALL_X0 + 3.4 * math.sin(y * 0.17 + 0.7) + 2.2 * math.sin(y * 0.43 + 2.1) + 1.2 * math.sin(y * 0.97)
            + (-3.6 if -40 < y < -33 else 0) + (2.6 if -26 < y < -14 else 0) + (-2.0 if -8 < y < 4 else 0) + (1.4 if y > 6 else 0))


def _mixc(a, b, t):
    return tuple(int(a[i] + (b[i] - a[i]) * t) for i in range(3))


def wall(c):
    rnd = random.Random(11)
    x1 = 124.0
    yb = 20.0
    # base: vertical gradient, bright at the top, deep blue towards the water
    n = 24
    for i in range(n):
        ya, yc = TOP + (yb - TOP) * i / n, TOP + (yb - TOP) * (i + 1) / n + 0.4
        col = _mixc((208, 234, 250), (104, 158, 204), (i / (n - 1)) ** 0.9)
        c.poly([(_edge(ya), ya), (x1, ya), (x1, yc), (_edge(yc), yc)], col, ol=None)
    # mottled facets, big and small, irregular
    for k in range(34):
        cx_ = rnd.uniform(WALL_X0 + 2, WALL_X0 + 112)
        cy_ = rnd.uniform(TOP + 4, 16)
        rr = rnd.uniform(5, 15)
        pts = []
        m = rnd.randint(5, 8)
        for j in range(m):
            ang = j / m * 2 * math.pi + rnd.uniform(-0.3, 0.3)
            pts.append((cx_ + math.cos(ang) * rr * rnd.uniform(0.5, 1.2), cy_ + math.sin(ang) * rr * rnd.uniform(0.3, 0.8)))
        light = rnd.random() < 0.5
        col = (236, 248, 255) if light else (74, 132, 186)
        a_ = rnd.randint(60, 110) if light else rnd.randint(50, 90)
        c.layer_alpha(lambda cc, pts=pts, col=col: cc.poly(pts, col, ol=None), a_)
    # shadow beneath the overhanging lip
    c.layer_alpha(lambda cc: cc.poly([(_edge(TOP + 4), TOP + 4), (x1, TOP + 4), (x1, TOP + 13), (_edge(TOP + 13), TOP + 13)], (60, 112, 170), ol=None), 80)
    # fissures that wander (never straight)
    for k in range(8):
        xx = WALL_X0 + 5 + k * 13 + rnd.uniform(-3, 3)
        yy = TOP + 5 + rnd.uniform(0, 8)
        pts = [(xx, yy)]
        for _ in range(rnd.randint(3, 5)):
            xx += rnd.uniform(-2.8, 2.8)
            yy += rnd.uniform(4, 9)
            pts.append((xx, yy))
            if rnd.random() < 0.3:
                c.line([(xx, yy), (xx + rnd.uniform(-5, 5), yy + rnd.uniform(2, 5))], 0.4, (70, 120, 176))
        c.line(pts, 0.8, (66, 116, 172))
        c.line([(p[0] + 0.9, p[1]) for p in pts], 0.35, (230, 246, 255))
    for k in range(16):  # sparkles / chips
        cx_, cy_ = rnd.uniform(WALL_X0 + 3, WALL_X0 + 112), rnd.uniform(TOP + 5, 14)
        s_ = rnd.uniform(0.7, 1.8)
        c.poly([(cx_, cy_ - s_), (cx_ + s_ * 0.7, cy_), (cx_, cy_ + s_ * 1.2), (cx_ - s_ * 0.7, cy_)], (244, 252, 255), ol=None)
    # outline of the face
    ep = [(_edge(y), y) for y in [TOP + i * 2.0 for i in range(0, 31)]]
    c.line(ep, 1.3, INK)
    c.line([(p[0] + 1.3, p[1]) for p in ep], 0.9, (236, 248, 255))   # bright rim light on the lit side
    # snow ledges on the bulges
    for ly, ln in ((-28.0, 12), (-17.0, 9), (-5.0, 11)):
        lx = _edge(ly) - 0.4
        pts = [(lx - 1.0, ly - 1.6), (lx + 3, ly - 3.0), (lx + ln * 0.5, ly - 2.2), (lx + ln, ly - 0.2), (lx + ln * 0.6, ly + 1.4), (lx + 2, ly + 1.0), (lx - 1.8, ly + 0.2)]
        c.poly(pts, SNOW, ow=0.9)
        c.line([(lx + 2, ly + 0.9), (lx + ln * 0.5, ly + 0.5)], 0.4, (190, 216, 238))
    # snow cap: soft humps, cornice hanging over the edge
    e0 = _edge(TOP + 3)
    cap = [(e0 - 4.4, TOP + 3.4), (e0 - 5.0, TOP - 1.2), (WALL_X0 - 1, TOP - 3.2)]
    x = WALL_X0 + 2
    while x < x1:
        cap.append((x, TOP - 2.6 - 1.3 * abs(math.sin(x * 0.19 + 1))))
        x += 4.0
    cap += [(x1, TOP - 1.0), (x1, TOP + 4.0)]
    xx = x1
    drips = []
    while xx > e0 - 4.0:
        drips.append((xx, TOP + 3.6 + 1.5 * abs(math.sin(xx * 0.43)) + (2.4 if int(xx) % 7 == 0 else 0)))
        xx -= 3.0
    c.poly(cap + drips, SNOW, ow=1.3)
    for dx, ln in ((-1.5, 10.0), (6.0, 5.0), (15.0, 8.0), (29.0, 4.0)):
        bx = e0 + dx
        by = TOP + 5.0
        c.poly([(bx - 1.5, by - 1.4), (bx + 1.6, by - 1.4), (bx + 0.3, by + ln)], (226, 246, 255), ow=0.7)
    # powder at the foot, in drifts
    c.poly([(WALL_X0 - 4, 21), (WALL_X0 + 1, 12.5), (WALL_X0 + 9, 14.5), (WALL_X0 + 22, 11), (WALL_X0 + 38, 15), (WALL_X0 + 56, 21)], SNOW, ow=1.0)


def mist(c):
    c.layer_alpha(lambda cc: [cc.disc(x, 12 + dy, r, (240, 248, 255), ol=None) for x, dy, r in
                              ((-33, 0, 9), (-22, 3, 11), (-8, 1, 9), (6, 4, 12), (22, 2, 10), (-42, 5, 7))], 120)


# ------------------------------------------------------------------ the man
def ellpts(cx, cy, rx, ry, n=28, a0=0.0):
    return [(cx + math.cos(a0 + i / n * 2 * math.pi) * rx, cy + math.sin(a0 + i / n * 2 * math.pi) * ry) for i in range(n)]


def walk_gust(walk, amp):
    return 0.0 if walk is None else amp * math.sin(walk * 2)


W0 = 4.188790204786391   # loop frequency (1.5 s)

PALE, PALE_D, PALE_L = (244, 206, 172), (206, 140, 112), (255, 232, 208)
COAT, COAT_D, COAT_L = (146, 106, 66), (104, 72, 44), (176, 134, 88)
TROU_, TROU_D_ = (92, 100, 118), (66, 72, 90)
WHAIR, WHAIR_D = (240, 240, 244), (176, 180, 192)
WOOD, WOOD_D = (150, 98, 56), (104, 64, 34)
SCARFR, SCARFR_D = (206, 60, 72), (150, 38, 52)
BOOT_, BOOT_D_ = (96, 66, 44), (64, 42, 28)


def draw_man(c, P):
    """A hunched, grumpy-sweet old man with wild white hair and a walking stick.
    P: X, face (+1 left, -1 right, cos for turns), t, walk, amp, bob, lean, tilt, bliss, blink, brow, hands
    ('belt' front, 'pat'/'hips' hand on the back, 'swing', 'up' thumbs up), thumb, jig (shiver), breath, notes,
    mouth, look, hat (head bob), tap (cane tap phase)."""
    X, face = P["X"], P["face"]
    F = -face
    t = P["t"]
    bob = P.get("bob", 0.0)
    lean = P.get("lean", 0.0)
    walk = P.get("walk")
    amp = P.get("amp", 0.0)
    jig = P.get("jig", 0.0)
    HUNCH = 9.0

    def W(lx, ly, k=1.0):
        h = max(0.0, (-ly - 6.0)) / 34.0
        fwd = HUNCH * h ** 1.55 + lean * k * max(0, -ly - 10) / 30.0
        return (X + F * (lx + fwd) + jig * 0.35 * math.sin(t * 52) * h, TOP + ly + bob * (1 if ly < -8 else 0.3))

    def Ws(pts, k=1.0):
        return [W(x, y, k) for x, y in pts]

    # ---------------- legs / boots
    if walk is not None:
        f1 = (4.0 * math.sin(walk), max(0, math.cos(walk)) * 2.6)
        f2 = (4.0 * math.sin(walk + math.pi), max(0, math.cos(walk + math.pi)) * 2.6)
    else:
        f1, f2 = (3.0, 0), (-3.0, 0)
    for (fx, lift), far in ((f2, True), (f1, False)):
        tc, bc = (TROU_D_, BOOT_D_) if far else (TROU_, BOOT_)
        c.cap(W(fx * 0.4, -15.0), W(fx - 0.2, -5.4 - lift), 4.2, tc, ow=0.9)
        c.poly(Ws([(fx - 3.4, -5.6 - lift), (fx + 1.4, -5.8 - lift), (fx + 3.0, -3.6 - lift), (fx + 7.2, -2.6 - lift), (fx + 7.6, -0.2 - lift), (fx - 3.8, -0.2 - lift)]), bc, ow=1.0)
        c.poly(Ws([(fx - 3.8, -1.2 - lift), (fx + 7.6, -1.2 - lift), (fx + 7.6, -0.2 - lift), (fx - 3.8, -0.2 - lift)]), INK, ol=None)
        c.cap(W(fx - 0.2, -6.4 - lift), W(fx - 0.2, -5.0 - lift), 4.6, (214, 214, 224), ow=0.6)  # sagging socks

    # ---------------- far arm (behind the body)
    hands = P.get("hands", "belt")
    sw = math.sin(walk) if walk is not None else 0
    sh_far = W(-2.0, -30.5)
    if hands == "swing":
        hf = W(-4 + 5.0 * sw, -17.0)
    elif hands in ("pat", "hips"):
        hf = W(-9.6, -21.5)
    elif hands == "up":
        hf = W(8.0, -38.0)
    else:
        hf = W(9.4, -15.0)
    e, h = ik(sh_far, hf, 8.0, 8.0, False)
    c.cap(sh_far, e, 4.4, COAT_D, ow=0.8)
    c.cap(e, h, 4.0, COAT_D, ow=0.8)
    c.disc(*h, 2.5, PALE_D if False else (226, 178, 148), ow=0.8)

    # ---------------- scarf tail (behind)
    sc = P.get("scarf", t * 8.377580409572781)
    wob = 2.2 * math.sin(sc) + 0.8 * walk_gust(walk, amp)
    cl = [(-3.0 - i * 3.0, -30.6 + wob * (i / 6.0) ** 1.4 * 1.2 + 1.4 * math.sin(i * 0.9 + sc) * (i / 6.0) + i * 0.35) for i in range(0, 8)]
    up = [W(x, y - 1.8 + 0.12 * i) for i, (x, y) in enumerate(cl)]
    dn = [W(x, y + 1.8 - 0.12 * i) for i, (x, y) in enumerate(cl)]
    c.poly(up + dn[::-1], SCARFR, ow=1.1)
    for i in (2, 4):
        c.line([up[i], dn[i]], 0.8, SCARFR_D)

    # ---------------- coat: hump, narrow chest, flared skirts
    br_ = 0.5 * math.sin(t * W0) * (1 + jig)
    hump = ellpts(-3.4, -28.4, 9.6, 8.4, 24)
    chest = ellpts(2.6, -24.0, 8.6 + br_ * 0.3, 10.6, 26)
    skirt = [(-9.6, -19), (9.6, -19), (12.4, -10.4), (8.6, -8.4), (4.0, -9.6), (0, -8.0), (-4.4, -9.6), (-8.6, -8.2), (-12.2, -10.6)]
    c.blob([Ws(hump), Ws(chest), Ws(skirt)], COAT, ow=1.35)
    c.line(Ws([(1.4, -32.0), (3.4, -24.0), (2.0, -12.0)]), 0.8, COAT_D)                 # front opening
    for by in (-26.0, -20.0, -14.4):
        c.disc(*W(5.0, by), 0.9, WOOD_D, ow=0.4)
    c.poly(Ws([(7.2, -17.6), (11.2, -17.4), (11.4, -13.0), (7.4, -13.2)]), COAT_L, ow=0.6)     # patch pocket
    c.line(Ws([(8.2, -16.2), (10.4, -16.2)]), 0.4, COAT_D)
    c.line(Ws([(-10.0, -12.6), (-4, -11.0), (0, -12.4), (6, -11.0), (11.0, -12.6)]), 0.6, COAT_D)
    c.poly(Ws([(-7.8, -26), (-4.4, -22), (-3.8, -16), (-9.4, -17.4)]), COAT_D, ol=None)         # shade on the hump
    # scarf wrapped round the neck
    c.ell(*W(2.0, -33.4), 6.8, 3.0, -0.2, SCARFR, ow=1.0)
    c.line(Ws([(-2.0, -34.2), (6.0, -32.6)]), 0.6, SCARFR_D)

    # ---------------- near arm holding the cane
    grip = W(12.4, -21.0)
    step = 0.0
    tip = (12.8, 0.0)
    if walk is not None:
        step = max(0.0, math.sin(walk * 1.0)) * 4.0
        tip = (12.6 + 3.2 * math.sin(walk + 0.4), -step)
    tp = P.get("tap")
    if tp is not None:
        tip = (12.8, -max(0.0, math.sin(tp * 2 * math.pi * 2)) * 2.4)
    tipw = W(tip[0], tip[1], 0.0)
    # the stick: a crook handle on a straight shaft
    top = (12.8, -23.0)
    c.cap(W(*tip, 0.0), W(top[0], top[1] + 1.0), 2.0, WOOD, ow=0.9)
    crook = [W(top[0] - 0.0, top[1] - 1.4)] + [W(top[0] + 3.0 - 3.0 * math.cos(a / 6 * math.pi), top[1] - 1.4 - 3.0 * math.sin(a / 6 * math.pi)) for a in range(0, 7)]
    for i in range(len(crook) - 1):
        c.cap(crook[i], crook[i + 1], 2.0, WOOD, ow=0.9)
    sh = W(1.0, -31.0)
    e, h = ik(sh, grip, 8.4, 8.2, False)
    c.cap(sh, e, 5.0, COAT, ow=1.0)
    c.cap(e, h, 4.4, COAT, ow=1.0)
    c.disc(*h, 2.9, (236, 190, 156), ow=0.9)
    for i in range(3):
        c.line([(h[0] + F * (0.8 + i * 0.7), h[1] - 1.0), (h[0] + F * (1.0 + i * 0.7), h[1] + 1.2)], 0.3, PALE_D)

    # ---------------- head (rotates about the neck)
    tilt = P.get("tilt", 0.0)
    nk = (2.4, -34.4)
    ct, st = math.cos(tilt), math.sin(tilt)

    def H(lx, ly, k=1.0):
        dx, dy = lx - nk[0], ly - nk[1]
        return W(nk[0] + dx * ct - dy * st, nk[1] + dx * st + dy * ct, k)

    def Hs(pts):
        return [H(x, y) for x, y in pts]

    hb = P.get("hat", 0.0)
    # wild white hair behind and below the bald dome: long wispy strands
    wind = 1.6 * math.sin(t * W0) + 1.0 * math.sin(t * W0 * 2 + 1)
    strands = [((-5.8, -42), (-12, -40), (-17.4 + wind, -37.4)), ((-6.6, -45), (-13, -45), (-19 + wind, -43.4)), ((-6.0, -48), (-12.4, -50), (-17.6 + wind, -52)),
               ((-3.4, -50.6), (-8, -55), (-11.6 + wind, -58.4)), ((0.6, -52), (-1.4, -58), (-3.0 + wind * 0.6, -62.0)), ((4.0, -51.8), (4.6, -57), (3.6 + wind * 0.5, -60.4)),
               ((-5.4, -39.6), (-10.4, -35.4), (-14.6 + wind, -32.0))]
    for (p0, p1, p2) in strands:
        pts = [H(*p0)] + [H((1 - u) ** 2 * p0[0] + 2 * (1 - u) * u * p1[0] + u * u * p2[0], (1 - u) ** 2 * p0[1] + 2 * (1 - u) * u * p1[1] + u * u * p2[1] + hb) for u in (0.33, 0.66, 1.0)]
        for pas in (0, 1):
            for i in range(3):
                wd = max(0.8, 2.3 - i * 0.7)
                c.cap(pts[i], pts[i + 1], wd + (1.1 if pas == 0 else 0.0), INK if pas == 0 else WHAIR, ol=None)
    c.poly(Hs(ellpts(-4.0, -44.0 + hb, 5.0, 7.4, 16)), WHAIR, ow=1.0)        # the bushy fringe above the ear
    # head: long face with a sagging chin
    c.blob([Hs(ellpts(2.8, -44.2, 10.8, 10.4, 30)), Hs(ellpts(6.4, -37.6, 6.0, 4.6, 16))], PALE, ow=1.35)
    c.layer_alpha(lambda cc: cc.poly(Hs(ellpts(0.4, -51.0 + hb, 7.4, 2.8, 16)), (255, 255, 255), ol=None), 170)  # shine on the bald top
    # ear (big)
    c.ell(*H(-5.8, -43.6), 2.6, 4.2, 0, PALE, ow=1.0)
    c.line(Hs([(-6.2, -45.4), (-5.2, -41.6)]), 0.45, PALE_D)
    # cheeks and age spots
    c.layer_alpha(lambda cc: cc.disc(*H(3.4, -39.6), 2.8, (240, 150, 132), ol=None), 140)
    for dx, dy in ((-0.4, -47.2), (1.4, -46.4), (-1.6, -45.0)):
        c.disc(*H(dx, dy), 0.35, PALE_D, ol=None)
    # eye behind round glasses
    bliss, blink, look = P.get("bliss", 0.0), P.get("blink", False), P.get("look", 0.0)
    ex, ey = 6.6, -44.6
    if bliss > 0.5 or blink:
        c.line([H(ex - 2.6, ey + 0.6), H(ex, ey - 1.6), H(ex + 2.6, ey + 0.6)], 0.95, INK)
    else:
        c.ell(*H(ex, ey), 2.8, 3.1, 0, WHITE_, ow=0.8)
        c.disc(*H(ex + 1.0 + look * 0.8, ey + 0.5), 1.3, INK, ol=None)
        c.disc(*H(ex + 1.5 + look * 0.8, ey - 0.1), 0.45, (255, 255, 255), ol=None)
    c.ring(*H(ex, ey), 4.3, 0.7, (96, 70, 48)) if hasattr(c, "ring") else c.disc(*H(ex, ey), 0.01, (0, 0, 0), ol=None)
    c.line(Hs([(ex - 4.3, ey - 0.4), (-5.0, ey - 0.2)]), 0.55, (96, 70, 48))
    # big bushy white eyebrow
    bt = P.get("brow", 0.0)
    c.poly(Hs([(ex - 5.2, ey - 4.8 + bt * 0.5), (ex - 1.6, ey - 8.6 - bt), (ex + 2.6, ey - 9.6 - bt), (ex + 6.2, ey - 7.8), (ex + 3.6, ey - 6.6 - bt * 0.5), (ex - 0.4, ey - 6.4), (ex - 3.6, ey - 3.6)]), WHAIR, ow=0.9)
    # large bulbous nose with a drip of cold
    c.blob([Hs(ellpts(13.2, -40.6, 3.8, 3.5, 16)), Hs(ellpts(11.0, -42.2, 3.0, 3.4, 14))], (240, 150, 140), ow=1.2)
    c.disc(*H(14.8, -42.2), 1.0, (255, 214, 206), ol=None)
    c.disc(*H(15.2, -37.0 + 0.8 * math.sin(t * W0)), 0.7, (200, 230, 250), ol=(120, 160, 200, 255), ow=0.3)
    # wrinkles and bags
    c.line(Hs([(ex - 2.8, ey + 3.8), (ex, ey + 4.8), (ex + 2.8, ey + 4.2)]), 0.5, PALE_D)
    c.line(Hs([(0.0, -40.4), (2.4, -38.2)]), 0.5, PALE_D)
    c.line(Hs([(-2.0, -48.6), (3.0, -49.4), (7.0, -48.8)]), 0.4, PALE_D)
    # mouth: toothless grin / grumble; stubble
    mo = P.get("mouth", 0.0)
    if mo > 0.5:
        c.poly(Hs([(7.0, -35.6), (12.4, -36.2), (11.6, -32.6), (8.8, -32.0)]), (126, 40, 50), ow=0.9)
        c.poly(Hs([(8.2, -35.2), (11.4, -35.7), (11.2, -34.6), (8.6, -34.4)]), (255, 190, 190), ol=None)
    else:
        c.line(Hs([(6.6, -35.2), (9.4, -34.2), (12.4, -35.6)]), 1.0, (150, 70, 70))
    for i in range(9):
        c.disc(*H(5.0 + (i % 3) * 2.2, -33.4 + (i // 3) * 1.4), 0.28, WHAIR_D, ol=None)
    c.line(Hs([(5.0, -37.2), (6.4, -36.4)]), 0.4, PALE_D)

    # ---------------- effects
    br = P.get("breath")
    if br is not None:
        for i in range(2):
            u = (br + i * 0.5) % 1
            bx, by = 18.0 + 9 * u, -38.0 - 8 * u
            r = 1.6 + 3.8 * u
            a = int(220 * (1 - u) ** 1.4 * min(1, u * 8))
            c.layer_alpha(lambda cc, bx=bx, by=by, r=r: cc.disc(*H(bx, by), r, (250, 252, 255), ol=(176, 196, 220, 255), ow=0.5), a)
    for i, (nx, ny, u) in enumerate(P.get("notes", [])):
        c.layer_alpha(lambda cc, nx=nx, ny=ny: (cc.disc(*W(nx, ny), 2.3, (240, 90, 150), ol=INK, ow=0.5),
                                                  cc.cap(W(nx + 2.1, ny), W(nx + 2.1, ny - 8), 1.1, (240, 90, 150), ol=INK, ow=0.4),
                                                  cc.cap(W(nx + 2.1, ny - 8), W(nx + 5.4, ny - 5.6), 1.1, (240, 90, 150), ol=INK, ow=0.4)), int(235 * (1 - u)))
    return dict(src=W(10.4, -11.0), head=H(0, -44))

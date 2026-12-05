"""The .Xboot fisherman: a funny old fisherman with a pipe, a big moustache and a yellow raincoat.
Scene units: x grows to the right, y grows down, y=0 is the dock; the chair is at x=0."""
import math
from rig import *

YEL, YEL_D, YEL_L = (247, 201, 40), (218, 158, 22), (255, 232, 110)
SKIN, NOSE, BLUSH = (244, 178, 132), (238, 118, 108), (240, 120, 120)
PANTS, PANTS_D = (140, 138, 72), (110, 108, 52)
BOOT, BOOT_L = (72, 70, 38), (120, 116, 70)
HAT, HAT_D = (201, 178, 60), (130, 104, 30)
WHITE = (250, 248, 242)
ROD, ROD_D = (176, 52, 36), (120, 30, 22)
WOOD, WOOD_D, WOOD_L = (186, 128, 66), (122, 78, 34), (222, 170, 108)
STEEL = (176, 184, 200)
ORANGE, ORANGE_L, ORANGE_D = (255, 138, 40), (255, 196, 110), (226, 96, 22)
SWEAT = (120, 206, 255)

DOCK_X0 = -38


def dock(c):
    for x in (-24, 104):  # posts
        c.poly([(x - 3, 3), (x + 3, 3), (x + 3, 14), (x - 3, 14)], WOOD_D)
    c.poly([(DOCK_X0, 0), (130, 0), (130, 6), (DOCK_X0, 6)], WOOD)
    c.poly([(DOCK_X0, 0), (130, 0), (130, 2.2), (DOCK_X0, 2.2)], WOOD_L, ol=None)
    x = DOCK_X0 + 14
    while x < 130:
        c.line([(x, 0.3), (x, 5.8)], 0.7, WOOD_D)
        x += 14


def chair(c):
    L = lambda a, b, w, col: c.cap(a, b, w, col, ow=0.9)
    L((10.5, -15), (10.8, -43), 3.0, WOOD_D)           # back post
    L((17, -15), (17.3, -42), 3.0, WOOD)
    L((10.8, -40.5), (17.3, -40), 2.8, WOOD)           # top rail
    L((11, -27), (17, -24), 2.4, WOOD_D)               # crooked lower rail
    L((13.3, -38), (13.4, -29), 2.0, WOOD_L)           # slat
    L((15.5, -38), (15.8, -33), 2.0, WOOD_L)           # broken slat
    L((-11, -15), (17, -15), 4.2, WOOD)                # seat
    c.line([(-3, -16.5), (-1, -14), (-2.6, -13.2)], 0.9, WOOD_D)  # crack
    L((14, -13), (15, 0), 2.8, WOOD_D)
    L((-8.8, -13), (-9.8, 0), 2.8, WOOD)
    L((8, -13), (8.3, -7), 2.6, WOOD_D)                # snapped leg
    L((9.8, -3.6), (10.6, 0), 2.4, WOOD_D)
    c.poly([(5.6, -5), (7.2, -8.6), (9.2, -5.4)], WOOD_L, ow=0.7)
    c.disc(14.6, -15.2, 0.9, STEEL, ow=0.5)


def bucket(c, cx, bot, hand=None, fish_in=None):
    h = 14
    top = bot - h
    tw, bw = 8.6, 6.2
    if hand is not None:
        c.line([(cx - tw + 1, top), hand], 1.1, STEEL)
        c.line([(cx + tw - 1, top), hand], 1.1, STEEL)
    c.poly([(cx - tw, top), (cx + tw, top), (cx + bw, bot), (cx - bw, bot)], WOOD)
    for i in (-2, -1, 0, 1, 2):
        f = i / 2.6
        c.line([(cx + f * tw, top + 1.2), (cx + f * bw, bot - 0.8)], 0.55, WOOD_D)
    for f in (0.2, 0.74):
        w = lerp(tw, bw, f) + 0.2
        c.cap((cx - w, top + h * f), (cx + w, top + h * f), 1.7, STEEL, ow=0.6)
    c.cap((cx - tw - 0.3, top), (cx + tw + 0.3, top), 2.2, WOOD_L, ow=0.7)


def fish(c, cx, cy, ang, wag, k, mouth_open=0.5, eye_roll=0.0, sc=1.0, fright=1.0):
    """Cartoon fish heading +x (toward the fisherman); returns (mouth point, scale).
    A silly fish with buck teeth and googly eyes."""
    ca, sa = math.cos(ang), math.sin(ang)
    T = lambda x, y: (cx + (x * ca - y * sa) * sc, cy + (x * sa + y * ca) * sc)
    cw, sw = math.cos(wag), math.sin(wag)

    def tp(x, y):
        x += 12
        return T(-12 + x * cw - y * sw, x * sw + y * cw)

    # tail: big fan with a curl and stripes
    tail = [tp(-11, -2.4)] + [tp(lerp(-11, -31, t), -lerp(2, 15, t) - 4 * math.sin(t * math.pi)) for t in [i / 8 for i in range(9)]]
    tail += [tp(lerp(-31, -22, math.sin(t * math.pi / 2)), lerp(-15, 0, t)) for t in [i / 5 for i in range(1, 6)]]
    tail += [tp(lerp(-22, -31, math.sin(t * math.pi / 2)), lerp(0, 15, t)) for t in [i / 5 for i in range(1, 6)]]
    tail += [tp(lerp(-31, -11, t), lerp(15, 2, t) + 4 * math.sin((1 - t) * math.pi)) for t in [i / 8 for i in range(9)]]
    c.poly(tail, ORANGE_D, ow=1.1)
    for y in (-9, -4.5, 4.5, 9):
        c.line([tp(-14, y * 0.25), tp(-27.5, y * 1.45)], 0.9, ORANGE_L)
    # fins
    c.poly([T(-9, -8.5), T(-4, -16), T(2, -17), T(7, -8.2)], ORANGE_D, ow=1.0)
    c.poly([T(-3, 8), T(5, 8.5), T(-1, 15)], ORANGE_D, ow=1.0)
    # body
    c.ell(*T(0, 0), 15.5 * sc, 10.2 * sc, ang, ORANGE, ow=1.2)
    c.ell(*T(1.5, 4), 12 * sc, 5 * sc, ang, ORANGE_L, ol=None)
    for x in (-8, -3.5, 1):
        c.line([T(x + 1.5, -9), T(x, -3.5)], 1.3 * sc, ORANGE_D)
    c.poly([T(2, 2), T(-5, 4.4), T(-7.6, 9)], ORANGE_D, ow=0.8)  # side fin
    # mouth with the hook inside
    mo = 2.2 + 3.0 * mouth_open
    c.ell(*T(15, 2.8), 2.6 * sc, mo * sc, ang, (110, 30, 30), ow=0.9)
    # buck teeth
    for dx in (-1.5, 1.6):
        c.poly([T(14.2 + dx * 0.3, 0.8 + dx * 0.0), T(17.3 + dx * 0.3, 0.8), T(17.3 + dx * 0.3, 5.8 + mouth_open * 1.2), T(14.2 + dx * 0.3, 5.8 + mouth_open * 1.2)], WHITE, ow=0.7)
    # cheek
    c.disc(*T(5.5, 5.2), 2.3 * sc, (255, 130, 110), ol=None)
    # googly eyes
    ex, ey = T(9, -4.2)
    c.disc(ex, ey, 5.4 * sc, WHITE, ow=1.1)
    px, py = math.cos(eye_roll) * 1.9, math.sin(eye_roll) * 1.9
    c.disc(ex + px * sc, ey + py * sc, 2.5 * sc, INK, ol=None)
    c.disc(ex + (px + 0.9) * sc, ey + (py - 0.9) * sc, 0.9 * sc, WHITE, ol=None)
    # worried brow
    bx0, by0 = T(5.2, -10.2 - fright)
    bx1, by1 = T(12.6, -8.0 - fright * 0.3)
    c.line([(bx0, by0), (bx1, by1)], 1.2 * sc, INK)
    mouth = T(16, 3.2)
    return mouth


def fish_model(c, x, y, **k):
    return fish(c, x, y, **k)


def gaussian_rod_points(butt, tip, bend, n=12):
    dx, dy = tip[0] - butt[0], tip[1] - butt[1]
    d = math.hypot(dx, dy)
    nx, ny = -dy / d, dx / d
    if ny < 0:
        nx, ny = -nx, -ny
    pts = []
    for i in range(n + 1):
        t = i / n
        cb = (t ** 2.2) * bend
        pts.append((lerp(butt[0], tip[0], t) + nx * cb, lerp(butt[1], tip[1], t) + ny * cb))
    return pts


def draw_man(c, P):
    """P: pose dict. Returns dict with the rod tip position."""
    face, ox = P["face"], P["ox"]
    M = lambda x, y: (ox + face * x, y)
    sit, carry, amp, wph, lean = P["sit"], P["carry"], P["amp"], P["wph"], P["lean"]
    strain, crank, t = P["strain"], P["crank"], P["t"]
    bounce = abs(math.sin(wph)) * 1.6 * amp
    hip = (0, lerp(-27, -19, sit) - bounce)
    sh = (hip[0] - 1 + lean, hip[1] - 17)
    head = (sh[0] - 3 + lean * 0.3, sh[1] - 12 + (0.7 * math.sin(crank * 2) if P["reeling"] else 0))

    swing = math.sin(wph) * amp
    liftA = max(0, math.cos(wph)) * 4.5 * amp
    liftB = max(0, -math.cos(wph)) * 4.5 * amp
    footA = (lerp(swing * 9, -14.5, sit), -lerp(liftA, 0, sit))
    footB = (lerp(-swing * 9, -9, sit), -lerp(liftB, 0, sit))
    if P.get("tap"):
        footA = (footA[0], footA[1] - max(0, math.sin(crank * 2)) * 2.4)

    def leg(foot, shade):
        kn, ft = ik(hip, foot, 13.2, 13.2, True)
        col = PANTS_D if shade else PANTS
        c.cap(M(*hip), M(*kn), 10.6, col)
        c.cap(M(*kn), M(ft[0], ft[1] - 5), 9.2, col)
        # boot
        bx, by = ft
        pts = [(bx + 3.6, by - 10), (bx + 3.8, by - 1.2), (bx + 1, by), (bx - 7.5, by), (bx - 10.2, by - 2.6), (bx - 8.2, by - 6), (bx - 3.2, by - 6.8), (bx - 3.2, by - 10)]
        c.poly([M(*q) for q in pts], BOOT)
        c.line([M(bx + 3.4, by - 1.0), M(bx - 9.6, by - 1.0)], 1.0, BOOT_L)
        c.cap(M(bx - 0.5, by - 8), M(bx + 0.8, by - 8), 1.0, BOOT_L, ol=None)

    leg(footB, True)
    # coat: big round belly, flared hem, hood and collar
    tc = (hip[0] - 0.4 + lean * 0.5, hip[1] - 8.5)
    belly = 0.8 * math.sin(crank * 2) if P["reeling"] else 0
    def E(cx, cy, rx, ry, n=26):
        return [M(cx + math.cos(2 * math.pi * i / n) * rx, cy + math.sin(2 * math.pi * i / n) * ry) for i in range(n)]
    hood = E(sh[0] + 6, sh[1] + 1, 6.4, 6.4)
    body = [E(tc[0], tc[1], 12.6, 12.6 + belly * 0.4), E(tc[0] - 5.4, tc[1] + 2, 8.6, 8.8 + belly * 0.3),
            [M(tc[0] - 14, hip[1] + 3), M(tc[0] + 12, hip[1] + 3), M(tc[0] + 11, hip[1] + 7.2), M(tc[0] - 14.4, hip[1] + 7.2)]]
    c.blob([hood], YEL_D)
    c.blob(body, YEL)
    # folds and highlight
    for (a, b, q) in (((-10, 4), (-3, 6.5), -4), ((4, 2), (9, 5), -2)):
        pass
    c.line([M(tc[0] - 11, hip[1] + 1.4), M(tc[0] - 5, hip[1] + 4.6), M(tc[0] + 3, hip[1] + 4.2)], 0.9, YEL_D)
    c.line([M(tc[0] + 6, tc[1] - 4), M(tc[0] + 8.5, tc[1] + 4)], 0.9, YEL_D)
    hl = [M(tc[0] - 9 + math.cos(i / 10 * math.pi) * 2.1, tc[1] - 3.2 + math.sin(i / 10 * math.pi) * 5.2) for i in range(11)]
    c.line(hl, 1.5, YEL_L)
    for i in range(3):  # toggles
        c.disc(*M(tc[0] - 11.2 + i * 0.2, tc[1] - 4 + i * 4.6), 1.05, (120, 80, 20), ol=INK, ow=0.4)
    c.poly([M(sh[0] - 5, sh[1] - 1.5), M(sh[0] + 1, sh[1] - 3), M(sh[0] + 4, sh[1] + 2), M(sh[0] - 6, sh[1] + 3.5)], YEL_D, ow=0.8)  # collar

    leg(footA, False)

    # ---- head
    hx, hy = head
    c.ell(*M(hx + 7.4, hy + 1.2), 2.6, 3.3, 0, SKIN, ow=0.9)        # ear
    c.ell(*M(hx, hy), 10.6, 10.2, 0, SKIN, ow=1.3)                  # head
    c.disc(*M(hx - 11.4, hy + 2.4), 5.0, NOSE, ow=1.2)               # big round nose
    c.disc(*M(hx - 12.8, hy + 0.8), 1.3, (255, 200, 190), ol=None)
    c.disc(*M(hx - 3, hy + 5.4), 3.4, BLUSH, ol=None)
    blink = P.get("blink")
    ex, ey = M(hx - 5, hy - 1.4)
    if blink:
        c.line([M(hx - 7.4, hy - 1.2), M(hx - 2.6, hy - 1.2)], 1.1, INK)
    else:
        c.ell(ex, ey, 2.7, 3.1 - 0.6 * strain, 0, WHITE, ow=0.9)
        c.disc(ex - face * 0.8, ey + 0.4 + strain * 0.3, 1.35, INK, ol=None)
    # bushy brow, angled harder when he strains
    c.poly([M(hx - 9, hy - 5.8 + strain * 2.4), M(hx - 1.4, hy - 7.6 - strain * 0.6), M(hx - 1.0, hy - 5.4 - strain * 0.4), M(hx - 8.8, hy - 3.0 + strain * 1.4)], WHITE, ow=0.8)
    # moustache
    c.blob([[M(hx - 15 + math.cos(i / 12 * 2 * math.pi) * 5.6, hy + 7.4 + math.sin(i / 12 * 2 * math.pi) * 3.1) for i in range(12)],
            [M(hx - 4.6 + math.cos(i / 12 * 2 * math.pi) * 6.0, hy + 8.0 + math.sin(i / 12 * 2 * math.pi) * 3.4) for i in range(12)],
            [M(hx - 19.4 + math.cos(i / 10 * 2 * math.pi) * 2.2, hy + 4.6 + math.sin(i / 10 * 2 * math.pi) * 2.6) for i in range(10)]], WHITE, ow=0.9)
    c.line([M(hx - 11, hy + 8.6), M(hx - 3.4, hy + 9.6)], 0.5, (200, 196, 190))
    # pipe + smoke
    c.cap(M(hx - 8, hy + 10.2), M(hx - 15.6, hy + 13.6), 1.7, (96, 60, 30), ow=0.7)
    c.poly([M(hx - 15.2, hy + 9.2), M(hx - 21.4, hy + 9.2), M(hx - 20.8, hy + 16.4), M(hx - 15.8, hy + 16.4)], (136, 84, 42), ow=0.9)
    c.cap(M(hx - 15, hy + 9.4), M(hx - 21.6, hy + 9.4), 1.5, (80, 50, 26), ow=0.5)
    sm = P["smoke"]
    for i in range(2):  # smoke rings, drifting up and growing
        u = (sm + i / 2) % 1
        sx = hx - 18.2 - 3.4 * u + 1.2 * math.sin(u * 7 + i * 2)
        sy = hy + 5.0 - u * 31
        rx = 2.6 + 5.8 * u
        ry = rx * 0.52
        a = int(255 * (1 - u ** 3) * min(1, u * 6))

        def ring(cc, sx=sx, sy=sy, rx=rx, ry=ry):
            cx, cy = cc.P(sx, sy)
            Rx, Ry, K = rx * cc.K, ry * cc.K, cc.K
            e = 0.75 * K
            th = 1.5 * K * (0.8 + rx * 0.12)  # ring thickness
            cc.d.ellipse([cx - Rx - e, cy - Ry - e, cx + Rx + e, cy + Ry + e], fill=(104, 108, 140, 255))
            cc.d.ellipse([cx - Rx, cy - Ry, cx + Rx, cy + Ry], fill=(206, 210, 232, 255))
            hx_, hy_ = Rx - th, max(Ry - th * 0.6, 1)
            cc.d.ellipse([cx - hx_ - e, cy - hy_ - e, cx + hx_ + e, cy + hy_ + e], fill=(104, 108, 140, 255))
            cc.d.ellipse([cx - hx_, cy - hy_, cx + hx_, cy + hy_], fill=(0, 0, 0, 0))
        c.layer_alpha(ring, a)

    # ---- hat (bucket hat with a fishing fly)
    hb = (0.8 * math.sin(crank * 2) if P["reeling"] else 0) + P.get("hatlift", 0)
    ht = -0.12 + 0.05 * strain
    crown = [M(hx - 8.4, hy - 6 + hb), M(hx - 7, hy - 16 + hb), M(hx - 2, hy - 20 + hb), M(hx + 5, hy - 19 + hb), M(hx + 8.2, hy - 6 + hb)]
    c.poly(crown, HAT, ow=1.2)
    c.poly([M(hx - 8.4, hy - 6.2 + hb), M(hx + 8.4, hy - 6.2 + hb), M(hx + 8.1, hy - 9.4 + hb), M(hx - 8.2, hy - 9.4 + hb)], HAT_D, ow=0.6)
    c.ell(*M(hx - 2.2, hy - 6.2 + hb), 15.6, 3.6, ht * face, HAT, ow=1.2)
    c.line([M(hx - 11, hy - 5.8 + hb), M(hx - 3, hy - 4.2 + hb)], 0.7, HAT_D)
    c.disc(*M(hx - 4.4, hy - 11 + hb), 1.8, (222, 50, 50), ow=0.7)
    c.line([M(hx - 4.4, hy - 12 + hb), M(hx - 3.4, hy - 14.4 + hb)], 0.9, WHITE)

    # ---- arms, rod
    crankP = (-9 + 2.6 * math.cos(crank), -22 + 2.6 * math.sin(crank)) if P["reeling"] else (-6.5, -21.5)
    handR = mix((-15.5, -27.5), (-5.5, -34), carry)
    handL = mix(crankP, (-9.5, -22.6 - bounce * 0.4), carry)
    handR = (handR[0] + P.get("rodx", 0), handR[1] + P.get("rody", 0))

    elL, hlL = ik(sh, handL, 10.4, 10.4, False)
    c.cap(M(*sh), M(*elL), 6.4, YEL_D)
    c.cap(M(*elL), M(*hlL), 5.8, YEL_D)
    c.disc(*M(*hlL), 3.1, SKIN, ow=1.0)
    if carry < 0.5:  # reel
        r = M(-10.5, -23)
        c.disc(*r, 3.6, STEEL, ow=0.9)
        c.disc(*r, 1.1, (90, 96, 110), ol=None)
        hnd = M(-10.5 + 3.6 * math.cos(crank), -23 + 3.6 * math.sin(crank))
        c.cap(r, hnd, 1.1, (90, 96, 110), ow=0.5)

    elR, hrR = ik(sh, handR, 10.4, 10.4, False)
    rod_off = P["rod"]
    butt = M(hrR[0] + 3.4, hrR[1] + 2.4)
    tip_w = M(hrR[0] + rod_off[0], hrR[1] + rod_off[1])
    bend = P["bend"] * (-1)
    pts = gaussian_rod_points(butt, tip_w, abs(bend), 14)
    for i in range(1, len(pts)):
        w = lerp(3.0, 1.1, i / len(pts))
        c.cap(pts[i - 1], pts[i], w, ROD if i > 2 else (214, 190, 140), ow=0.55)
    for i in (5, 8, 11, 14):
        c.disc(*pts[min(i, len(pts) - 1)], 0.55, INK, ol=None)
    tip = pts[-1]
    c.cap(M(*sh), M(*elR), 6.4, YEL)
    c.cap(M(*elR), M(*hrR), 5.8, YEL)
    c.disc(*M(*hrR), 3.2, SKIN, ow=1.0)
    return {"tip": tip, "hand": M(*hlL), "head": M(hx, hy)}

import sys, math
sys.path.insert(0, '.')
from rig import *
from PIL import Image

def smooth(pts, n=8, closed=True):
    out = []
    m = len(pts)
    for i in range(m if closed else m - 1):
        p0, p1, p2, p3 = pts[(i - 1) % m], pts[i], pts[(i + 1) % m], pts[(i + 2) % m]
        for k in range(n):
            t = k / n
            f = lambda a, b, c, d: 0.5 * ((2 * b) + (-a + c) * t + (2 * a - 5 * b + 4 * c - d) * t * t + (-a + 3 * b - 3 * c + d) * t ** 3)
            out.append((f(p0[0], p1[0], p2[0], p3[0]), f(p0[1], p1[1], p2[1], p3[1])))
    return out

SKIN, SKIN_D, SKIN_L = (246, 205, 160), (226, 150, 116), (252, 226, 188)
RED = (236, 122, 112)
HAIR = (96, 48, 44)
SHIRT, SHIRT_D = (250, 250, 252), (205, 214, 226)
TEAL, TEAL_D = (94, 156, 156), (66, 120, 126)
LINE = (150, 70, 60)

def big(c, X=0, G=0, look=-1, blink=0.0, sad=1.0):
    P = lambda x, y: (X + x, G + y)
    S = lambda pts: [P(*p) for p in pts]
    # shoes
    for sx, f in ((-13, 1), (13, 1)):
        c.poly(S(smooth([(sx - 10, -1), (sx - 9, -8), (sx + 1, -10), (sx + 9, -6), (sx + 14, -3), (sx + 14, 0), (sx - 10, 0)], 5)), (130, 140, 160), ow=1.0)
        c.poly(S([(sx - 10, -2.2), (sx + 14, -2.2), (sx + 14, 0), (sx - 10, 0)]), (250, 250, 252), ow=0.8)
        for k in range(3):
            c.line(S([(sx + 1 + k * 2.6, -8.4), (sx + 2.6 + k * 2.6, -5.6)]), 0.7, (60, 66, 90))
    # legs + socks
    for sx in (-12, 12):
        c.poly(S([(sx - 4, -10), (sx + 4, -10), (sx + 4, -17), (sx - 4, -17)]), (246, 240, 236), ow=1.0)
    # shorts
    sh = smooth([(-27, -58), (-30, -40), (-24, -22), (-6, -20), (0, -30), (6, -20), (24, -22), (30, -40), (27, -58)], 6)
    c.poly(S(sh), TEAL, ow=1.4)
    c.poly(S([(-24, -22), (-6, -20), (-5, -25), (-22, -27)]), TEAL_D, ol=None)
    c.poly(S([(6, -20), (24, -22), (22, -27), (5, -25)]), TEAL_D, ol=None)
    for k in range(5):
        c.line(S([(-24 + k * 3.6, -22), (-23.4 + k * 3.6, -19)]), 0.7, INK)
    # belly (huge)
    belly = smooth([(-30, -92), (-36, -80), (-35, -62), (-24, -50), (0, -46), (24, -50), (36, -62), (37, -80), (30, -92), (0, -98)], 7)
    c.poly(S(belly), SKIN, ow=1.5)
    c.layer_alpha(lambda cc: cc.poly(S(smooth([(-24, -88), (-30, -72), (-22, -58), (0, -55), (-6, -70), (-8, -85)], 7)), SKIN_L, ol=None), 150)
    c.layer_alpha(lambda cc: cc.poly(S(smooth([(-36, -62), (-24, -50), (0, -46), (24, -50), (36, -62), (30, -57), (0, -52), (-28, -57)], 6)), SKIN_D, ol=None), 170)
    c.disc(*P(6, -66), 2.1, (214, 130, 90), ow=0.9)                       # belly button
    c.line(S([(3, -66.6), (9, -66.6)]), 0.5, LINE)
    # chest/neck skin
    c.poly(S(smooth([(-26, -112), (-20, -126), (0, -131), (20, -126), (26, -112), (30, -92), (0, -98), (-30, -92)], 6)), SKIN, ow=1.3)
    # open shirt: two heavy flaps
    L = smooth([(-18, -128), (-34, -122), (-46, -106), (-47, -84), (-42, -68), (-36, -74), (-33, -92), (-27, -112)], 6)
    R = smooth([(18, -128), (34, -122), (46, -106), (47, -84), (43, -68), (37, -74), (34, -92), (27, -112)], 6)
    c.poly(S(L), SHIRT, ow=1.4); c.poly(S(R), SHIRT, ow=1.4)
    for fl in ((-40, -118, -36, -92), (40, -118, 37, -92)):
        c.line(S([(fl[0], fl[1]), (fl[2], fl[3])]), 0.9, SHIRT_D)
    c.layer_alpha(lambda cc: cc.poly(S(smooth([(-36, -76), (-42, -70), (-46, -84), (-40, -100)], 5)), SHIRT_D, ol=None), 190)
    # arms (hang along the sides)
    for s in (-1, 1):
        arm = smooth([(s * 45, -108), (s * 56, -96), (s * 58, -76), (s * 52, -56), (s * 46, -46), (s * 38, -50), (s * 40, -72), (s * 38, -96)], 6)
        c.poly(S(arm), SKIN, ow=1.4)
        c.poly(S(smooth([(s * 44, -112), (s * 58, -104), (s * 59, -90), (s * 48, -86)], 5)), SHIRT, ow=1.3)
        c.poly(S(smooth([(s * 38, -56), (s * 48, -56), (s * 49, -44), (s * 41, -40), (s * 36, -46)], 5)), SKIN, ow=1.2)   # fist
        c.line(S([(s * 40, -50), (s * 40.4, -44.6)]), 0.6, LINE); c.line(S([(s * 43.4, -50), (s * 43.6, -44.4)]), 0.6, LINE)
    # chest dots
    for dx, dy in ((-10, -108), (-5, -111), (12, -106), (4, -103)):
        c.disc(*P(dx, dy), 0.7, RED, ol=None)
    # neck shadow + head: wide, jowly, double chin
    hx, hy = 0, -148
    c.poly(S(smooth([(-17, -138), (17, -138), (19, -128), (-19, -128)], 4)), SKIN_D, ow=1.2)
    chin = smooth([(-12, -138), (-20, -132), (-8, -126), (8, -126), (20, -132), (12, -138)], 6)
    c.poly(S(chin), SKIN, ow=1.3)                                          # double chin
    head = smooth([(-27, -158), (-30, -148), (-28, -138), (-18, -132), (0, -130), (18, -132), (28, -138), (30, -148), (27, -158), (14, -172), (-14, -172)], 7)
    c.poly(S(head), SKIN, ow=1.6)
    c.layer_alpha(lambda cc: cc.poly(S(smooth([(-30, -148), (-28, -138), (-20, -133), (-24, -144)], 5)), RED, ol=None), 150)
    c.layer_alpha(lambda cc: cc.poly(S(smooth([(30, -148), (28, -138), (20, -133), (24, -144)], 5)), RED, ol=None), 150)
    c.line(S([(-16, -137), (-9, -133.6), (0, -132.6)]), 0.8, LINE)          # jowl fold
    c.line(S([(16, -137), (9, -133.6), (0, -132.6)]), 0.8, LINE)
    # ears
    for s in (-1, 1):
        c.poly(S(smooth([(s * 28, -156), (s * 35, -154), (s * 35, -146), (s * 29, -144)], 5)), SKIN, ow=1.2)
    # hair: swept, wavy tufts (dark brown) - not tight curls
    hair = smooth([(-28, -158), (-30, -168), (-22, -178), (-8, -183), (6, -186), (20, -180), (28, -170), (28, -160), (20, -166), (8, -168), (-6, -166), (-18, -164)], 6)
    c.poly(S(hair), HAIR, ow=1.4)
    c.poly(S(smooth([(-8, -182), (2, -192), (12, -188), (16, -180)], 5)), HAIR, ow=1.2)
    c.line(S([(-20, -172), (-10, -176), (2, -178)]), 0.8, (150, 84, 70))
    # brows (heavy, drooping)
    d = look
    for ex, s in ((-10.5, -1), (10.5, 1)):
        by = -157.5
        inner_up = -3.2 * sad
        a = (ex - 8, by + (0 if s == -1 else inner_up * -1 + 0))
        # tilt: inner ends higher (sad)
        o = (ex + s * 8, by + 3.0 * sad)
        i = (ex - s * 8, by - 2.4 * sad)
        c.poly(S([(i[0], i[1] - 1.6), (o[0], o[1] - 1.8), (o[0], o[1] + 1.6), (i[0], i[1] + 1.8)]), (70, 34, 30), ow=0.7)
    # eyes: half-lidded
    for ex in (-10.5, 10.5):
        c.ell(*P(ex, -150), 5.2, 4.2 * (1 - 0.8 * blink), 0, (255, 255, 255), ow=0.9)
        if blink < 0.8:
            c.disc(*P(ex + d * 1.9, -149.6), 1.7, (70, 82, 40), ol=None)
            c.disc(*P(ex + d * 2.1, -149.6), 0.8, INK, ol=None)
        c.poly(S([(ex - 5.6, -152.6), (ex + 5.6, -152.6), (ex + 5.2, -150.6), (ex - 5.2, -150.6)]), SKIN, ol=None)   # heavy upper lid
        c.line(S([(ex - 5.6, -152.4), (ex + 5.6, -152.4)]), 0.9, INK)
        c.line(S([(ex - 4.6, -145.4), (ex + 4.6, -145.4)]), 0.6, SKIN_D)                                           # bag
    # nose: big bulbous, pink, nostril shadow (wide, not a circle)
    nose = smooth([(-3 + d * 1.5, -153), (3 + d * 1.5, -153), (7 + d * 1.5, -146), (6.4 + d * 1.5, -140.6), (0 + d * 1.5, -138.6), (-6.4 + d * 1.5, -140.6), (-7 + d * 1.5, -146)], 6)
    c.poly(S(nose), (240, 130, 124), ow=1.2)
    c.layer_alpha(lambda cc: cc.ell(*P(-2.2 + d * 1.5, -146.6), 2.4, 3.0, 0, (255, 190, 176), ol=None), 200)
    c.ell(*P(-2.8 + d * 1.5, -140.4), 1.1, 0.7, 0, (150, 50, 50), ol=None); c.ell(*P(2.8 + d * 1.5, -140.4), 1.1, 0.7, 0, (150, 50, 50), ol=None)
    # mouth: flat, slightly down, with lip + chin dimple
    c.poly(S(smooth([(-8 + d * 1, -134.6), (0 + d * 1, -135.6), (8 + d * 1, -134.6), (4 + d * 1, -131.6), (-4 + d * 1, -131.6)], 5)), (222, 120, 110), ow=0.9)
    c.line(S([(-8 + d * 1, -134.4), (8 + d * 1, -134.4)]), 0.8, (140, 50, 50))
    c.layer_alpha(lambda cc: cc.disc(*P(-17, -143), 3.4, (240, 120, 110), ol=None), 120)
    c.layer_alpha(lambda cc: cc.disc(*P(17, -143), 3.4, (240, 120, 110), ol=None), 120)
    for fx, fy in ((-15, -147), (-12, -145), (14, -146), (12, -144.4), (16, -143.4)):
        c.disc(*P(fx, fy), 0.45, (190, 100, 80), ol=None)

if __name__ == '__main__':
    c = Canvas(160, 215, -80, -200, 5, 3)
    c.d.ellipse([c.P(-48, -3)[0], c.P(-48, -3)[1], c.P(48, 3)[0], c.P(48, 3)[1]], fill=(0, 0, 0, 40))
    big(c)
    im = c.result()
    bg = Image.new('RGBA', im.size, (240, 243, 250, 255)); bg.alpha_composite(im)
    bg.convert('RGB').save('/home/claude/out/Xboot_bigguy_preview.png')
    print(bg.size)

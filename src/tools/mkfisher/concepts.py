import sys, math
sys.path.insert(0, '.')
from rig import *
import wall
from PIL import Image
TOP = wall.TOP


def lanky(c, X=-16):
    # tall noodle man: long legs, tiny torso, huge boots, angular face, green mohawk, triangular nose
    P = lambda x, y: (X - x, TOP + y)       # +x = forward (left)
    skin, jeans, shirt = (250, 214, 160), (60, 96, 190), (255, 210, 60)
    for (fx, back) in ((-6, True), (5, False)):
        col = (44, 76, 160) if back else jeans
        c.cap(P(fx * 0.3, -34), P(fx, -8), 4.2, col, ow=1.1)
        c.poly([P(fx - 6, -9), P(fx + 12, -9), P(fx + 15, -4), P(fx + 14, 0), P(fx - 6, 0)], (230, 60, 60) if not back else (180, 40, 50), ow=1.2)
        c.poly([P(fx - 6, -1.8), P(fx + 14, -1.8), P(fx + 14, 0), P(fx - 6, 0)], (250, 250, 250), ow=0.6)
    c.poly([P(-8, -33), P(8, -33), P(7, -45), P(-7, -45)], jeans, ow=1.2)                  # hips
    c.poly([P(-7, -45), P(7, -45), P(6, -58), P(-6, -58)], shirt, ow=1.3)                  # tiny torso
    c.line([P(-6, -50), P(6, -50)], 1.2, (230, 150, 30)); c.line([P(-6, -54.5), P(6, -54.5)], 1.2, (230, 150, 30))
    c.cap(P(0, -58), P(3, -66), 3.2, skin, ow=1.1)                                        # long neck
    c.cap(P(-4, -56), P(-10, -42), 3.2, skin, ow=1.0); c.disc(*P(-10, -40.5), 2.6, skin, ow=0.9)   # hand on hip
    c.cap(P(4, -56), P(12, -46), 3.0, skin, ow=1.0); c.cap(P(12, -46), P(15, -36), 3.0, skin, ow=1.0); c.disc(*P(15.4, -34.6), 2.6, skin, ow=0.9)
    # head: small, with a giant square chin
    c.poly([P(-6, -80), P(9, -80), P(13, -72), P(14, -64), P(9, -61), P(-4, -62), P(-8, -70)], skin, ow=1.4)
    c.poly([P(8, -66), P(15, -64.5), P(15, -60), P(8, -60.5)], skin, ow=1.1)           # chin
    c.poly([P(14, -73), P(26, -68), P(14, -66)], (240, 120, 90), ow=1.2)                # triangle nose
    c.ell(*P(6, -73), 3.4, 4.0, 0, (255, 255, 255), ow=1.0); c.ell(*P(2, -73.6), 3.0, 3.6, 0, (255, 255, 255), ow=1.0)
    c.disc(*P(7.4, -72.6), 1.5, INK, ol=None); c.disc(*P(3.4, -72.8), 1.5, INK, ol=None)
    c.poly([P(1, -78.4), P(10, -77.6), P(10, -76), P(1, -76.6)], (60, 40, 30), ow=0.6)  # unibrow
    c.poly([P(8, -63.8), P(15, -63.6), P(14, -61.2), P(9, -61.6)], (150, 30, 40), ow=0.8)  # grin
    c.poly([P(10, -62), P(12.4, -62), P(12.2, -57), P(10.2, -57)], (240, 100, 130), ow=0.7)  # tongue out
    for i, (hx, hy) in enumerate(((-4, -82), (0, -88), (4.4, -84.4))):
        c.poly([P(hx - 3, -79), P(hx + 3, -79.4), P(hx + 1.4, hy - 8)], (60, 210, 120) if i != 1 else (30, 190, 150), ow=1.1)
    c.ell(*P(-4.6, -70), 2.2, 3.2, 0, skin, ow=1.0)


def snowman(c, X=-16):
    P = lambda x, y: (X - x, TOP + y)
    c.disc(*P(0, -13), 14, (250, 252, 255), ow=1.4)
    c.disc(*P(1, -35), 10.5, (250, 252, 255), ow=1.4)
    c.disc(*P(3, -52), 8.2, (250, 252, 255), ow=1.4)
    c.layer_alpha(lambda cc: cc.disc(*P(-3, -10), 12, (150, 190, 230), ol=None), 60)
    for (bx, by) in ((6, -30), (7, -37), (7, -22.5)):
        c.disc(*P(bx, by), 1.5, (50, 50, 60), ow=0.4)
    c.cap(P(-2, -36), P(-17, -48), 1.5, (110, 70, 40), ow=0.8); c.cap(P(-17, -48), P(-22, -46), 1.1, (110, 70, 40), ow=0.6); c.cap(P(-17, -48), P(-20, -52), 1.1, (110, 70, 40), ow=0.6)
    c.cap(P(7, -34), P(15, -26), 1.5, (110, 70, 40), ow=0.8); c.cap(P(15, -26), P(18, -22), 1.1, (110, 70, 40), ow=0.6)
    c.disc(*P(7.6, -54.6), 1.4, (30, 30, 36), ol=None); c.disc(*P(4.0, -55.2), 1.4, (30, 30, 36), ol=None)   # coal eyes
    c.poly([P(8, -51.6), P(24, -50.2), P(8, -49)], (250, 130, 30), ow=1.0)                                         # carrot nose
    for i in range(5):
        c.disc(*P(7.4 - i * 1.8, -46.4 + (0.9 if i in (1, 3) else 0)), 0.8, (40, 40, 48), ol=None)           # coal smile
    c.poly([P(-6, -58.8), P(11, -58.8), P(10, -61), P(-5, -61)], (40, 40, 54), ow=1.2)                          # top hat
    c.poly([P(-2, -61), P(8, -61), P(7, -73), P(-1, -73)], (40, 40, 54), ow=1.2)
    c.poly([P(-1.6, -64), P(7.6, -64), P(7.4, -66), P(-1.4, -66)], (214, 60, 80), ow=0.6)
    c.poly([P(-6, -46), P(10, -46), P(11, -42), P(-4, -42)], (214, 60, 80), ow=1.1)                             # scarf
    c.poly([P(-3, -43), P(1, -43), P(-1, -34), P(-5, -34.6)], (214, 60, 80), ow=1.0)


def penguin(c, X=-16):
    P = lambda x, y: (X - x, TOP + y)
    blk, wht, org = (40, 44, 64), (250, 250, 252), (255, 150, 30)
    c.poly([P(-3, -2), P(8, -2), P(10, 0), P(-4, 0)], org, ow=1.0)
    c.poly([P(-6, -2), P(2, -2), P(3, 0), P(-7, 0)], org, ow=1.0)
    body = [P(-13 + 26 * (i / 24), 0) for i in range(0)]
    c.blob([[P(0 + math.cos(a) * 12.5, -22 + math.sin(a) * 21) for a in [i / 30 * 2 * math.pi for i in range(30)]]], blk, ow=1.5)
    c.blob([[P(4 + math.cos(a) * 8.0, -20 + math.sin(a) * 17) for a in [i / 30 * 2 * math.pi for i in range(30)]]], wht, ow=0.9)
    c.poly([P(-11, -30), P(-17, -20), P(-12, -12)], blk, ow=1.2)      # flipper (back)
    c.cap(P(2, -30), P(11, -20), 3.4, blk, ow=1.2); c.disc(*P(11.4, -19), 2.2, blk, ow=1.0)  # flipper on belly
    # head merged into the body, huge eyes and a long orange beak
    c.blob([[P(2 + math.cos(a) * 11, -46 + math.sin(a) * 10) for a in [i / 24 * 2 * math.pi for i in range(24)]]], blk, ow=1.5)
    c.blob([[P(7 + math.cos(a) * 6.4, -44 + math.sin(a) * 6.0) for a in [i / 20 * 2 * math.pi for i in range(20)]]], wht, ol=None)
    c.disc(*P(9, -49), 4.8, wht, ow=1.0); c.disc(*P(3.4, -49), 4.8, wht, ow=1.0)
    c.disc(*P(10.4, -48.6), 2.0, INK, ol=None); c.disc(*P(4.6, -48.8), 2.0, INK, ol=None)
    c.poly([P(12, -44), P(25, -42), P(12, -39.4)], org, ow=1.2)
    c.poly([P(12, -41.8), P(24, -42), P(12, -40.2)], (220, 110, 20), ol=None)
    c.poly([P(-6, -54), P(-1, -62), P(4, -55)], (250, 80, 100), ow=1.2)                             # tiny bobble hat
    c.poly([P(-7, -54), P(9, -54), P(8, -57), P(-6, -57)], (250, 240, 220), ow=1.0)
    c.disc(*P(-1, -63.4), 3, (250, 240, 220), ow=1.0)
    c.poly([P(3, -37), P(11, -38), P(9, -33), P(2, -33.4)], (240, 60, 100), ow=1.0)                 # bow tie / scarf bit


out = Image.new('RGB', (1500, 640), (236, 240, 248))
for i, fn in enumerate((lanky, snowman, penguin)):
    c = Canvas(70, 100, -60, -130, 1.7, 5)
    wall.wall(c)
    fn(c)
    im = c.result()
    b = Image.new('RGBA', im.size, (236, 240, 248, 255)); b.alpha_composite(im)
    b = b.resize((int(im.width * 3.0), int(im.height * 3.0)), Image.LANCZOS)
    out.paste(b.convert('RGB'), (i * 500, 0))
out.save('/home/claude/out/Xboot_concepts.png')

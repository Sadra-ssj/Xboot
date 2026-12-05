"""Cartoon drawing helpers: outlined shapes on a supersampled RGBA canvas."""
import math
from PIL import Image, ImageDraw

INK = (46, 32, 30, 255)


def rgba(c, a=255):
    return (c[0], c[1], c[2], a)


class Canvas:
    def __init__(self, w_u, h_u, x0, y0, ppu, ss):
        self.x0, self.y0, self.ppu, self.ss = x0, y0, ppu, ss
        self.K = ppu * ss
        self.W, self.H = int(round(w_u * ppu)), int(round(h_u * ppu))
        self.im = Image.new("RGBA", (self.W * ss, self.H * ss), (0, 0, 0, 0))
        self.d = ImageDraw.Draw(self.im)

    def P(self, x, y):
        return ((x - self.x0) * self.K, (y - self.y0) * self.K)

    def PL(self, pts):
        return [self.P(x, y) for x, y in pts]

    def poly(self, pts, fill, ol=INK, ow=1.2):
        p = self.PL(pts)
        if ol is not None:
            self.d.line(p + [p[0], p[1]], fill=ol, width=int(2 * ow * self.K), joint="curve")
            for q in p:
                r = ow * self.K
                self.d.ellipse([q[0] - r, q[1] - r, q[0] + r, q[1] + r], fill=ol)
        self.d.polygon(p, fill=fill)

    def blob(self, shapes, fill, ol=INK, ow=1.2):
        """several polygons drawn as one outlined silhouette"""
        if ol is not None:
            for pts in shapes:
                p = self.PL(pts)
                self.d.line(p + [p[0]], fill=ol, width=int(2 * ow * self.K), joint="curve")
                self.d.polygon(p, fill=ol)
        for pts in shapes:
            self.d.polygon(self.PL(pts), fill=fill)

    def disc(self, x, y, r, fill, ol=INK, ow=1.1):
        cx, cy = self.P(x, y)
        R = r * self.K
        if ol is not None:
            e = ow * self.K
            self.d.ellipse([cx - R - e, cy - R - e, cx + R + e, cy + R + e], fill=ol)
        self.d.ellipse([cx - R, cy - R, cx + R, cy + R], fill=fill)

    def ell(self, x, y, rx, ry, ang, fill, ol=INK, ow=1.1, n=28):
        ca, sa = math.cos(ang), math.sin(ang)
        pts = []
        for i in range(n):
            t = 2 * math.pi * i / n
            ex, ey = math.cos(t) * rx, math.sin(t) * ry
            pts.append((x + ex * ca - ey * sa, y + ex * sa + ey * ca))
        self.poly(pts, fill, ol, ow)
        return pts

    def cap(self, a, b, w, fill, ol=INK, ow=1.1):
        """thick line with round ends"""
        pa, pb = self.P(*a), self.P(*b)
        if ol is not None:
            self.d.line([pa, pb], fill=ol, width=int((w + 2 * ow) * self.K))
            for q in (pa, pb):
                r = (w / 2 + ow) * self.K
                self.d.ellipse([q[0] - r, q[1] - r, q[0] + r, q[1] + r], fill=ol)
        self.d.line([pa, pb], fill=fill, width=int(w * self.K))
        for q in (pa, pb):
            r = w / 2 * self.K
            self.d.ellipse([q[0] - r, q[1] - r, q[0] + r, q[1] + r], fill=fill)

    def line(self, pts, w, col):
        p = self.PL(pts)
        self.d.line(p, fill=col, width=max(1, int(w * self.K)), joint="curve")
        r = w / 2 * self.K
        for q in (p[0], p[-1]):
            self.d.ellipse([q[0] - r, q[1] - r, q[0] + r, q[1] + r], fill=col)

    def layer_alpha(self, fn, alpha):
        """draw with fn(canvas) on a temp layer then composite at alpha"""
        tmp = Canvas.__new__(Canvas)
        tmp.__dict__.update(self.__dict__)
        tmp.im = Image.new("RGBA", self.im.size, (0, 0, 0, 0))
        tmp.d = ImageDraw.Draw(tmp.im)
        fn(tmp)
        if alpha < 255:
            a = tmp.im.getchannel("A").point(lambda v: v * alpha // 255)
            tmp.im.putalpha(a)
        self.im.alpha_composite(tmp.im)

    def result(self):
        return self.im.resize((self.W, self.H), Image.LANCZOS)


def bez(p0, p1, p2, n=16):
    return [((1 - t) ** 2 * p0[0] + 2 * (1 - t) * t * p1[0] + t * t * p2[0],
             (1 - t) ** 2 * p0[1] + 2 * (1 - t) * t * p1[1] + t * t * p2[1]) for t in [i / n for i in range(n + 1)]]


def lerp(a, b, t):
    return a + (b - a) * t


def mix(a, b, t):
    return (lerp(a[0], b[0], t), lerp(a[1], b[1], t))


def clamp01(t):
    return max(0.0, min(1.0, t))


def sstep(t):
    t = clamp01(t)
    return t * t * (3 - 2 * t)


def seg(t, a, b):
    return clamp01((t - a) / (b - a))


def ik(a, b, l1, l2, legs):
    dx, dy = b[0] - a[0], b[1] - a[1]
    d0 = math.hypot(dx, dy)
    if d0 < 1e-6:
        return a, a
    d = min(d0, l1 + l2 - 0.01)
    ux, uy = dx / d0, dy / d0
    a1 = (l1 * l1 - l2 * l2 + d * d) / (2 * d)
    h = math.sqrt(max(0, l1 * l1 - a1 * a1))
    m = (a[0] + ux * a1, a[1] + uy * a1)
    c1 = (m[0] - uy * h, m[1] + ux * h)
    c2 = (m[0] + uy * h, m[1] - ux * h)
    first = (c1[0] < c2[0]) if legs else (c1[1] > c2[1])
    end = (a[0] + ux * d, a[1] + uy * d)
    return (c1 if first else c2), end

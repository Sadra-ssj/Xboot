"""Splits the man's legs off so he can take real steps (the two legs lift alternately)."""
import math
import numpy as np
from PIL import Image
from scipy import ndimage as ndi
import scratch as SCR

CUTY = 514               # legs start here (the shorts' lower part and everything below)
MIDX = 780               # between the two legs
HIPL, HIPR = (700.0, 514.0), (868.0, 514.0)


def cut(man):
    arr = np.array(man).copy()
    h, w = arr.shape[:2]
    X = np.arange(w)[None, :]
    Y = np.arange(h)[:, None]
    legs = (Y >= CUTY)
    body = arr.copy()
    body[CUTY:, :, 3] = 0
    pieces = []
    for sel in (X < MIDX, X >= MIDX):
        a = arr.copy()
        a[..., 3] = np.where(legs & sel, a[..., 3], 0)
        pieces.append(Image.fromarray(a, "RGBA"))
    return Image.fromarray(body, "RGBA"), pieces[0], pieces[1]


def compose(parts, liftL=0.0, liftR=0.0, tilt=0.0):
    """lift in source px (0..~24); tilt = degrees the lifted foot swings"""
    body, L, R = parts
    out = Image.new("RGBA", body.size, (0, 0, 0, 0))
    for img, hip, lift, sg in ((L, HIPL, liftL, -1), (R, HIPR, liftR, 1)):
        if lift <= 0.01:
            out.alpha_composite(img)
            continue
        out.alpha_composite(SCR._xf(img, hip, tilt * lift / 24.0 * sg, 1.0, (hip[0], hip[1] - lift)))
    out.alpha_composite(body)
    return out

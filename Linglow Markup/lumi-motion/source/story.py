"""Render the six alternate loops for the comparison gallery (python3 source/story.py)."""

from concurrent.futures import ProcessPoolExecutor
from math import cos, exp, pi, sin

from PIL import Image, ImageDraw

from render import InkLayer, SCENES, OUT, TAU, ease, puppet, render, wings_and_antennae

CREAM = "#fff7d8"
HONEY = "#efb748"
BRASS = "#936523"
GREEN = "#43664b"
MINT = "#bcdec2"
JADE = "#427b71"
DARK = "#405948"


class Sprite(InkLayer):
    def __init__(self, width, height):
        self.image = Image.new("RGBA", (width * 2, height * 2))
        self.pen = ImageDraw.Draw(self.image)

    def polygon(self, points, color):
        self.pen.polygon([(round(2 * x), round(2 * y)) for x, y in points], fill=color)


def place(stage, sprite, x, y, scale=1, angle=0, squash=1, opacity=1):
    if scale <= 0 or opacity <= 0:
        return
    im = sprite.image
    im = im.resize(
        (max(1, round(im.width * scale * squash)), max(1, round(im.height * scale))),
        Image.Resampling.LANCZOS,
    )
    if angle:
        im = im.rotate(angle, Image.Resampling.BICUBIC, expand=True)
    if opacity < 1:
        im.putalpha(im.getchannel("A").point(lambda a: round(a * opacity)))
    stage.image.alpha_composite(im, (round(x * 2 - im.width / 2), round(y * 2 - im.height / 2)))


def bezier(p, a, b, c, d):
    q = 1 - p
    return tuple(
        q**3 * a[i] + 3 * q * q * p * b[i] + 3 * q * p * p * c[i] + p**3 * d[i] for i in (0, 1)
    )


def curve(controls, start=0, end=1, steps=30):
    return [bezier(start + (end - start) * i / steps, *controls) for i in range(steps + 1)]


def glint(a, x, y, radius):
    a.shine(x, y, radius, BRASS)
    a.shine(x, y, 0.74 * radius, "#ffe590")
    if radius >= 3:
        a.disc(x, y, radius * 0.20, "#ffffeb")


def ring(a, x, y, radius, t):
    if 0 < t < 1:
        a.disc(x, y, radius * (0.45 + 0.9 * t), None, (216, 154, 52, round(165 * (1 - t))), 2.2)


def draw_card(a, t):
    p = (t + 0.10) % 1
    flight = ease(0.02, 0.51, p)
    exit_phase = ease(0.82, 1, p)
    x, y = bezier(flight, (104, 251), (205, 285), (302, 187), (261, 112))
    path = ((104, 251), (205, 285), (302, 187), (261, 112))
    if 0.02 < flight < 0.99:
        tail = curve(path, max(0, flight - 0.27), flight)
        a.line(tail, BRASS, 2.8)
        a.line(tail, HONEY, 1.1)
    k = ease(0, 0.13, p) * (1 - exit_phase)
    card = Sprite(76, 88)
    card.paper(9, 12, 59, 67, 7, fill="#d0d6a9", edge=GREEN)
    card.paper(6, 7, 61, 69, 7, fill=CREAM, edge=GREEN)
    card.line([(12, 18), (12, 63)], "#e3c977", 1.3)
    # A two-tone leaf is a readable flashcard illustration even at 84 pixels.
    card.polygon([(22, 38), (23, 29), (30, 21), (44, 18), (43, 28), (35, 38), (26, 42)], "#83a66a")
    card.line([(22, 42), (31, 31), (40, 23)], GREEN, 2)
    card.line([(31, 32), (31, 26)], GREEN, 1.2)
    for j, length in enumerate((35, 25)):
        ink = ease(0.40 + 0.10 * j, 0.61 + 0.10 * j, p)
        if ink:
            card.line([(21, 52 + 8 * j), (21 + length * ink, 52 + 8 * j)], GREEN, 2.8)
    place(
        a,
        card,
        x + 17 * exit_phase,
        y - 14 * exit_phase,
        (0.36 + 0.68 * flight) * k,
        angle=-31 + 36 * flight - 18 * exit_phase,
        squash=0.18 + 0.82 * abs(cos(pi * flight)),
    )
    glint(a, 294, 82, 8 * sin(pi * ease(0.56, 0.88, p)))
    glint(a, 303, 97, 4 * sin(pi * ease(0.58, 0.84, p)))


def draw_plan(a, t):
    p = (t + 0.17) % 1
    route = ((145, 240), (252, 242), (237, 157), (254, 153))
    upper = ((254, 153), (309, 140), (231, 112), (281, 89))

    def point(u):
        return bezier(u / 0.56, *route) if u < 0.56 else bezier((u - 0.56) / 0.44, *upper)

    travel = ease(0.03, 0.83, p)
    fade = 1 - ease(0.88, 1, p)
    points = [point(i / 56) for i in range(57)]
    for i in range(0, 57, 3):
        x, y = points[i]
        a.disc(x, y, 1.5, "#8b9162")
    if travel:
        path = [point(travel * i / 45) for i in range(46)]
        width = 2.8
        a.line(path, (104, 102, 51, round(236 * fade)), width)
        a.line(path, (244, 198, 86, round(250 * fade)), 1.3)
    for station in (0.19, 0.56, 0.77, 1):
        x, y = point(station)
        a.disc(x, y, 3.6, CREAM, GREEN, 1.3)
        if travel >= station:
            a.disc(x, y, 2.2, (227, 165, 47, round(255 * fade)))
    flag = Sprite(35, 35)
    flag.line([(5, 31), (5, 3)], BRASS, 2.4)
    flap = 2.5 * sin(2 * TAU * t)
    flag.polygon([(6, 4), (27, 6 + flap), (21, 12 + flap), (26, 17 + flap), (6, 15)], HONEY)
    flag.line([(6, 4), (27, 6 + flap), (21, 12 + flap), (26, 17 + flap), (6, 15)], BRASS, 1.4)
    place(a, flag, 293, 73, scale=0.86 + 0.14 * ease(0.68, 0.84, p) * fade)
    x, y = point(travel)
    if fade:
        fade *= ease(0, 0.05, p)
        r = (4 + sin(TAU * 4 * t)) * fade
        a.disc(x, y, 1.8 * r, (247, 199, 84, 86))
        glint(a, x, y, r + 2 * fade)
    ring(a, 281, 89, 18, ease(0.78, 0.98, p))


def draw_search(a, t):
    p = (t + 0.12) % 1
    lock = ease(0.39, 0.58, p) * (1 - ease(0.78, 0.98, p))
    tab = Sprite(83, 81)
    tab.paper(8, 14, 64, 57, 6, fill="#c6d9b5", edge=GREEN)
    tab.paper(6, 8, 63, 60, 6, fill=CREAM, edge=GREEN)
    marker = 15 + 30 * ease(0.08, 0.52, p) - 30 * ease(0.80, 0.99, p)
    tab.paper(10, marker, 54, 14, 4, fill="#c9dda9", edge="#8ca675")
    for j, width in enumerate((26, 18, 23)):
        y = 22 + 15 * j
        tab.disc(16, y, 2, JADE)
        tab.line([(22, y), (22 + width, y)], GREEN, 2.1)
    place(a, tab, 265, 117, scale=1 + 0.08 * lock, angle=2 * sin(TAU * t))
    # The selected dictionary entry slides out as a bookmark.
    if lock:
        mark = Sprite(61, 34)
        mark.paper(3, 3, 54, 26, 6, fill="#f4c965", edge=BRASS)
        # The selected letter is enlarged on the tab.
        mark.line([(10, 23), (16, 9), (22, 23)], GREEN, 2)
        mark.line([(12, 18), (19, 18)], GREEN, 1.7)
        mark.disc(28, 19, 4, None, GREEN, 1.7)
        mark.line([(32, 15), (32, 23)], GREEN, 1.7)
        mark.line([(39, 17), (43, 21), (50, 12)], BRASS, 2.3)
        place(a, mark, 262 + 24 * lock, 135, scale=0.65 + 0.40 * lock, opacity=lock)
    # Sweep a glint inside the actual glass, away from the cheek above its rim.
    shine = sin(pi * ease(0.30, 0.64, p))
    if shine > 0.03:
        x = 86 + 7 * ease(0.30, 0.64, p)
        a.line([(x - 4, 193), (x + 1, 186)], (255, 253, 216, round(210 * shine)), 2.3)
        a.line([(x + 1, 195), (x + 4, 191)], (255, 253, 216, round(170 * shine)), 1.5)
    glint(a, 299, 103, 6.7 * sin(pi * ease(0.48, 0.84, p)))


def draw_check(a, t):
    p = (t + 0.14) % 1
    strike = ease(0.08, 0.34, p)
    lift = ease(0.81, 0.99, p)
    y = 85 + 32 * strike - 32 * lift
    seal = Sprite(82, 87)
    open_ribbon = ease(0.28, 0.46, p) * (1 - ease(0.8, 0.99, p))
    for x, lean in ((28, -4), (48, 4)):
        end = 49 + 25 * open_ribbon
        seal.polygon(
            [
                (x - 6, 42),
                (x + 6, 42),
                (x + lean + 8, end),
                (x + lean, end - 5),
                (x + lean - 6, end),
            ],
            "#839f68",
        )
    points = []
    for i in range(96):
        ang = TAU * i / 96
        radius = 22 + 1.5 * cos(12 * ang)
        points.append((40 + radius * cos(ang), 35 + radius * sin(ang)))
    seal.polygon(points, "#e5ad44")
    seal.line(points + [points[0]], BRASS, 1.8)
    seal.disc(40, 35, 17.5, CREAM, BRASS, 1.5)
    first = ease(0.27, 0.41, p) * (1 - ease(0.88, 0.98, p))
    second = ease(0.40, 0.57, p) * (1 - ease(0.81, 0.9, p))
    if first:
        seal.line([(29, 35), (29 + 7 * first, 35 + 7 * first)], GREEN, 3.3)
    if second:
        seal.line([(36, 42), (36 + 15 * second, 42 - 17 * second)], GREEN, 3.3)
    place(
        a,
        seal,
        264,
        y,
        scale=0.68 + 0.56 * strike - 0.56 * lift,
        angle=14 * (1 - strike + lift) + 3 * sin(TAU * 2 * t) * (1 - open_ribbon),
        opacity=1 - 0.45 * lift - 0.45 * (1 - strike),
    )
    impact = ease(0.30, 0.54, p)
    ring(a, 264, y - 7, 34, impact)
    for x, y0, r in ((235, 85, 5), (295, 93, 7), (299, 116, 3.8)):
        glint(a, x, y0, r * sin(pi * ease(0.40, 0.79, p)))


def draw_dialogue(a, t):
    p = (t + 0.09) % 1
    # The cup is at (104,188); follow the steam all the way into the new bubble.
    curls = ((102, 185), (136, 154), (68, 167), (78, 129))
    progress = ease(0.01, 0.58, p)
    if progress and p < 0.75:
        start = max(0, progress - 0.53) + 0.47 * ease(0.55, 0.75, p)
        if start < progress:
            line = curve(curls, start, progress)
            a.line(line, (136, 116, 70, 155), 2.6)
            a.line(line, (250, 234, 174, 205), 1.1)
    fill = ease(0.28, 0.53, p) * (1 - ease(0.84, 1, p))
    if fill:
        bubble = Sprite(74, 62)
        bubble.polygon([(46, 38), (59, 53), (43, 47), (36, 40)], MINT)
        bubble.line([(44, 39), (59, 53), (43, 47)], JADE, 1.8)
        bubble.paper(5, 5, 59, 37, 16, fill="#dcf0d5", edge=JADE)
        for j in range(3):
            pop = ease(0.37 + j * 0.055, 0.56 + j * 0.055, p)
            if pop:
                bubble.disc(22 + j * 12, 25 - 3 * sin(TAU * (t - j * 0.12)), 3 * pop, JADE)
        place(
            a,
            bubble,
            76,
            132 - 19 * fill,
            scale=0.22 + 0.82 * fill,
            angle=-16 * (1 - fill) + 3 * sin(TAU * t),
            opacity=fill,
        )
    for i in range(2):
        v = (p + 0.48 * i) % 1
        x, y = bezier(v, *curls)
        r = 2.4 * sin(pi * v)
        if r > 0.2:
            a.disc(x + 4, y + 2, r, (201, 170, 102, 140))
    glint(a, 114, 108, 5 * sin(pi * ease(0.52, 0.76, p)))


def draw_audio(a, t):
    p = (t + 0.18) % 1
    # Two syllables travel from the far right towards the gloved hand.
    volume = ease(0, 0.07, p) * (1 - ease(0.92, 1, p))

    def envelope(x):
        return volume * (
            exp(-(((x - (315 - 141 * p)) / 14) ** 2))
            + 0.55 * exp(-(((x - (345 - 141 * p)) / 11) ** 2))
        )

    a.line([(204, 158), (306, 158)], "#a4bfa1", 1.3)
    for i in range(13):
        x = 206 + 8 * i
        strength = min(1, envelope(x))
        h = 2.5 + strength * (18 + 9 * cos(i * 1.15) ** 2)
        a.line([(x, 158 - h), (x, 158 + h)], DARK, 4.5)
        a.line([(x, 158 - h), (x, 158 + h)], HONEY if strength > 0.42 else "#91bda3", 2.7)
    # A gold trace links each short burst into a travelling sound wave.
    trace = []
    for j in range(65):
        x = 204 + j * 1.6
        amplitude = 22 * min(1, envelope(x))
        y = 158 + amplitude * sin((x - 203) / 7 + TAU * 2 * p)
        trace.append((x, y))
    a.line(trace, "#c29550", 2.2)
    a.line(trace, "#ffe7a5", 1.1)
    for i in range(2):
        q = ease(0.67 + i * 0.065, 0.90 + i * 0.065, p)
        if 0 < q < 1:
            r = 10 + 17 * q
            arc = [
                (191 + r * cos(v), 158 + r * sin(v))
                for v in [(-0.83 + 1.66 * j / 18) for j in range(19)]
            ]
            a.line(arc, (180, 139, 53, round(220 * sin(pi * q))), 2)
    glint(a, 198, 158, 4 * sin(pi * ease(0.70, 0.96, p)))


SCENE_ART = dict(
    card=draw_card,
    plan=draw_plan,
    search=draw_search,
    check=draw_check,
    dialogue=draw_dialogue,
    audio=draw_audio,
)


def story_pose(base, prop, name, t):
    if name not in ("card", "check", "dialogue"):
        return puppet(base, prop, name, t)
    if name == "card":
        stroke = sin(3 * TAU * t) * (1 - ease(0.53, 0.74, t))
        pivot, angle, offset = (83, 179), 5.1 * stroke, (1.8 * stroke, 0)
    elif name == "check":
        p = (t + 0.14) % 1
        strike = ease(0.05, 0.27, p) - ease(0.31, 0.56, p)
        pivot, angle, offset = (68, 158), -6 * strike + 2 * sin(TAU * t), (0, 0)
    else:
        # The illustration has a detached printed bubble. Clear its outline
        # before the steam draws the animated bubble in the same spot.
        base = base.copy()
        base.paste((0, 0, 0, 0), (6, 59, 83, 110))
        base.paste((0, 0, 0, 0), (6, 110, 78, 134))
        sip = ease(0.08, 0.32, t) * (1 - ease(0.43, 0.70, t))
        pivot, angle, offset = (96, 183), -8.0 * sip, (0, -0.5 * sip)
    moving = prop.rotate(angle, Image.Resampling.BICUBIC, center=pivot, translate=offset)
    return Image.alpha_composite(wings_and_antennae(base, name, t), moving)


def story_accents(name, t):
    layer = InkLayer()
    tails = {
        "card": (215, 252, 0.45),
        "plan": (221, 248, 0.20),
        "search": (209, 228, 0.52),
        "check": (205, 261, 0.42),
        "dialogue": (249, 256, 0.45),
    }
    if name in tails:
        x, y, peak = tails[name]
        light = (1 + cos(TAU * (t - peak))) / 2
        # The lamp brightens once per gesture; the face is outside this radius.
        for radius in range(33, 2, -1):
            alpha = round(85 * light * (1 - (radius / 34) ** 2) ** 2)
            layer.disc(x, y, radius, (255, 210 + round(34 * (1 - radius / 34)), 108, alpha))
    SCENE_ART[name](layer, t)
    return layer.finish()


def render_story(name):
    return render(name, effects=story_accents, destination=OUT / "story", pose=story_pose)


if __name__ == "__main__":
    (OUT / "story").mkdir(exist_ok=True)
    with ProcessPoolExecutor(max_workers=3) as pool:
        for name, size in pool.map(render_story, SCENES):
            print(name, size, flush=True)

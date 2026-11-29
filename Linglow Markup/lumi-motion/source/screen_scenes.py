"""Paint and export the book, journal and welcome loops for the gallery and app."""

from concurrent.futures import ProcessPoolExecutor
from math import cos, pi, sin
from shutil import copyfile

from PIL import Image, ImageChops, ImageDraw

from render import ART, OUT, SIZE, TAU, InkLayer, ease, save_loop, split_prop
from story import BRASS, CREAM, GREEN, HONEY, JADE, Sprite, curve, glint, place, story_pose


def illustration(name, width):
    with Image.open(ART / f"lumi-{name}.png") as original:
        paint = original.convert("RGBA")
    paint.thumbnail((width, width), Image.Resampling.LANCZOS)
    return paint


def canvas(paint, xy):
    frame = Image.new("RGBA", (SIZE, SIZE))
    frame.alpha_composite(paint, xy)
    return frame


def outline_mask(size, points):
    mask = Image.new("L", (size[0] * 4, size[1] * 4))
    ImageDraw.Draw(mask).polygon([(x * 4, y * 4) for x, y in points], fill=255)
    return mask.resize(size, Image.Resampling.LANCZOS)


def book_frames():
    paint = illustration("reading-book", 256)
    hand = [
        (30, 168),
        (36, 167),
        (41, 169),
        (42, 174),
        (44, 175),
        (46, 185),
        (44, 191),
        (39, 191),
        (33, 187),
        (32, 181),
    ]
    base, palm = split_prop(paint, "book", hand)
    cover = outline_mask(
        paint.size,
        [(25, 140), (64, 166), (72, 169), (129, 158), (134, 164), (140, 201), (87, 225), (42, 207)],
    )
    foreground = base.copy()
    foreground.putalpha(ImageChops.multiply(base.getchannel("A"), cover))
    frames = []
    for i in range(76):
        t = i / 76
        turn = ease(0.10, 0.65, t)
        lift = sin(pi * turn)
        # The leaf hinges at the spine; the painted front cover hides its lower edge.
        # Move out from under Lumi's chin before lifting into the open space on the left.
        lift_left = sin(pi * ease(0.32, 1, turn))
        tip_x = 124 - 95 * turn - 16 * lift
        tip = (tip_x, 155 - 15 * turn - 30 * lift_left + 8 * lift * ease(45, 74, tip_x))
        rim = curve(
            (
                (70, 166),
                (73 - 22 * turn, 160 - 10 * lift_left),
                (tip[0] - 4, tip[1] - 4 * lift),
                tip,
            )
        )
        page = Sprite(*paint.size)
        page.polygon(rim + [(tip[0] + 5, tip[1] + 37), (74, 202)], "#f7ecbc")
        page.line(rim, "#a2854e", 1.35)
        for dy in (5, 10, 16):
            page.line([(x + 1, y + dy) for x, y in rim[7:-4]], "#cfb881", 1.15)
        # Fade into the scanned edges of the resting book at both ends of the turn.
        page_image = page.image.resize(paint.size, Image.Resampling.LANCZOS)
        page_image.putalpha(page_image.getchannel("A").point(lambda a: round(a * min(1, 5 * lift))))
        frame = Image.alpha_composite(base, page_image)
        frame.alpha_composite(foreground)
        turn_hand = palm.rotate(
            -6 * lift, Image.Resampling.BICUBIC, center=(39, 187), translate=(0, -1.5 * lift)
        )
        frame.alpha_composite(turn_hand)
        frame = canvas(frame, (52, 35))
        # A copper-coloured ribbon drops into the crease and settles over the cover.
        ribbon = Sprite(32, 56)
        sway = 3 * sin(TAU * t)
        ribbon.polygon(
            [
                (10, 5),
                (19, 4),
                (21, 34),
                (21 + sway, 46),
                (16 + sway, 42),
                (11 + sway, 48),
                (11, 29),
            ],
            "#b85f41",
        )
        ribbon.line([(12, 6), (13, 30), (13 + sway, 42)], "#f3c080", 1.2)
        mark = ease(0.48, 0.74, t) * (1 - ease(0.88, 1, t))
        accents = InkLayer()
        if mark:
            place(
                accents,
                ribbon,
                90 + 33 * mark,
                175 + 38 * mark,
                scale=0.94,
                angle=13 * (1 - mark),
                opacity=mark,
            )
        glint(accents, 100, 178, 5 * sin(pi * ease(0.63, 0.9, t)))
        frame.alpha_composite(accents.finish())
        frames.append(frame)
    return frames


def journal_frames():
    paint = illustration("writes", 273)
    base, pencil = split_prop(paint, "card")
    frames = []
    for i in range(80):
        t = i / 80
        frame = canvas(story_pose(base, pencil, "card", t), (12, 37))
        diary = Sprite(82, 91)
        diary.paper(6, 11, 69, 71, 7, fill="#c5d6ae", edge=GREEN)
        diary.paper(4, 7, 68, 70, 7, fill=CREAM, edge=GREEN)
        for x in (17, 35, 54):
            diary.line([(x, 4), (x, 12)], BRASS, 2.8)
        diary.line([(11, 18), (65, 18)], "#c6b482", 1.4)
        ink = ease(0.12, 0.31, t) * (1 - ease(0.81, 0.97, t))
        for row in range(2):
            for col in range(4):
                x, y = 17 + 13 * col, 26 + 10 * row
                if row == 1 and col == 2 and ink:
                    diary.disc(x, y, 5.7 * ink, HONEY)
                diary.disc(x, y, 1.8, GREEN)
        diary.line([(13, 66), (63, 66)], GREEN, 1.4)
        for j, (height, color) in enumerate(((9, "#87ad8a"), (15, JADE), (21, "#d69c45"))):
            growth = ease(0.28 + 0.07 * j, 0.53 + 0.07 * j, t) * (1 - ease(0.83, 0.98, t))
            x = 18 + 15 * j
            diary.paper(x, 64 - height * growth, 10, 2 + height * growth, 2, fill=color, edge=color)
        accents = InkLayer()
        place(accents, diary, 266, 120, angle=-3 + 4 * sin(TAU * t))
        glint(accents, 305, 87, 6 * sin(pi * ease(0.55, 0.83, t)))
        frame.alpha_composite(accents.finish())
        frames.append(frame)
    return frames


def welcome_frames():
    paint = illustration("welcome", 256)
    # The open space between the raised hand and cheek makes a clean shoulder pivot.
    mask = outline_mask(
        paint.size,
        [
            (15, 93),
            (47, 92),
            (50, 117),
            (44, 126),
            (54, 134),
            (69, 141),
            (66, 151),
            (55, 152),
            (41, 142),
            (21, 129),
        ],
    )
    arm = paint.copy()
    arm.putalpha(ImageChops.multiply(paint.getchannel("A"), mask))
    body = paint.copy()
    body.putalpha(ImageChops.subtract(paint.getchannel("A"), arm.getchannel("A")))
    frames = []
    for i in range(64):
        t = i / 64
        wave = sin(2 * TAU * t) * sin(pi * ease(0.01, 0.68, t)) ** 2
        angle = -15 * wave
        lifted = arm.rotate(angle, Image.Resampling.BICUBIC, center=(66, 146))
        frame = canvas(Image.alpha_composite(lifted, body), (46, 39))
        accents = InkLayer()
        for j in range(2):
            sweep = ease(0.08 + 0.08 * j, 0.48 + 0.08 * j, t)
            if 0 < sweep < 1:
                arc = curve(
                    ((66 - 6 * j, 127), (55 - 6 * j, 123), (52 - 6 * j, 117), (49 - 6 * j, 110)),
                    max(0, 2 * sweep - 1),
                    min(1, 2 * sweep),
                )
                accents.line(arc, (175, 131, 56, round(220 * sin(pi * sweep))), 2.3)
        light = sin(pi * ease(0.30, 0.82, t)) ** 2
        for radius in range(28, 0, -1):
            alpha = round(81 * light * (1 - radius / 29) ** 1.4)
            accents.disc(206, 251, radius, (255, 225, 122, alpha))
        glint(accents, 236, 240, 7 * light)
        glint(accents, 245, 249, 4 * light)
        frame.alpha_composite(accents.finish())
        frames.append(frame)
    return frames


SCENES = {"book": book_frames, "journal": journal_frames, "welcome": welcome_frames}


def export(name):
    directory = OUT / "story"
    directory.mkdir(exist_ok=True)
    _, size = save_loop(SCENES[name](), name, directory)
    motion = ART.parent / "motion"
    copyfile(directory / f"{name}-compact.webp", motion / f"{name}.webp")
    copyfile(directory / f"{name}-still.webp", motion / f"{name}-still.webp")
    return name, size


if __name__ == "__main__":
    with ProcessPoolExecutor(max_workers=3) as pool:
        for result in pool.map(export, SCENES):
            print(*result, flush=True)

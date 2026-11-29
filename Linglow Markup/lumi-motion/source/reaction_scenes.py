"""Render Lumi's one-shot gestures and the existing empty-state scenes."""
from concurrent.futures import ProcessPoolExecutor
from math import cos, pi, sin
from shutil import copyfile

from PIL import Image, ImageChops, ImageDraw

from render import ART, OUT, STEP_MS, InkLayer, ease
from screen_scenes import canvas, illustration, outline_mask
from story import bezier, curve, glint


OFFSET = (38, 29)
COUNT = {"clap": 38, "support": 36, "trophy": 48}


def separate(image, outline):
    mask = outline_mask(image.size, outline)
    arm = image.copy()
    arm.putalpha(ImageChops.multiply(image.getchannel("A"), mask))
    body = image.copy()
    body.putalpha(ImageChops.multiply(image.getchannel("A"), ImageChops.invert(mask)))
    return body, arm


def arc_marks(ink, paths, progress):
    strength = sin(pi * progress)
    if strength < 0.01:
        return
    color = (164, 115, 44, round(235 * strength))
    for path in paths:
        ink.line(curve(path, 0.65 * progress, min(1, 2.8 * progress)), color, 2.6)


def clap_layers():
    source = illustration("clapping", 280)
    body, rear = separate(source, [
        (46, 140), (65, 141), (75, 144), (79, 146), (82, 152),
        (81.5, 154), (79, 156), (80, 159), (80, 160), (79, 161),
        (80, 165), (81, 172), (83, 177), (85, 180), (84, 183),
        (80, 186), (77, 190), (71, 192), (53, 193),
    ])

    # The forearm was painted over the flank. Restore the narrow edge that
    # peeks out when the rear palm opens. Retain the foreground hand above it.
    patch = Image.new("RGBA", source.size)
    flank = [(84, 157), (88, 168), (88, 187), (80, 191), (71, 194),
             (70, 190), (71, 183), (73, 177), (77, 169)]
    flank_mask = outline_mask(source.size, flank)
    flank_paint = Image.new("RGBA", source.size)
    pen = ImageDraw.Draw(flank_paint)
    for y in range(155, 196):
        color = source.getpixel((85, min(202, 187 + (y - 155) // 4)))
        pen.line([(66, y), (90, y)], fill=color)
    flank_paint.putalpha(flank_mask)
    patch.alpha_composite(flank_paint)

    # Recover the small occluded segment of the lower cheek from its own
    # neighbouring paint. Landmarks and the original visible outline stay fixed.
    cheek_edge = curve(((64, 146), (74, 155), (88, 160), (104, 162.5)))
    cheek = Image.new("RGBA", source.size)
    pen = ImageDraw.Draw(cheek)
    for x in range(58, 100):
        edge_y = min(cheek_edge, key=lambda p: abs(x - p[0]))[1]
        for y in range(138, 163):
            sample_y = round(144.7 - (edge_y - y))
            color = source.getpixel((62, sample_y))
            # Lower rows here belong to the elbow in the original illustration.
            if sample_y <= 146:
                pen.point((x, y), fill=color)
    patch.alpha_composite(cheek)
    # Limit repairs to the removed area; soft alpha recovers the scanned cheek edge.
    removed = ImageChops.subtract(source.getchannel("A"), body.getchannel("A"))
    patch.putalpha(ImageChops.multiply(patch.getchannel("A"), removed))
    patch.alpha_composite(body)
    # Trace the two rear fingertips separately from the cheek they overlap.
    tips = outline_mask(source.size, [
        (52, 157), (63.5, 156.8), (64.5, 152), (67.5, 150.2), (69, 148),
        (71, 147.5), (73.3, 148.4), (74.2, 147.2), (76.5, 146.9),
        (79, 149), (82, 153), (91, 158), (94, 196), (52, 196),
    ])
    rear.putalpha(ImageChops.multiply(rear.getchannel("A"), tips))
    # Keep yellow pixels of the underlying cheek out of the moving fingertips.
    for x in range(60, 83):
        for y in range(140, 154):
            r, g, b, a = rear.getpixel((x, y))
            if a:
                pigment = 1 - ease(107, 158, g)
                rear.putpixel((x, y), (r, g, b, round(a * pigment)))
    return patch, rear


def clap_frames():
    body, hand = clap_layers()
    frames = []
    for i in range(COUNT["clap"]):
        t = i / (COUNT["clap"] - 1)
        # Wind up, tap, separate, tap again. Hold the last contact.
        open_hand = (0.5 + 0.5 * ease(0.01, 0.16, t) - ease(0.16, 0.29, t)
                     + 0.91 * ease(0.32, 0.50, t) - 0.91 * ease(0.51, 0.64, t))
        palm = hand.rotate(30 * open_hand, Image.Resampling.BICUBIC, center=(75, 185))
        frame = canvas(Image.alpha_composite(body, palm), OFFSET)
        ink = InkLayer()
        for hit in (0.265, 0.615):
            p = ease(hit, hit + 0.24, t)
            arc_marks(ink, [
                ((90, 187), (86, 185), (82, 182), (78, 181)),
                ((87, 198), (83, 198), (79, 197), (75, 197)),
                ((89, 207), (85, 208), (81, 211), (79, 213)),
            ], p)
        frame.alpha_composite(ink.finish())
        frames.append(frame)
    return frames


def lifted_arm(name, outline, pivot, angle_at, accents):
    source = illustration(name, 280)
    body, arm = separate(source, outline)
    frames = []
    for angle, ink in zip(angle_at, accents):
        moved = arm.rotate(angle, Image.Resampling.BICUBIC, center=pivot)
        # The shoulder tucks underneath the cheek and body as in the source.
        under = Image.new("RGBA", source.size)
        x, y = pivot
        ImageDraw.Draw(under).ellipse((x-5, y-6, x+8, y+6), fill=source.getpixel((x+3, y+1)))
        under.alpha_composite(moved)
        under.alpha_composite(body)
        frame = canvas(under, OFFSET)
        frame.alpha_composite(ink.finish())
        frames.append(frame)
    return frames


def support_frames():
    angles, accents = [], []
    for i in range(COUNT["support"]):
        t = i / (COUNT["support"] - 1)
        angle = 21 + 3 * ease(0, 0.13, t) - 33 * ease(0.13, 0.51, t) + 5 * ease(0.52, 0.74, t)
        angles.append(angle)
        ink = InkLayer()
        arc_marks(ink, [
            ((55, 148), (49, 146), (45, 143), (41, 142)),
            ((61, 135), (59, 130), (57, 126), (55, 122)),
        ], ease(0.26, 0.65, t))
        glint(ink, 72, 117, 5.5 * sin(pi * ease(0.42, 0.86, t)))
        accents.append(ink)
    return lifted_arm("thumbs-up", [
        (4, 91), (49, 91), (51, 135), (56, 140), (62, 144),
        (68, 147), (73, 150), (77, 152), (77, 153), (74, 156),
        (72, 161), (70, 164), (56, 170), (7, 161),
    ], (73, 155), angles, accents)


def trophy_frames():
    angles, accents = [], []
    pivot = (88, 159)
    for i in range(COUNT["trophy"]):
        t = i / (COUNT["trophy"] - 1)
        angle = 16 + 3 * ease(0, 0.12, t) - 29 * ease(0.12, 0.51, t) + 3 * ease(0.51, 0.69, t)
        angles.append(angle)
        # Sweep a single specular highlight along the top two facets of the star.
        travel = ease(0.47, 0.86, t)
        rim = bezier(travel, (14, 91), (22, 94), (29, 78), (37, 74))
        theta = angle * pi / 180
        dx, dy = rim[0] - pivot[0], rim[1] - pivot[1]
        x = OFFSET[0] + pivot[0] + dx * cos(theta) + dy * sin(theta)
        y = OFFSET[1] + pivot[1] - dx * sin(theta) + dy * cos(theta)
        ink = InkLayer()
        glint(ink, x, y, 8 * sin(pi * travel))
        glint(ink, 63, 99, 4 * sin(pi * ease(0.59, 0.87, t)))
        accents.append(ink)
    return lifted_arm("with-reward-cup", [
        (1, 58), (70, 58), (65, 127), (62, 138), (68, 143),
        (73, 146), (78, 149), (84, 153), (91, 155), (94, 157), (90, 161),
        (88, 166), (76, 172), (4, 179),
    ], pivot, angles, accents)


SCENES = {"clap": clap_frames, "support": support_frames, "trophy": trophy_frames}


def export(name):
    directory = OUT / "story"
    directory.mkdir(exist_ok=True)
    frames = SCENES[name]()
    frames[-1].save(directory / f"{name}-still.webp", quality=88, method=6)
    for suffix, images, step in [
        ("", frames, STEP_MS),
        ("-compact", [f.resize((168, 168), Image.Resampling.LANCZOS) for f in frames[::2]], STEP_MS * 2),
    ]:
        images[0].save(directory / f"{name}{suffix}.webp", save_all=True, append_images=images[1:],
                       duration=step, loop=1, lossless=True, method=4)
    app = ART.parent / "motion"
    copyfile(directory / f"{name}-compact.webp", app / f"{name}.webp")
    copyfile(directory / f"{name}-still.webp", app / f"{name}-still.webp")


def one_playback_copy(name):
    # WebP ANIM stores a 16-bit loop count after its four-byte background
    # colour. Change only that header so the original artwork stays identical.
    app = ART.parent / "motion"
    data = bytearray((app / f"{name}.webp").read_bytes())
    pos = 12
    while pos + 8 <= len(data):
        size = int.from_bytes(data[pos + 4:pos + 8], "little")
        if data[pos:pos + 4] == b"ANIM" and size == 6:
            data[pos + 12:pos + 14] = b"\x01\x00"
            (app / f"{name}-once.webp").write_bytes(data)
            return
        pos += 8 + size + (size % 2)
    raise ValueError(f"Missing animation header in {name}.webp")


if __name__ == "__main__":
    with ProcessPoolExecutor(max_workers=3) as pool:
        list(pool.map(export, SCENES))
    for reuse in ("card", "book"):
        one_playback_copy(reuse)

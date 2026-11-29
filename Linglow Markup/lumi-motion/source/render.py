"""Render transparent Lumi loading loops and gallery posters with Pillow."""
from concurrent.futures import ProcessPoolExecutor
from math import cos, exp, pi, sin
from pathlib import Path

from PIL import Image, ImageChops, ImageDraw

ROOT = Path(__file__).resolve().parents[1]
ART = ROOT.parents[1] / "webapp/src/assets/linglow/art"
OUT = ROOT / "assets"
SIZE = 336
TAU = 2 * pi
STEP_MS = 50
OLIVE = "#647949"
INK = "#4c5b3a"
GOLD = "#c29236"
PAPER = "#fff9e3"
TEAL = "#588a7b"

# Source image, displayed edge length, offset, loop length in frames.
SCENES = {
    "card": ("writes", 273, (16, 34), 72),
    "plan": ("map", 275, (18, 36), 84),
    "search": ("dictionary", 239, (24, 44), 76),
    "check": ("with-pencil-and-checklist", 274, (18, 34), 68),
    "dialogue": ("with-cofee-and-conversation-baloon", 285, (37, 29), 80),
    "audio": ("hearing", 277, (10, 34), 64),
}


def ease(a, b, t):
    v = min(1, max(0, (t-a)/(b-a)))
    return v*v*(3-2*v)


# Outlines in pixels at each pose's drawing size, including the prop and its hand.
# Where a hand crosses the face, it is a separate foreground layer.
PROPS = {
    "card": [(43,130),(56,129),(72,171),(81,173),(84,174),(78,185),
             (78,192),(76,196),(80,211),(77,213),(69,198),(60,200),
             (53,197),(49,192),(48,170),(56,168)],
    "search": [(32,144),(49,141),(51,136),(56,131),(61,128),(67,127),
               (72,129),(79,132),(85,136),(89,141),(92,148),(92,155),
               (90,161),(86,165),(80,167),(72,166),(65,164),(60,162),
               (55,166),(51,169),(49,174),(47,176),(41,176),(39,173),
               (39,169),(32,167)],
    "check": [(26,90),(40,90),(60,131),(63,134),(66,143),(67,148),
              (70,150),(68,164),(67,169),(70,182),(47,185),(28,161)],
    "dialogue": [(29,148),(89,148),(94,158),(96,176),(98,177),(96,189),
                 (85,190),(77,190),(76,196),(33,200)],
    "audio": [(146,126),(150,124),(155,126),(157,125),(157,116),(158,112),
              (160,110),(163,110),(164,112),(166,109),(169,109),(171,111),
              (172,115),(175,115),(178,118),(179,122),(178,135),(176,139),
              (173,143),(170,145),(166,146),(160,146),(156,144),(152,141),
              (150,136),(147,134),(145,131)],
}


def split_prop(source, name, outline=None):
    """Recover the small strip of drawing that becomes visible behind a moving prop."""
    scale = 4
    mask = Image.new("L", (source.width * scale, source.height * scale))
    ImageDraw.Draw(mask).polygon([(x*scale, y*scale) for x, y in (outline or PROPS[name])], fill=255)
    mask = mask.resize(source.size, Image.Resampling.LANCZOS)
    layer = source.copy()
    layer.putalpha(ImageChops.multiply(source.getchannel("A"), mask))

    # Extend nearby premultiplied paint into the cutout, keeping transparent
    # neighbours transparent. Only a few pixels of this plate are ever revealed.
    plate = source.convert("RGBa")
    paint = plate.load()
    hidden = layer.getchannel("A")
    left, top, right, bottom = hidden.getbbox()
    holes = {(x,y) for y in range(top,bottom) for x in range(left,right)
             if hidden.getpixel((x,y)) > 2}
    while holes:
        ring = {}
        for x, y in holes:
            neighbours = [paint[p] for p in ((x-1,y),(x+1,y),(x,y-1),(x,y+1)) if p not in holes]
            if neighbours:
                ring[x,y] = tuple(round(sum(c)/len(c)) for c in zip(*neighbours))
        for p, color in ring.items():
            paint[p] = color
        holes.difference_update(ring)
    # Leave the original pixels outside the cutout untouched by premultiplication.
    base = source.copy()
    base.paste(plate.convert("RGBA"), mask=hidden.point(lambda a: 255 if a > 2 else 0))
    return base, layer


def wings_and_antennae(source, name, t):
    """Keep the approved map motion. In other poses, move only the free tips."""
    w, h = source.size
    phase = TAU*t
    breath = sin(phase)
    flutter = sin(2*phase + .35)
    controls = [
        (.28, .12, .13, .15, 5*flutter, -2*breath),
        (.64, .12, .13, .15, -4*flutter, -2*breath),
        (.49, .42, .29, .25, 2.8*breath, -3.8*breath),
        (.84, .47, .13, .24, 6.1*flutter, -3.8*flutter),
    ]
    xs = list(range(0, w, 14)) + [w]
    ys = list(range(0, h, 14)) + [h]
    if name == "plan":
        controls += [(.20, .64, .14, .12, 3.4*breath, -7*breath),
                     (.47, .72, .18, .12, -1.6*breath, 2*breath)]
    else:
        # Add vertices at the fixed edges so a neighbouring mesh cell cannot
        # interpolate wing or antenna motion back into a cheek or the forehead.
        wing_x, antenna_y = {"card":(198,51), "check":(198,52),
                             "search":(171,38), "dialogue":(212,61)}[name]
        xs = sorted(set(xs + [wing_x]))
        ys = sorted(set(ys + [antenna_y]))
    vertices = {}
    for y in ys:
        for x in xs:
            dx = dy = 0
            for cx, cy, sx, sy, mx, my in controls:
                weight = exp(-((x/w-cx)/sx)**2-((y/h-cy)/sy)**2)
                dx += weight*mx
                dy += weight*my
            if name != "plan":
                tips = max(1-ease(antenna_y-14, antenna_y, y), ease(wing_x, wing_x+18, x))
                dx *= tips
                dy *= tips
            vertices[x,y] = (x-dx,y-dy)
    mesh = []
    for y0, y1 in zip(ys, ys[1:]):
        for x0, x1 in zip(xs, xs[1:]):
            points = (vertices[x0,y0], vertices[x0,y1], vertices[x1,y1], vertices[x1,y0])
            mesh.append(((x0,y0,x1,y1), sum(points, ())))
    return source.transform(source.size, Image.Transform.MESH, mesh, Image.Resampling.BICUBIC)


def puppet(base, prop, name, t):
    if name == "plan":
        return wings_and_antennae(base, name, t)
    if name == "audio":
        # Pure vertical translation. The wave, fingers and sleeve are the only
        # places where pixels should change, including at the extremes.
        down = 3.5 * (1-cos(TAU*t))/2
        hand = prop.transform(prop.size, Image.Transform.AFFINE,
                              (1,0,0,0,1,-down), Image.Resampling.BICUBIC)
        return Image.alpha_composite(base, hand)

    phase = TAU*t
    if name == "card":
        stroke = sin(3*phase) * (1-ease(.60,.84,t))
        pivot, angle, offset = (83,179), 3.2*stroke, (1.4*stroke,0)
    elif name == "check":
        pivot, angle, offset = (68,158), 3.4*sin(2*phase), (0,0)
    elif name == "search":
        pivot, angle, offset = (55,160), 1.5*sin(phase), (1.0*sin(phase),0)
    else:
        sip = ease(.10,.32,t)*(1-ease(.39,.65,t))
        pivot, angle, offset = (96,183), -4.5*sip, (0,0)
    moving = prop.rotate(angle, Image.Resampling.BICUBIC, center=pivot, translate=offset)
    return Image.alpha_composite(wings_and_antennae(base, name, t), moving)


class InkLayer:
    """Draw motion accents at twice the output resolution."""
    def __init__(self):
        self.image = Image.new("RGBA", (SIZE*2, SIZE*2))
        self.pen = ImageDraw.Draw(self.image)

    def line(self, points, color=INK, width=2):
        if len(points) < 2:
            return
        p = [(round(x*2), round(y*2)) for x,y in points]
        self.pen.line(p, fill=color, width=round(width*2), joint="curve")
        r = width
        for x,y in (p[0],p[-1]):
            self.pen.ellipse((x-r,y-r,x+r,y+r), fill=color)

    def disc(self, x, y, r, fill, outline=None, width=1):
        self.pen.ellipse(((x-r)*2,(y-r)*2,(x+r)*2,(y+r)*2), fill, outline, round(width*2))

    def paper(self, x, y, w, h, r=5, fill=PAPER, edge=OLIVE):
        self.pen.rounded_rectangle((x*2,y*2,(x+w)*2,(y+h)*2), round(r*2), fill, edge, 3)

    def shine(self, x, y, r, color=GOLD):
        if r < 1:
            return
        pts = [(0,-r),(.25*r,-.25*r),(r,0),(.25*r,.25*r),(0,r),(-.25*r,.25*r),(-r,0),(-.25*r,-.25*r)]
        self.pen.polygon([((x+dx)*2,(y+dy)*2) for dx,dy in pts], fill=color)

    def finish(self):
        return self.image.resize((SIZE,SIZE), Image.Resampling.LANCZOS)


def accents(name, t):
    a = InkLayer()
    wave = sin(TAU*t)
    blink = (1-cos(TAU*t))/2
    if name == "card":
        # A freshly written card rises out of the notebook and settles into its stack.
        y = 105 - 13*blink
        a.paper(239, y+10, 47, 56, fill="#d8dec1")
        a.paper(233, y+5, 47, 57, fill="#e8e8c8")
        a.paper(226, y, 48, 58)
        # Illustrated leaf on its front, then the two lines of the definition.
        a.line([(236,y+23),(240,y+14),(251,y+12),(248,y+20),(241,y+24),(236,y+23)], OLIVE, 2)
        a.line([(236,y+24),(246,y+16)],OLIVE,1.3)
        for i, length in enumerate((26,19)):
            k = ease(.08+.24*i,.44+.22*i,t)*(1-ease(.84,1,t))
            if k > .01:
                a.line([(236,y+35+i*8),(236+k*length,y+35+i*8)],OLIVE,2)
        a.shine(285, y-5, 6*blink)
    elif name == "plan":
        # Bends in the path follow a folded map. The final stop lights up on arrival.
        points = [(213,148),(218,135),(228,130),(243,131),(255,124),(258,114),(254,102),(257,90),(271,83)]
        travel = ease(.03,.77,t)*(1-ease(.91,1,t))
        for i in range(len(points)-1):
            x,y=points[i]; u,v=points[i+1]
            a.disc(x,y,2.1,"#9ea786")
            k=min(1,max(0,travel*(len(points)-1)-i))
            if k:
                a.line([(x,y),(x+(u-x)*k,y+(v-y)*k)],OLIVE,2.7)
        a.disc(271,83,5,PAPER,OLIVE,1.7)
        if travel > .8:
            a.disc(271,83,2.6*ease(.8,1,travel),GOLD)
        a.line([(272,78),(272,57)],INK,2)
        a.line([(273,58),(287,60+2*wave),(282,66),(273,65)],GOLD,2)
    elif name == "search":
        # Dictionary index; Lumi settles briefly on each of the three entries.
        y=102
        a.paper(241,y,52,57,fill="#fbf7e6",edge="#8c9b72")
        sel=(1-cos(TAU*t))*1.0
        a.paper(245,y+6+sel*15,44,13,r=3,fill="#d3e6bd",edge="#a2b491")
        for i,l in enumerate((21,15,24)):
            a.disc(251,y+12+i*15,1.7,TEAL)
            a.line([(257,y+12+i*15),(257+l,y+12+i*15)],OLIVE,1.8)
        a.shine(298,98,4.5*blink,TEAL)
    elif name == "check":
        # The pencil makes two strokes of a proofreader's tick inside a wax seal.
        y = 113 - 4*blink
        a.disc(264,y,18.5,"#e7edcb",OLIVE,2)
        a.disc(264,y,14.5,None,"#b5c193",1)
        k=ease(.05,.37,t)*(1-ease(.80,1,t))
        j=ease(.33,.61,t)*(1-ease(.80,1,t))
        if k: a.line([(255,y),(255+6*k,y+6*k)],OLIVE,3.4)
        if j: a.line([(261,y+6),(261+12*j,y+6-14*j)],OLIVE,3.4)
        a.shine(285,y-17,5*blink,GOLD)
    elif name == "dialogue":
        # A reply grows one dot at a time while a curl of steam rises from the cup.
        y=128-4*blink
        a.paper(7,y,46,30,r=13,fill="#e2edd7",edge=TEAL)
        a.line([(43,y+27),(47,y+34),(37,y+29)],TEAL,1.6)
        for i in range(3):
            lift=(1-cos(TAU*(t-i*.13)))/2
            a.disc(20+i*10,y+16-4*lift,2+1.3*lift,TEAL)
        for i in range(2):
            p=(t+i*.45)%1
            alpha=int(145*sin(pi*p))
            pts=[(97+i*7+2*sin(k*.65+TAU*p),181-11*p-k*1.1) for k in range(8)]
            a.line(pts,(143,111,61,alpha),1.4)
    elif name == "audio":
        # Incoming sound travels across the waveform towards the listening ear.
        for i in range(9):
            env=sin(pi*(i+1)/10)
            value=(1+cos(TAU*(2*t+i*.135)))/2
            h=2.5+env*(4+19*value)
            x=214+i*8
            a.line([(x,156-h),(x,156+h)],TEAL if i%3 else OLIVE,3.3)
        for i in range(2):
            a.disc(290+i*7,156,1.5,"#8da88a")
    return a.finish()


def render(name, effects=accents, destination=OUT, pose=puppet):
    filename, width, (ox,oy), count = SCENES[name]
    path = ROOT/"source/lumi-dictionary.webp" if name=="search" else ART/f"lumi-{filename}.png"
    with Image.open(path) as original:
        source = original.convert("RGBA")
    source.thumbnail((width,width), Image.Resampling.LANCZOS)
    base, prop = (source, None) if name == "plan" else split_prop(source, name)
    frames=[]
    for i in range(count):
        t=i/count
        frame=Image.new("RGBA",(SIZE,SIZE))
        frame.alpha_composite(pose(base,prop,name,t),(ox,oy))
        frame.alpha_composite(effects(name,t))
        frames.append(frame)
    return save_loop(frames, name, destination)


def save_loop(frames, name, destination):
    frames[len(frames)//2].save(destination/f"{name}-still.webp",quality=88,method=6)
    # In the audio loop the stationary paint extends behind the palm. Lossless
    # frames keep even that narrow stationary edge identical after decoding.
    lossless = name == "audio"
    frames[0].save(destination/f"{name}.webp",save_all=True,append_images=frames[1:],
                   duration=STEP_MS,loop=0,lossless=lossless,quality=77,method=5,alpha_quality=90)
    compact = [frame.resize((168,168), Image.Resampling.LANCZOS) for frame in frames[::2]]
    compact[0].save(destination/f"{name}-compact.webp", save_all=True, append_images=compact[1:],
                    duration=STEP_MS*2, loop=0, lossless=lossless, quality=76, method=5)
    return name, (destination/f"{name}.webp").stat().st_size


if __name__ == "__main__":
    OUT.mkdir(exist_ok=True)
    with ProcessPoolExecutor(max_workers=3) as pool:
        for result in pool.map(render, SCENES):
            print(*result, flush=True)

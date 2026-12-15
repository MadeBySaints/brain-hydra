"""Build every BrainHydra icon from the master logo.

Usage:
  python bin/make-icons.py                 # regenerate from assets/brainhydra-logo.png
  python bin/make-icons.py --master SRC    # first rebuild the master from raw artwork
                                           # SRC (jpg/png) on an opaque white background
"""
import sys
from pathlib import Path
from PIL import Image, ImageChops, ImageDraw, ImageFilter, ImageFont

ROOT = Path(__file__).resolve().parent.parent
ASSETS = ROOT / "assets"
MASTER = ASSETS / "brainhydra-logo.png"
WEB = ROOT / "internal" / "server" / "web"
PKG = ROOT / "pkgbuild"
BG = (13, 11, 20, 255)
RESAMPLE = Image.LANCZOS
FONTS = Path("C:/Windows/Fonts")


def build_master(src):
    im = Image.open(src).convert("RGB")
    w, h = im.size
    r, g, b = im.split()
    mn = ImageChops.darker(ImageChops.darker(r, g), b)
    mask = mn.point(lambda v: 255 if v >= 232 else 0)  # near-white
    border = [(x, 0) for x in range(w)] + [(x, h - 1) for x in range(w)] + \
             [(0, y) for y in range(h)] + [(w - 1, y) for y in range(h)]
    for p in border:  # only white connected to the edge is background
        if mask.getpixel(p) == 255:
            ImageDraw.floodfill(mask, p, 128)
    alpha = mask.point(lambda v: 0 if v == 128 else 255)
    alpha = alpha.filter(ImageFilter.MinFilter(3)).filter(ImageFilter.GaussianBlur(1.0))
    rgba = im.convert("RGBA")
    rgba.putalpha(alpha)
    rgba = rgba.crop(alpha.point(lambda v: 255 if v > 8 else 0).getbbox())
    cw, ch = rgba.size
    side = int(round(max(cw, ch) / 0.88))  # ~6% padding each side
    sq = Image.new("RGBA", (side, side), (0, 0, 0, 0))
    sq.paste(rgba, ((side - cw) // 2, (side - ch) // 2))
    sq.resize((1024, 1024), RESAMPLE).save(MASTER, optimize=True)


def sized(master, n):
    return master.resize((n, n), RESAMPLE)


def small(master, n):
    # Small sizes get a light sharpen so the three colours stay crisp.
    return sized(master, n).filter(ImageFilter.UnsharpMask(radius=0.6, percent=140, threshold=2))


def font(names, size):
    for n in names:
        try:
            return ImageFont.truetype(str(FONTS / n), size)
        except OSError:
            continue
    return ImageFont.load_default()


def social_preview(master):
    W, H = 1280, 640
    img = Image.new("RGBA", (W, H), BG)
    # soft teal glow behind the logo
    glow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(glow).ellipse((W // 2 - 330, 20, W // 2 + 330, 420), fill=(40, 140, 170, 55))
    img.alpha_composite(glow.filter(ImageFilter.GaussianBlur(90)))
    logo = sized(master, 330)
    img.alpha_composite(logo, ((W - 330) // 2, 36))
    d = ImageDraw.Draw(img)
    title_f = font(["segoeuib.ttf", "seguisb.ttf", "arialbd.ttf"], 78)
    tag_f = font(["segoeui.ttf", "arial.ttf"], 34)
    title, tag = "BrainHydra", "A local brain for your coding agents"
    tw = d.textlength(title, font=title_f)
    d.text(((W - tw) / 2, 384), title, font=title_f, fill=(240, 244, 250, 255))
    gw = d.textlength(tag, font=tag_f)
    d.text(((W - gw) / 2, 500), tag, font=tag_f, fill=(150, 168, 190, 255))
    img.convert("RGB").save(ASSETS / "social-preview.png", optimize=True)


def main():
    if "--master" in sys.argv:
        build_master(sys.argv[sys.argv.index("--master") + 1])
    master = Image.open(MASTER).convert("RGBA")
    assert master.size == (1024, 1024)
    for d in (ASSETS, WEB, PKG):
        d.mkdir(parents=True, exist_ok=True)
    # Each ICO frame is resized (and sharpened when tiny) explicitly; Pillow
    # embeds the frames given via append_images instead of resampling itself.
    sizes = (16, 24, 32, 48, 64, 128, 256)
    frames = [small(master, s) if s <= 32 else sized(master, s) for s in sizes]
    frames[-1].save(PKG / "brainhydra.ico", format="ICO", sizes=[(s, s) for s in sizes],
                    append_images=frames[:-1])
    small(master, 64).save(WEB / "favicon.png", optimize=True)
    sized(master, 256).save(WEB / "logo.png", optimize=True)
    small(master, 32).save(ASSETS / "brainhydra-tray.png", optimize=True)
    social_preview(master)


if __name__ == "__main__":
    main()

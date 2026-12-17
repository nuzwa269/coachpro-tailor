import sys
from PIL import Image, ImageDraw, ImageFont
def make(text, bg, out):
    S = 1024
    im = Image.new('RGBA', (S, S), (0, 0, 0, 0)); d = ImageDraw.Draw(im)
    d.rounded_rectangle([40, 40, S - 40, S - 40], radius=200, fill=bg)
    f = ImageFont.truetype('/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf', 470 if len(text) == 2 else 380)
    d.text((S / 2, S / 2 - 50), text, font=f, fill=(255, 255, 255, 255), anchor='mm')
    for x in range(170, S - 170, 90):
        d.rounded_rectangle([x, 776, x + 55, 804], radius=14, fill=(232, 176, 92, 255) if text == 'CT' else (255, 255, 255, 255))
    for s in (256, 128, 64, 48, 32, 24, 16):
        im.resize((s, s), Image.LANCZOS).save(f'{out}/icon{s}.png')
make('CT', (29, 92, 99, 255), sys.argv[1])
make('KEY', (154, 98, 0, 255), sys.argv[2])

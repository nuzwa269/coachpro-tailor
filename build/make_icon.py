import sys
from PIL import Image, ImageDraw, ImageFont
S = 1024
im = Image.new('RGBA', (S, S), (0, 0, 0, 0))
d = ImageDraw.Draw(im)
d.rounded_rectangle([40, 40, S - 40, S - 40], radius=200, fill=(29, 92, 99, 255))
f = ImageFont.truetype('/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf', 470)
d.text((S / 2, S / 2 - 50), 'CT', font=f, fill=(255, 255, 255, 255), anchor='mm')
# a dashed "stitch" line under the letters
y = 790
for x in range(170, S - 170, 90):
    d.rounded_rectangle([x, y - 14, x + 55, y + 14], radius=14, fill=(232, 176, 92, 255))
im.resize((256, 256), Image.LANCZOS).save(sys.argv[1] + '/icon.png')
im.save(sys.argv[2], sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)])

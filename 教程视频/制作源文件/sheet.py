import sys, glob
from PIL import Image, ImageDraw
files = sorted(glob.glob("/tmp/rec/v3/out/shots/*.png"))
W = int(sys.argv[2]); cols = int(sys.argv[3]); H = W*9//16
rows = (len(files) + cols - 1) // cols
im = Image.new("RGB", (W*cols, H*rows), "white"); d = ImageDraw.Draw(im)
for i, f in enumerate(files):
    im.paste(Image.open(f).convert("RGB").resize((W, H)), ((i % cols)*W, (i//cols)*H))
    d.text(((i % cols)*W+8, (i//cols)*H+8), f.split("/")[-1], fill="red")
im.save(sys.argv[1], quality=88)

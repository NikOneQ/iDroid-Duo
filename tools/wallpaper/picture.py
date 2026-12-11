#!/usr/bin/env python3
# SPDX-License-Identifier: GPL-3.0-or-later
# picture.py WALLPAPER IMAGE [NAME]: makes a copy of 7420.Clownfish-393w-852h@3x~iphone.wallpaper
# (three layered documents of 393 x 852 points, which iOS scales to fill a panel) show one picture.
# The iPhone Duo's own layout of it (7420.Clownfish-V68.wallpaper, a ParameterizedCA) has to be out
# of its collection: iOS prefers it, and its back layer is not drawn here.
# The picture is made 1440 x 2048: a larger one costs frames, as the GPU's guest side compares
# all of its memory at each of them. The panels show its middle: the inner one .94 of the width and
# .46 of the height, the outer one .94 and .95.
import glob,os,plistlib,re,sys
from PIL import Image,ImageOps
w,pic=sys.argv[1],sys.argv[2];W,H=1440,2048;k=420/W
im=ImageOps.fit(ImageOps.exif_transpose(Image.open(pic)).convert('RGB'),(W,H),Image.LANCZOS)
for ca in glob.glob(w+'/*.ca'):
    for f in glob.glob(ca+'/assets/*'): os.remove(f)
    c=open(ca+'/main.caml').read()
    if '_Background' in os.path.basename(ca):
        im.save(ca+'/assets/Background.png')  # (a JPEG is not drawn here)
        for a,b in (('assets/Background.HEIC','assets/Background.png'),('bounds="0 -75.52 2300 4400"','bounds="0 0 %d %d"'%(W,H)),('bounds="0 0 2300 3020"','bounds="0 0 %d %d"'%(W,H)),
                    ('scale(0.221692, 0.221692, 1)','scale(%f, %f, 1)'%(k,k)),('translate(0, 15, 0)','translate(0, 40, 0)'),
                    ('<value type="integer" value="-75"/>','<value type="integer" value="-40"/>'),('<value type="integer" value="15"/>','<value type="integer" value="40"/>')):
            assert a in c,a; c=c.replace(a,b)
    else: c=re.sub(r'\s*<contents type="CGImage"[^>]*/>','',c)
    open(ca+'/main.caml','w').write(c)
t=im.resize((1,1),Image.BOX).getpixel((0,0));p=w+'/Wallpaper.plist';d=plistlib.load(open(p,'rb'))
d['preferredProminentColor']=dict.fromkeys(('default','dark'),'#%02X%02X%02X'%t)
if len(sys.argv)>3: d['assets']['lockAndHome']['default']['name']=d['name']=sys.argv[3]
plistlib.dump(d,open(p,'wb'),fmt=plistlib.FMT_BINARY)

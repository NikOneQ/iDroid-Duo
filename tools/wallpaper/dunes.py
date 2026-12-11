# dunes.py OUT.jpg: the dunes, (picture.py: 2880 x 4096)
import math,random,sys
from PIL import Image,ImageDraw,ImageFilter,ImageChops
W,H,O=2880,4096,599; random.seed(5)
def lerp(a,b,t): return tuple(int(x+(y-x)*t) for x,y in zip(a,b))
def vgrad(stops):  # (y, colour)
    im=Image.new('RGB',(1,H))
    for y in range(H):
        if y<=stops[0][0]: c=stops[0][1]
        elif y>=stops[-1][0]: c=stops[-1][1]
        else:
            for (p,a),(q,b) in zip(stops,stops[1:]):
                if p<=y<=q: c=lerp(a,b,(y-p)/(q-p)); break
        im.putpixel((0,y),c)
    return im.resize((W,H))
Y=lambda f: f*W+O
im=vgrad([(0,(8,10,34)),(Y(0),(18,22,58)),(Y(.22),(58,48,112)),(Y(.38),(150,82,136)),(Y(.50),(236,132,112)),(Y(.58),(255,190,128))])
c=W//4; sun=Image.new('L',(c,H//4),0); d=ImageDraw.Draw(sun); cy=Y(.50)/4
for r in range(360,0,-2): d.ellipse((c*.63-r,cy-r,c*.63+r,cy+r),fill=int(150*(1-r/360)**2))
im=Image.composite(Image.new('RGB',(W,H),(255,232,190)),im,sun.resize((W,H),Image.BICUBIC))
def ridge(base,amp,ph,k): return [Y(base)+amp*(math.sin(k*x/W*math.tau+ph)+.45*math.sin(2.3*k*x/W*math.tau+ph*1.7)) for x in range(0,W+8,8)]
def dune(im,ys,top,bot,light,soft):
    m=Image.new('L',(W,H),0); ImageDraw.Draw(m).polygon([(i*8,y) for i,y in enumerate(ys)]+[(W,H),(0,H)],fill=255)
    m=m.filter(ImageFilter.GaussianBlur(soft)); g=vgrad([(min(ys),top),(min(ys)+980,bot)])
    s=Image.new('L',(W//4,H//4),0); ds=ImageDraw.Draw(s)
    for i in range(len(ys)-1):
        a=max(0,min(1,.5-(ys[i+1]-ys[i])/8*2.2))
        for j in range(90): ds.line((i*2,ys[i]/4+j,i*2+2,ys[i]/4+j),fill=int(170*a*(1-j/90)**1.6))
    g=Image.composite(Image.new('RGB',(W,H),light),g,s.filter(ImageFilter.GaussianBlur(5)).resize((W,H),Image.BICUBIC))
    return Image.composite(g,im,m)
for a in ((ridge(.535,26,.6,1.3),(206,120,128),(150,78,112),(255,190,150),3),(ridge(.585,46,2.2,1.),(186,92,104),(112,54,92),(255,168,120),2),
          (ridge(.665,74,4.2,.8),(150,66,84),(74,36,72),(250,142,98),1.5),(ridge(.79,92,.9,.65),(104,44,68),(38,20,48),(214,104,82),1.5),
          (ridge(.97,110,3.4,.6),(66,28,54),(16,9,28),(168,78,72),1.5)): im=dune(im,*a)
n=Image.effect_noise((W,H),9).convert('L'); im=Image.blend(im,ImageChops.overlay(im,Image.merge('RGB',(n,n,n))),.35)
im.save(sys.argv[1],quality=93)

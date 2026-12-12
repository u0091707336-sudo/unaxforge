from PIL import Image, ImageChops, ImageDraw, ImageFilter
U='/mnt/user-data/uploads/'
logo=Image.open(U+'1796926525946_image.png').convert('RGB')
mock=Image.open(U+'1796926644750_image.png').convert('RGB')
# sidebar logo: dark background, blended with "screen" in CSS
mock.crop((22,40,260,212)).save('web/logo.png')
w,h=mock.size
mock.crop((862,121,1633,420)).save('web/hero.jpg',quality=92)
# icon: UF emblem on rounded dark tile
e=logo.crop((335,125,1215,565))
m=Image.new('L',e.size,0); ImageDraw.Draw(m).ellipse((30,25,850,415),fill=255); m=m.filter(ImageFilter.GaussianBlur(18))
e=Image.composite(e,Image.new('RGB',e.size,(9,9,18)),m)
tile=Image.new('RGB',(900,900),(9,9,18)); tile.paste(e,(10,230))
a=Image.new('L',(900,900),0); ImageDraw.Draw(a).rounded_rectangle((0,0,899,899),180,fill=255)
ic=tile.convert('RGBA'); ic.putalpha(a); ic=ic.resize((256,256),Image.LANCZOS)
ic.save('web/icon.png'); ic.save('web/icon.ico',sizes=[(16,16),(32,32),(48,48),(64,64),(128,128),(256,256)])


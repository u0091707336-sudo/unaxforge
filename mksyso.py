import struct
ico=open('web/icon.ico','rb').read()
n=struct.unpack_from('<H',ico,4)[0]
imgs=[]; grp=struct.pack('<HHH',0,1,n)
for i in range(n):
    w,h,c,r,p,b,size,off=struct.unpack_from('<BBBBHHII',ico,6+16*i)
    imgs.append(ico[off:off+size]); grp+=struct.pack('<BBBBHHIH',w,h,c,r,p,b,size,i+1)
res=[(3,[(i+1,d) for i,d in enumerate(imgs)]),(14,[(1,grp)])]
dirsize=lambda k:16+8*k
total=sum(len(v) for _,v in res)
off_type=dirsize(len(res)); off_name=[]; o=off_type
for _,v in res: off_name.append(o); o+=dirsize(len(v))
off_lang=o; off_entry=off_lang+total*dirsize(1); off_data=off_entry+total*16
head=lambda k:struct.pack('<IIHHHH',0,0,0,0,0,k)
root=head(len(res)); names=b''; langs=b''; entries=b''; data=b''; relocs=[]; k=0
for (t,v),no in zip(res,off_name):
    root+=struct.pack('<II',t,0x80000000|no)
    names+=head(len(v))
    for i,d in v:
        names+=struct.pack('<II',i,0x80000000|(off_lang+k*24))
        langs+=head(1)+struct.pack('<II',1033,off_entry+k*16)
        relocs.append(off_entry+k*16)
        entries+=struct.pack('<IIII',off_data+len(data),len(d),0,0)
        data+=d+b'\0'*(-len(d)%8); k+=1
sec=root+names+langs+entries+data
raw=20+40; rel=raw+len(sec); sym=rel+10*len(relocs)
coff=struct.pack('<HHIIIHH',0x8664,1,0,sym,1,0,0)
coff+=struct.pack('<8sIIIIIIHHI',b'.rsrc',0,0,len(sec),raw,rel,0,len(relocs),0,0x40000040)
coff+=sec+b''.join(struct.pack('<IIH',a,0,3) for a in relocs)
coff+=struct.pack('<8sIhHBB',b'.rsrc',0,1,0,3,0)+struct.pack('<I',4)
open('rsrc_windows_amd64.syso','wb').write(coff)


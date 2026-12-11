#!/usr/bin/env python3
# wallpaper.py STORE N: makes wallpaper N of WallpaperKit's collections (7565 iOS 17, 7420 Clownfish, 5010,
# 7365) the Lock Screen's, and the Home Screen's, in PosterBoard's store (its directory .../61), iOS stopped
import sys,glob,os,shutil,sqlite3
st,n=sys.argv[1],sys.argv[2];E=st+'/Extensions/'
P='com.apple.WallpaperKit.CollectionsPoster'
d=sqlite3.connect(glob.glob(st+'/*.sqlite3')[0])
u,prov=d.execute("select p.UUID,p.providerId from poster p join posterAttributes a on a.posterUUID=p.UUID where a.roleId='PRPosterRoleLockScreen' and a.attributeIdentifier='SELECTED'").fetchone()
src=[os.path.dirname(f) for f in glob.glob(E+P+'/descriptors/*/com.apple.posterkit.provider.descriptor.identifier') if open(f).read().strip()==n][0]
old=E+prov+'/configurations/'+u;new=E+P+'/configurations/'+u
keep=old if os.path.isdir(old) else None
tmp=new+'.new';shutil.rmtree(tmp,ignore_errors=True);shutil.copytree(src,tmp)
ver=lambda d: d+'/versions/'+max(os.listdir(d+'/versions'),key=int)  # each has one or more
V=ver(tmp)
if keep:  # the clock's style and the Home Screen's settings stay
    for r,_,fs in os.walk(ver(keep)):
        rel=os.path.relpath(r,ver(keep))
        if rel.startswith(('contents','scratch')): continue
        for f in (f for f in fs if not f.startswith('RuntimeSnapshot')):  # (pictures of the one before)
            os.makedirs(V+'/'+rel,exist_ok=True);shutil.copy(r+'/'+f,V+'/'+rel+'/'+f)
    shutil.rmtree(keep)
os.rename(tmp,new)
d.execute('update poster set providerId=? where UUID=?',(P,u));d.commit();d.execute('pragma wal_checkpoint(truncate)');d.close()
print(u,prov,'->',P,n)

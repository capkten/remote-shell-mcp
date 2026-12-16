const {app,BrowserWindow,Tray,Menu,nativeImage,dialog}=require('electron');
const {spawn}=require('node:child_process');const fs=require('node:fs');const path=require('node:path');
app.setName('Remote Shell');app.setPath('userData',process.env.REMOTE_SHELL_DESKTOP_DATA||path.join(app.getPath('appData'),'RemoteShellDesktop'));
const suffix=process.platform==='win32'?'.exe':'';
const launcherName='remote-shell-mcp'+suffix;
const daemonName='remote-shell-mcpd'+suffix;
let win,tray,child,handle,quitting=false,owned=false,log;
if(!app.requestSingleInstanceLock()){app.quit()}else{
app.on('activate',()=>{if(win){win.show();win.focus()}});
app.on('second-instance',()=>{if(win){win.show();win.focus()}});
app.whenReady().then(start).catch(async e=>{await dialog.showMessageBox({type:'error',title:'Remote Shell 启动失败',message:e.message});if(owned&&child)child.kill();quitting=true;app.quit()});
app.on('window-all-closed',()=>{});
app.on('before-quit',e=>{if(!quitting){e.preventDefault();quit()}});
}
const sleep=ms=>new Promise(r=>setTimeout(r,ms));
async function request(op,args={}){const r=await fetch('http://'+handle.addr+'/control',{method:'POST',headers:{Authorization:'Bearer '+handle.token,'Content-Type':'application/json'},body:JSON.stringify({op,args}),signal:AbortSignal.timeout(5000)});if(!r.ok)throw Error(await r.text());return r.json()}
async function healthy(h){try{const r=await fetch('http://'+h.addr+'/control',{method:'POST',headers:{Authorization:'Bearer '+h.token,'Content-Type':'application/json'},body:'{"op":"list"}',signal:AbortSignal.timeout(1500)});return r.ok}catch{return false}}
async function start(){
 const dir=app.getPath('userData');fs.mkdirSync(dir,{recursive:true});const hp=path.join(dir,'daemon.json');let bins=app.isPackaged?path.join(process.resourcesPath,'bin'):path.resolve(__dirname,'../dev-bin');
 // MCP configurations need a stable path even when the app moves.
 if(app.isPackaged){
  const stable=path.join(dir,'bin');
  fs.mkdirSync(stable,{recursive:true});
  for(const name of [launcherName,daemonName]){
   const src=path.join(bins,name),dst=path.join(stable,name),data=fs.readFileSync(src);
   let same=false;
   try{same=fs.readFileSync(dst).equals(data)}catch{}
   if(!same){
    const tmp=dst+'.new';
    fs.writeFileSync(tmp,data,{mode:0o700});
    try{fs.renameSync(tmp,dst)}catch(e){throw Error('无法更新后台程序。请先退出旧版 Remote Shell 及关联 MCP 客户端。'+e.message)}
   }
   if(process.platform==='darwin')fs.chmodSync(dst,0o700);
  }
  bins=stable;
 }
 try{const h=JSON.parse(fs.readFileSync(hp,'utf8'));if(await healthy(h))handle=h}catch{}
 if(!handle){
  const lp=path.join(dir,'desktop-daemon.log');if(fs.existsSync(lp)&&fs.statSync(lp).size>4*1024*1024){try{fs.rmSync(lp+'.1',{force:true});fs.renameSync(lp,lp+'.1')}catch{}}
  log=fs.openSync(lp,'a');child=spawn(path.join(bins,daemonName),['-addr','127.0.0.1:0','-state',path.join(dir,'state.json'),'-lock',path.join(dir,'daemon.lock'),'-handle',hp,'-format','json'],{windowsHide:true,stdio:['ignore','ignore',log]});owned=true;
  let spawnError;child.once('error',e=>spawnError=e);for(let i=0;i<150;i++){if(spawnError)throw spawnError;if(child.exitCode!==null)throw Error('后台启动失败，请查看 '+lp);try{const h=JSON.parse(fs.readFileSync(hp,'utf8'));if(h.pid===child.pid&&await healthy(h)){handle=h;break}}catch{};await sleep(100)}
  if(!handle)throw Error('等待后台启动超时，请查看 '+lp);
  child.on('exit',()=>{if(!quitting&&win){dialog.showMessageBox(win,{type:'error',message:'后台已退出。现有终端不可恢复，请退出应用后重新打开。日志位于 '+lp})}})
 }
 win=new BrowserWindow({width:1320,height:900,minWidth:760,minHeight:600,show:false,backgroundColor:'#edf1f6',title:'Remote Shell',webPreferences:{nodeIntegration:false,contextIsolation:true,sandbox:true,webSecurity:true}});win.setMenuBarVisibility(false);
 const origin='http://'+handle.addr;win.webContents.setWindowOpenHandler(()=>({action:'deny'}));win.webContents.on('will-navigate',(e,url)=>{if(!url.startsWith(origin+'/ui'))e.preventDefault()});win.webContents.session.setPermissionRequestHandler((_w,_p,cb)=>cb(false));
 win.on('close',e=>{if(!quitting){e.preventDefault();win.hide()}});
 await win.loadURL(origin+'/ui#'+new URLSearchParams({token:handle.token,mcp:path.join(bins,launcherName),handle:hp}));win.show();
 const icon=nativeImage.createFromDataURL('data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAACAAAAAgCAYAAABzenr0AAAAp0lEQVR4nGNUsw79zzCAgGkgLR91wGgIDI0Q2LZmwcA5YBvUclo6gomQ5bj4NHeAV0gCQUfR1AH0cgQTIQW0dgQTMYpo6QgmYhXSyhFMpCimhSOYSNWA7ghsjqKpA7ZRuXxgosRyuobANhpYTrQDaGU5UQ6gpeUEHUBry0GAhVqWH8xRJmiZ/ZS75NeGXlT2OUEHIFtKK8tBgHG0Z8QwwIBp1AEMAwwAmeg+rcwKn3MAAAAASUVORK5CYII=');tray=new Tray(process.platform==='darwin'?icon.resize({width:18,height:18}):icon);tray.setToolTip('Remote Shell · 后台运行');tray.setContextMenu(Menu.buildFromTemplate([{label:'打开工作台',click:()=>win.show()},{label:'退出 Remote Shell',click:quit}]));tray.on('double-click',()=>win.show());
 if(process.env.REMOTE_SHELL_DESKTOP_SMOKE){
  await sleep(2500);
  const snap=await request('list');
  const config=await win.webContents.executeJavaScript(`
   document.getElementById('config').click();
   JSON.parse(document.getElementById('configText').textContent).mcpServers['remote-shell']
  `);
  fs.writeFileSync(path.join(dir,'desktop-smoke.json'),JSON.stringify({config,page:win.webContents.getURL(),title:win.getTitle(),targets:snap.config.targets?.length||0,daemon:handle.pid,packaged:app.isPackaged}));await shutdown();}
}
async function quit(){if(quitting)return;let n=0;try{n=(await request('list')).runs.filter(r=>r.status==='running').length}catch{};const r=await dialog.showMessageBox(win,{type:'question',buttons:['取消','退出并关闭连接'],defaultId:0,cancelId:0,message:n?'当前有 '+n+' 个活动 Shell / 任务。退出将关闭连接。':'退出 Remote Shell 并停止后台？',detail:'脱离终端运行的远端子进程可能仍会继续。关闭窗口可隐藏到托盘并保留连接。'});if(r.response===1)await shutdown()}
async function shutdown(){quitting=true;if(handle){try{await fetch('http://'+handle.addr+'/shutdown',{method:'POST',headers:{Authorization:'Bearer '+handle.token},signal:AbortSignal.timeout(8000)})}catch{}}if(owned&&child&&child.exitCode===null){for(let i=0;i<50&&child.exitCode===null;i++)await sleep(100);if(child.exitCode===null)child.kill()}if(log!==undefined){try{fs.closeSync(log)}catch{}}tray?.destroy();win?.destroy();app.quit()}

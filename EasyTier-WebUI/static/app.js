'use strict'
const $=s=>document.querySelector(s)
// 当前目录前缀（含尾斜杠）：根部署为 "/"，nginx 子路径剥离反代（如 /cli/）下为 "/cli/"。
// 所有 API 与跳转使用相对路径，使子路径反向代理无需后端感知前缀。
const BASE=location.pathname.replace(/[^/]*$/,'')
const paths={
 peer:'M15 21v-2a5 5 0 0 0-5-5H7a5 5 0 0 0-5 5v2 M12 7a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0 M16 4q6 3 0 7 M17 14q5 1 5 7',
 node:'M3 3h18v7H3z M3 14h18v7H3z M6 6.5h1 M6 17.5h1',
 route:'M6 8v8 M18 8v3q0 3-3 3H9q-3 0-3 3 M9 5a3 3 0 1 1-6 0 3 3 0 1 1 6 0 M21 5a3 3 0 1 1-6 0 3 3 0 1 1 6 0 M9 19a3 3 0 1 1-6 0 3 3 0 1 1 6 0',
 'peer-center':'M9 3h6v5H9z M2 16h6v5H2z M16 16h6v5h-6z M12 8v4 M5 16v-4h14v4',
 stats:'M3 3v18h18 M8 16v-5 M13 16V5 M18 16V8',
 connector:'M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-2 2 M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l2-2',
 'mapped-listener':'M8 8a6 6 0 0 0 0 8 M16 8a6 6 0 0 1 0 8 M5 5a10 10 0 0 0 0 14 M19 5a10 10 0 0 1 0 14 M14 12a2 2 0 1 1-4 0 2 2 0 1 1 4 0',
 'port-forward':'M3 7h17l-4-4 M21 17H4l4 4',
 'vpn-portal':'M12 2 3 6v6q0 6 9 10 9-4 9-10V6z M9 12l2 2 5-5',
 proxy:'M2 12h5l3-8 4 16 3-8h5',stun:'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0 M2 12h20 M12 2q-9 10 0 20 9-10 0-20',
 whitelist:'M5 3h14v18H5z M9 8h6 M9 13l2 2 4-4',acl:'M5 10h14v11H5z M8 10V7a4 4 0 1 1 8 0v3 M12 14v3',
 credential:'M14 14a6 6 0 1 0-4-4L2 18v4h4v-3h3v-3z M17 7h.1',
 logger:'M5 3h14v18H5z M9 8h6 M9 12h6 M9 16h4',service:'M3 6h5m4 0h9M3 18h10m4 0h4 M12 6a2 2 0 1 1-4 0 2 2 0 1 1 4 0 M17 18a2 2 0 1 1-4 0 2 2 0 1 1 4 0',
 'gen-autocomplete':'M4 5l7 7-7 7 M13 19h7',help:'M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0 M9 9a3 3 0 1 1 4 3q-1 0-1 2 M12 17h.1',
 refresh:'M20 11a8 8 0 0 0-14-5L3 9m0-5v5h5 M4 13a8 8 0 0 0 14 5l3-3m0 5v-5h-5',
 copy:'M8 8h12v13H8z M15 5V3H3v12h2',table:'M3 4h18v16H3z M3 10h18 M10 10v10',
 search:'M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0 M15 15l6 6',next:'M9 6l6 6-6 6',prev:'M15 6l-6 6 6 6',
 device:'M3 4h18v13H3z M12 17v4 M8 21h8',menu:'M3 6h18 M3 12h18 M3 18h18',play:'M6 4l13 8-13 8z',
 download:'M12 3v12m-5-5 5 5 5-5 M4 16v5h16v-5'
}
function icon(id,size=18){return '<svg aria-hidden="true" width="'+size+'" height="'+size+'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="'+paths[id]+'"/></svg>'}
function esc(s){return String(s).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;')}
const show=x=>x==null||x===''?'—':typeof x==='object'?JSON.stringify(x):String(x)
let data,g,a,options={Output:'json'},seq=0,pending,timer
const node=()=>data.nodes[+$('#node').value]
const local=()=>['service','help','gen-autocomplete','stun'].includes(g.ID)
const isPeers=()=>g.ID==='peer'&&a.ID==='list'
function toast(msg){$('#toast').hidden=false;$('#toast').textContent=msg;clearTimeout(timer);timer=setTimeout(()=>$('#toast').hidden=true,2300)}
async function copy(s){try{await navigator.clipboard.writeText(s);toast('已复制')}catch{toast('无法访问剪贴板，请手动复制')}}
function field(f){
 const attr=' name="'+esc(f.Key)+'" '+(f.Required?'required ':'')+'placeholder="'+esc(f.Hint)+'"'
 let control='<input'+attr+'>'
 if(f.Kind==='checkbox')return '<label class="check"><input type="checkbox" value="true"'+attr+'>'+esc(f.Label)+'</label>'
 if(f.Kind==='select')control='<select'+attr+'>'+(f.Required?'':'<option value="">默认</option>')+f.Options.map(o=>'<option>'+esc(o)+'</option>').join('')+'</select>'
 if(f.Kind==='textarea')control='<textarea'+attr+'></textarea>'
 return '<label>'+esc(f.Label)+(f.Required?' *':'')+control+'</label>'
}
function canWrite(gid){
 const role=data.role||'operator'
 if(role==='admin')return true
 if(role==='viewer')return false
 return gid!=='service'&&gid!=='logger'
}
function allowedActs(g){return g.Actions.filter(x=>!x.Write||canWrite(g.ID))}
function render(group,action){
 const acts=allowedActs(group)
 if(!acts.includes(action))action=acts[0]
 seq++;g=group;a=action
 document.body.classList.remove('open')
 document.querySelectorAll('nav button').forEach(b=>b.classList.toggle('active',b.id===g.ID+'-nav'))
 $('#crumb').innerHTML=esc(g.section)+icon('next',14)+'<b>'+esc(g.Name)+'</b>'
 $('h1').textContent=g.Name
 $('#tabs').innerHTML=acts.length===1?'':acts.map(x=>'<button class="'+(x===a?'active':'')+'">'+esc(x.Label)+'</button>').join('')
 $('#tabs').querySelectorAll('button').forEach((b,i)=>b.onclick=()=>render(g,acts[i]))
 $('#fields').innerHTML=(a.Fields||[]).map(field).join('')
 let note=''
 if(g.ID==='service')note='系统服务操作作用于运行 Web UI 的计算机，与 RPC 节点选择无关。'+(data.service?'':' 修改已锁定，可在 config.json 中启用 allowServiceChanges。')
 if(g.ID==='stun')note='从 Web UI 所在计算机发起外部 STUN 检测。'
 if(g.ID==='node'&&a.ID==='config'||g.ID==='vpn-portal'||g.ID==='credential')note='结果可能包含密钥或凭证，请谨慎复制和导出。'
 if(g.ID==='port-forward'&&a.ID==='remove')note='留空目标地址将按协议和监听地址移除规则。'
 $('#notice').innerHTML=note?'<div class="notice">'+note+'</div>':''
 $('#result').innerHTML='';$('#command').hidden=true
 $('#subtitle').textContent=local()?a.Label:(options.InstanceName||options.InstanceID||'默认实例范围')+' · '+node().address
 button(false)
 if(!a.Write&&!['stun','gen-autocomplete','credential','vpn-portal'].includes(g.ID)&&a.ID!=='config')execute()
}
function button(busy){
 $('#fields').inert=busy
 const locked=g.ID==='service'&&a.Write&&!data.service
 $('#run').disabled=busy||locked
 const refresh=!a.Write&&!['stun','gen-autocomplete'].includes(g.ID)
 $('#run').innerHTML=icon(refresh?'refresh':'play',17)+(busy?'处理中…':locked?'修改已锁定':a.Write?a.Label:refresh?'刷新':'执行')
}
async function api(q){
 const response=await fetch(BASE+'api/run',{method:'POST',headers:{'Content-Type':'application/json','X-EasyTier':'webui'},body:JSON.stringify(q)})
 if(response.status===401)location.href=BASE+'login.html'
 if(!response.ok)throw Error(await response.text())
 return response.json()
}
async function accountApi(path,body){
 const response=body?await fetch(path,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}):await fetch(path)
 if(response.status===401)location.href=BASE+'login.html'
 if(!response.ok)throw Error(await response.text())
 return response.json()
}
function command(args){return ['easytier-cli',...args].map(x=>/^[a-z0-9_.:/=,@+-]+$/i.test(x)?x:JSON.stringify(x)).join(' ')}
async function execute(approved){
 if(!approved&&!$('#fields').reportValidity())return
 const id=++seq
 const q=approved||{...options,Node:+$('#node').value,Group:g.ID,Action:a.ID,Values:Object.fromEntries(new FormData($('#fields'))),Preview:a.Write}
 button(true);$('#command').hidden=true;$('#result').innerHTML='<div class="panel empty">正在读取…</div>'
 try{
  const r=await api(q)
  if(id!==seq)return
  $('#result').innerHTML=''
  if(r.Args){
   $('#command').hidden=false
   $('code').textContent=command(r.Args)
   $('#copyCmd').onclick=()=>copy(command(r.Args))
  }
  if(r.Error)$('#result').innerHTML='<div class="notice error">'+esc(r.Error)+'</div>'
  else if(q.Preview){
   pending={...q,Preview:false,Confirm:true}
   $('#scope').textContent=(data.demo?'离线演示，不执行真实操作。 ':'')+a.Label+' · '+(local()?'Web UI 所在计算机':node().name+' ('+node().address+') · '+(options.InstanceName||options.InstanceID||'默认范围，可能影响多个实例'))
   $('#preview').textContent=command(r.Args);$('#confirm').showModal();return
  }
  if(r.Output)display(r.Output)
  else if(!r.Error)$('#result').innerHTML='<div class="panel empty">命令执行成功，无输出</div>'
  if(!r.Error&&!local())$('#subtitle').textContent=(options.InstanceName||options.InstanceID||'默认实例范围')+' · '+node().address+' · '+new Date().toLocaleTimeString('zh-CN',{hour12:false})+' 更新'
 }catch(e){if(id===seq)$('#result').innerHTML='<div class="notice error">'+esc(e.message)+'</div>'}
 finally{if(id===seq)button(false)}
}

const titles={hostname:'主机名',ipv4:'虚拟 IPv4',cost:'连接类型',lat_ms:'延迟 (ms)',loss_rate:'丢包率',rx_bytes:'接收',tx_bytes:'发送',tunnel_proto:'隧道',nat_type:'NAT 类型',version:'版本',instance_name:'实例',instance_id:'实例 ID',url:'地址',status:'状态',protocol:'协议',bind_addr:'监听地址',dst_addr:'目标地址',id:'ID',key:'字段',value:'值'}
function normalize(v){
 if(Array.isArray(v))return v.flatMap(x=>{
  if(x&&typeof x==='object'&&'instance_id' in x&&'result' in x)return normalize(x.result).map(y=>({instance_name:x.instance_name||x.instance_id,...y,instance_id:x.instance_id}))
  return x&&typeof x==='object'?x:{value:x}
 })
 if(v&&typeof v==='object'){
  const entries=Object.entries(v)
  if(entries.length===1&&Array.isArray(entries[0][1]))return normalize(entries[0][1])
  return entries.map(([key,value])=>({key,value}))
 }
 return [{value:v}]
}
function kind(r){
 const c=String(r.cost).toLowerCase()
 return /local|本机/.test(c)?'local':/p2p|direct|直连|^1$/.test(c)?'p2p':/relay|中继|转发|^[2-9]/.test(c)?'relay':'other'
}
function summary(rows){
 const times=rows.filter(x=>kind(x)!=='local').map(x=>parseFloat(x.lat_ms)).filter(Number.isFinite)
 const cards=[['peer','节点总数',rows.length],['connector','P2P 直连',rows.filter(x=>kind(x)==='p2p').length],['route','中继连接',rows.filter(x=>kind(x)==='relay').length],['proxy','平均延迟',times.length?(times.reduce((a,b)=>a+b,0)/times.length).toFixed(1):'—']]
 return '<div class="cards">'+cards.map(([i,label,n])=>'<article><i>'+icon(i,23)+'</i><div><span class="sub">'+label+'</span><strong>'+n+(i==='proxy'?' <small>ms</small>':'')+'</strong></div></article>').join('')+'</div>'
}
function cell(k,x,peers){
 const v=esc(show(x[k]))
 if(peers&&k==='hostname')return '<span class="rowname"><span class="device">'+icon(kind(x)==='local'?'device':'node',16)+'</span>'+v+'</span>'
 if(peers&&k==='cost')return '<span class="pill '+kind(x)+'">'+({local:'本机',p2p:'P2P 直连',relay:'中继'}[kind(x)]||v)+'</span>'
 return v
}
function inspect(row){
 $('#detail pre').textContent=JSON.stringify(row,null,2)
 $('#prefill')?.remove()
 const action=allowedActs(g).find(x=>['remove','revoke'].includes(x.ID))
 if(action&&a.ID==='list'){
  const url=row.url?.url||row.url||row.value||row.listener_url
  const protocol=String(row.protocol??row.socket_type??'').toLowerCase().replace(/^socket_type_/,'')
  const values={url,id:row.credential_id,protocol,bind:row.bind_addr,dst:row.dst_addr}
  const btn=document.createElement('button')
  btn.id='prefill';btn.textContent='填写「'+action.Label+'」'
  btn.onclick=()=>{
   $('#detail').close()
   if(row.instance_id){
    options.InstanceID=row.instance_id;delete options.InstanceName
   }
   render(g,action)
   for(const f of action.Fields){
    const v=values[f.Key]
    const input=$('#fields').elements.namedItem(f.Key)
    input.value=typeof v==='string'?v:''
   }
   if(g.ID==='port-forward'&&!$('#fields').elements.dst.value)toast('请核对协议和目标地址后再执行')
  }
  $('#detail footer').prepend(btn)
 }
 $('#detail').showModal()
}
function display(raw){
 let rows=null
 try{rows=normalize(JSON.parse(raw))}catch{}
 const peers=isPeers()&&rows?.some(r=>'cost' in r)
 const box=document.createElement('div');$('#result').append(box)
 box.innerHTML=(peers?summary(rows):'')+'<div class="panel"><div class="tools"><b>'+esc(a.Label)+'</b><span class="grow"></span>'+
 (rows?'<label class="search">'+icon('search',16)+'<input id="search" type="search" placeholder="'+(peers?'搜索主机名、IP 地址':'搜索结果')+'"></label>'+(peers?'<select id="filter" aria-label="连接类型"><option value="">全部类型</option><option value="p2p">P2P 直连</option><option value="relay">中继</option><option value="local">本机</option></select>':'')+'<div class="views"><button id="grid" class="active" title="表格">'+icon('table',17)+'</button><button id="raw" title="原始输出">'+icon('gen-autocomplete',17)+'</button></div>':'')+
 '<button id="copy" title="复制输出">'+icon('copy',16)+'</button><button id="save" title="下载输出">'+icon('download',16)+'</button></div><div id="content"></div></div>'
 $('#copy').onclick=()=>copy(raw)
 $('#save').onclick=()=>{
  const link=document.createElement('a');link.href=URL.createObjectURL(new Blob([raw],{type:'text/plain'}));link.download=g.ID+'-'+(a.ID||'output')+(rows?'.json':'.txt');link.click();setTimeout(()=>URL.revokeObjectURL(link.href),1000)
 }
 const content=$('#content')
 function original(){content.innerHTML='<pre class="raw"></pre>';content.firstChild.textContent=raw}
 if(!rows)return original()
 const keys=[...new Set(rows.flatMap(Object.keys))]
 const cols=peers?['instance_name','hostname','ipv4','cost','lat_ms','loss_rate','rx_bytes','tx_bytes','tunnel_proto','nat_type','version'].filter(k=>keys.includes(k)):keys
 let page=0,sort='',dir=1
 function draw(){
  const term=$('#search').value.toLowerCase(),filter=$('#filter')?.value
  const items=rows.filter(r=>(!filter||kind(r)===filter)&&(!term||JSON.stringify(r).toLowerCase().includes(term)))
  if(sort)items.sort((x,y)=>dir*show(x[sort]).localeCompare(show(y[sort]),'zh-CN',{numeric:true}))
  const slice=items.slice(page*20,page*20+20)
  content.innerHTML=(slice.length?'<div class="scroll"><table><thead><tr>'+cols.map(k=>'<th>'+esc(Object.hasOwn(titles,k)?titles[k]:k)+(sort===k?(dir===1?' ↑':' ↓'):'')+'</th>').join('')+'</tr></thead><tbody>'+slice.map(x=>'<tr tabindex="0">'+cols.map(k=>'<td>'+cell(k,x,peers)+'</td>').join('')+'</tr>').join('')+'</tbody></table></div>':'<div class="empty">暂无匹配记录</div>')+
  '<div class="bottom flex sub">共 '+items.length+' 条记录<span class="grow"></span><button id="prev" aria-label="上一页">'+icon('prev',15)+'</button>'+(page+1)+' / '+Math.max(1,Math.ceil(items.length/20))+'<button id="next" aria-label="下一页">'+icon('next',15)+'</button></div>'
  $('#prev').disabled=!page;$('#next').disabled=(page+1)*20>=items.length
  $('#prev').onclick=()=>{page--;draw()};$('#next').onclick=()=>{page++;draw()}
  content.querySelectorAll('th').forEach((t,i)=>t.onclick=()=>{dir=sort===cols[i]?-dir:1;sort=cols[i];page=0;draw()})
  content.querySelectorAll('tbody tr').forEach((t,i)=>{
   t.onclick=()=>inspect(slice[i])
   t.onkeydown=e=>{if(e.key==='Enter')t.click()}
  })
 }
 function view(grid){
  $('#grid').classList.toggle('active',grid);$('#raw').classList.toggle('active',!grid)
  $('.search').hidden=!grid;if(peers)$('#filter').hidden=!grid
  grid?draw():original()
 }
 $('#grid').onclick=()=>view(true);$('#raw').onclick=()=>view(false)
 $('#search').oninput=()=>{page=0;draw()};if(peers)$('#filter').onchange=$('#search').oninput
 draw()
}

async function init(){
 const catalogResponse=await fetch(BASE+'api/catalog')
 if(catalogResponse.status===401)location.href=BASE+'login.html'
 data=await catalogResponse.json()
 if(data.user===undefined||data.user==='')location.href=BASE+'login.html'
 $('#demo').hidden=!data.demo
 if(data.version){$('#ver').textContent='build '+data.version;$('#ver').hidden=false}
 $('#server').innerHTML=icon('node',16);$('#settings').innerHTML=icon('service');$('#menu').innerHTML=icon('menu')
 $('#term').innerHTML=icon('gen-autocomplete');$('#copyCmd').innerHTML=icon('copy',16);$('#account').innerHTML=icon('peer',17)+' '+esc(data.user)
 const roleLabel={viewer:'viewer',operator:'operator',admin:'admin'}
 $('#who').textContent='当前账号：'+data.user+'（'+(roleLabel[data.role]||'operator')+'）'
 const menu=$('#accountMenu')
 $('#account').onclick=e=>{menu.hidden=!menu.hidden}
 document.addEventListener('click',e=>{if(!menu.hidden&&!menu.contains(e.target)&&!$('#account').contains(e.target))menu.hidden=true})
 $('#mAdmin').hidden=!data.admin
 $('#mProfile').onclick=()=>{menu.hidden=true;$('#who').textContent='当前账号：'+data.user+'（'+(roleLabel[data.role]||'operator')+'）';$('#passDialog').showModal()}
 $('#mAdmin').onclick=()=>{menu.hidden=true;loadUsers();$('#accountDialog').showModal()}
 $('#mLogout').onclick=async()=>{menu.hidden=true;try{await accountApi(BASE+'api/logout',{})}catch{}location.href=BASE+'login.html'}
 data.nodes.forEach((n,i)=>$('#node').add(new Option(n.name+' · '+n.address,i)))
 $('#node').onchange=()=>{options={...options,InstanceName:'',InstanceID:''};render(g)}
 let section=''
 data.groups.forEach(group=>{
  if(group.Section){section=group.Section;const label=document.createElement('div');label.textContent=section;$('nav').append(label)}
  group.section=section
  const b=document.createElement('button');b.id=group.ID+'-nav';b.innerHTML=icon(group.ID)+esc(group.Name);b.onclick=()=>render(group);$('nav').append(b)
 })
 $('#run').onclick=()=>execute()
 $('#fields').onsubmit=e=>{e.preventDefault();if(!$('#run').disabled)execute()}
 $('#fields').oninput=()=>{$('#command').hidden=true;$('#result').innerHTML=''}
 $('#approve').onclick=()=>{$('#confirm').close();execute(pending);pending=null}
 $('#menu').onclick=()=>document.body.classList.add('open');$('#shade').onclick=()=>document.body.classList.remove('open')
 document.querySelectorAll('[data-close]').forEach(b=>b.onclick=()=>b.closest('dialog').close())
 $('#mode').onchange=()=>{$('#instanceBox').hidden=!$('#mode').value;$('#instance').required=!!$('#mode').value}
 $('#settings').onclick=()=>{
  $('#mode').value=options.InstanceName?'InstanceName':options.InstanceID?'InstanceID':''
  $('#instance').value=options.InstanceName||options.InstanceID||'';$('#mode').onchange()
  $('#format').value=options.Output;$('#verbose').checked=!!options.Verbose;$('#full').checked=!!options.NoTrunc
  $('#options').showModal()
 }
 $('#prefs').onsubmit=e=>{
  e.preventDefault();options={Output:$('#format').value,Verbose:$('#verbose').checked,NoTrunc:$('#full').checked}
  if($('#mode').value)options[$('#mode').value]=$('#instance').value.trim()
  $('#options').close();render(g,a)
 }
 async function loadUsers(){
  try{
   const r=await accountApi(BASE+'api/accounts')
   const roleLabel={viewer:'viewer',operator:'operator',admin:'admin'}
   const list=$('#userList');list.innerHTML=''
   r.users.forEach(u=>{
    const li=document.createElement('li');li.innerHTML='<b>'+esc(u.name)+'</b> <small class="pill">'+esc(roleLabel[u.role]||'operator')+'</small>'+(u.name==='admin'?' <small>内置，不可删除</small>':'')+(u.name===data.user?' <small>当前登录</small>':'')
    if(u.name!=='admin'&&u.name!==data.user){
     const b=document.createElement('button');b.textContent='删除';b.className='danger'
     b.onclick=async()=>{if(!confirm('删除账号 '+u.name+'？其会话将在下次请求时失效。'))return
      try{await accountApi(BASE+'api/accounts',{Action:'remove',Name:u.name});toast('账号已删除');loadUsers()}catch(e){toast(e.message)}}
     li.append(b)
    }
    list.append(li)
   })
   const names=r.users.map(u=>u.name)
   const sel=$('#resetForm').elements.name;const cur=sel.value;sel.innerHTML=''
   names.forEach(u=>{const o=new Option(u,u);sel.add(o)})
   if(cur)sel.value=cur
   const rsel=$('#roleForm').elements.name;const rcur=rsel.value;rsel.innerHTML=''
   names.filter(n=>n!=='admin'&&n!==data.user).forEach(n=>{const o=new Option(n,n);rsel.add(o)})
   if(rcur)rsel.value=rcur
  }catch(e){toast(e.message)}
 }
 $('#passForm').onsubmit=async e=>{
  e.preventDefault();const f=e.target
  if(f.new.value!==f.new2.value){toast('两次输入的新密码不一致');return}
  try{await accountApi(BASE+'api/password',{Old:f.old.value,New:f.new.value});toast('密码已修改，请重新登录');f.reset();await accountApi(BASE+'api/logout',{}).catch(()=>{});location.href=BASE+'login.html'}catch(err){toast(err.message)}
 }
 $('#forceForm').onsubmit=async e=>{
  e.preventDefault();const f=e.target
  if(f.new.value!==f.new2.value){toast('两次输入的新密码不一致');return}
  try{await accountApi(BASE+'api/password',{Old:f.old.value,New:f.new.value});toast('密码已修改，请重新登录');data.mustChange=false;f.reset();await accountApi(BASE+'api/logout',{}).catch(()=>{});location.href=BASE+'login.html'}catch(err){toast(err.message)}
 }
 $('#forceChange').addEventListener('cancel',e=>e.preventDefault())
 $('#addForm').onsubmit=async e=>{
  e.preventDefault();const f=e.target
  try{await accountApi(BASE+'api/accounts',{Action:'add',Name:f.name.value.trim(),Pass:f.pass.value,Role:f.role.value});toast('账号已添加');f.reset();loadUsers()}catch(err){toast(err.message)}
 }
 $('#roleForm').onsubmit=async e=>{
  e.preventDefault();const f=e.target
  try{await accountApi(BASE+'api/accounts',{Action:'setrole',Name:f.name.value,Role:f.role.value});toast('角色已修改');f.reset();loadUsers()}catch(err){toast(err.message)}
 }
 $('#resetForm').onsubmit=async e=>{
  e.preventDefault();const f=e.target
  try{await accountApi(BASE+'api/accounts',{Action:'reset',Name:f.name.value,Pass:f.pass.value});toast('密码已重置');f.reset()}catch(err){toast(err.message)}
 }
 render(data.groups[0])
 if(data.mustChange)$('#forceChange').showModal()
}
init().catch(e=>$('#result').textContent='初始化失败，请刷新页面。'+e.message)

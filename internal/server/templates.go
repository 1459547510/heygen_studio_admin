package server

// HTML is embedded as plain strings. JS template literals intentionally avoided
// so the Go raw string can use backticks.

const loginHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>HeyGenStudio Admin Login</title>
<style>
:root{color-scheme:dark;--bg:#0b1020;--card:#141b2d;--text:#e8eefc;--muted:#93a0bf;--accent:#6ea8fe;--danger:#ff6b6b}
*{box-sizing:border-box}body{margin:0;font-family:ui-sans-serif,system-ui,Segoe UI,sans-serif;background:radial-gradient(1200px 600px at 20% -10%,#1a2748,var(--bg));color:var(--text);min-height:100vh;display:flex;align-items:center;justify-content:center}
.card{width:min(400px,92vw);background:var(--card);border:1px solid #24314f;border-radius:16px;padding:28px;box-shadow:0 20px 60px rgba(0,0,0,.35)}
h1{margin:0 0 8px;font-size:1.35rem}p{margin:0 0 18px;color:var(--muted);font-size:.92rem}
label{display:block;margin-bottom:6px;color:var(--muted);font-size:.85rem}
input{width:100%;padding:12px 14px;border-radius:10px;border:1px solid #2b3a5c;background:#0e1526;color:var(--text);margin-bottom:14px}
button{width:100%;padding:12px 14px;border:0;border-radius:10px;background:linear-gradient(135deg,#5b8cff,#7a6cff);color:white;font-weight:600;cursor:pointer}
.err{color:var(--danger);min-height:1.2em;font-size:.85rem;margin-bottom:8px}
</style>
</head>
<body>
<form class="card" method="post" action="/admin/login" id="f">
  <h1>HeyGenStudio</h1>
  <p>号池管理后台登录</p>
  <div class="err" id="err"></div>
  <label>管理员密码</label>
  <input type="password" name="password" id="password" autocomplete="current-password" required/>
  <button type="submit">登录</button>
</form>
<script>
const f=document.getElementById('f');
f.addEventListener('submit',async(e)=>{
  if(!window.fetch)return;
  e.preventDefault();
  const password=document.getElementById('password').value;
  const res=await fetch('/admin/login',{method:'POST',headers:{'Content-Type':'application/json','Accept':'application/json'},body:JSON.stringify({password})});
  if(res.ok){location.href='/admin';return;}
  const data=await res.json().catch(()=>({}));
  document.getElementById('err').textContent=(data.error&&data.error.message)||'登录失败';
});
</script>
</body></html>`

const adminHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>HeyGenStudio Admin</title>
<style>
:root{color-scheme:dark;--bg:#0b1020;--panel:#121a2b;--line:#24314f;--text:#e8eefc;--muted:#93a0bf;--ok:#3ddc97;--warn:#ffd166;--bad:#ff6b6b;--accent:#6ea8fe;--side:#0e1526}
*{box-sizing:border-box}body{margin:0;font-family:ui-sans-serif,system-ui,Segoe UI,sans-serif;background:var(--bg);color:var(--text)}
.layout{display:grid;grid-template-columns:248px 1fr;min-height:100vh}
.sidebar{background:var(--side);border-right:1px solid var(--line);padding:18px 14px;display:flex;flex-direction:column;gap:4px}
.brand{font-weight:700;font-size:1.05rem;padding:8px 10px 16px;border-bottom:1px solid var(--line);margin-bottom:8px}
.sidebar-nav{display:grid;gap:2px}
.navbtn{text-align:left;padding:10px 12px;border:0;border-radius:10px;background:transparent;color:var(--text);cursor:pointer;font-weight:600;width:100%}
.navbtn:hover{background:#1b2742}
.navbtn.active{background:linear-gradient(135deg,#5b8cff,#7a6cff);color:#fff}
.nav-label{display:inline-flex;align-items:center;gap:8px}
.nav-icon{display:inline-grid;place-items:center;width:18px;color:var(--muted);font-size:.9rem}
.navbtn.active .nav-icon{color:var(--text)}
.side-foot{margin-top:auto;padding-top:12px;border-top:1px solid var(--line);display:grid;gap:8px}
.content{display:flex;flex-direction:column;min-width:0}
header{display:flex;justify-content:space-between;align-items:center;padding:16px 22px;border-bottom:1px solid var(--line);background:#0e1526}
.header-title{display:flex;align-items:center;gap:10px}
.sidebar-toggle{display:none;width:36px;height:36px;padding:0;border:1px solid var(--line);border-radius:8px;background:#1b2742;color:var(--text);font-size:1.15rem;line-height:1}
.sidebar-backdrop{display:none}
h1{margin:0;font-size:1.15rem}
main{padding:20px;display:grid;gap:16px}
.panel{display:none}
.panel.active{display:grid;gap:16px}
.grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px}
.card{background:var(--panel);border:1px solid var(--line);border-radius:14px;padding:14px}
.card h3{margin:0 0 6px;font-size:.85rem;color:var(--muted);font-weight:600}
.card .v{font-size:1.4rem;font-weight:700}
.row{display:flex;gap:12px;flex-wrap:wrap;align-items:center}
textarea,input,select{width:100%;padding:10px 12px;border-radius:10px;border:1px solid var(--line);background:#0e1526;color:var(--text)}
button{padding:10px 14px;border:0;border-radius:10px;background:linear-gradient(135deg,#5b8cff,#7a6cff);color:#fff;font-weight:600;cursor:pointer}
button.secondary{background:#1b2742}
table{width:100%;border-collapse:collapse;font-size:.9rem}
th,td{padding:10px 8px;border-bottom:1px solid var(--line);text-align:left;vertical-align:top}
th{color:var(--muted);font-weight:600}
.badge{display:inline-block;padding:2px 8px;border-radius:999px;font-size:.75rem;background:#1b2742}
.badge.READY,.badge.COOLDOWN{color:var(--ok)}.badge.DEPLETED{color:var(--warn)}.badge.DISABLED{color:var(--bad)}
.muted{color:var(--muted);font-size:.85rem}
.err{color:var(--bad);white-space:pre-wrap}
.video-controls{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px}
.video-controls label{display:grid;gap:6px;color:var(--muted);font-size:.85rem}
.video-result{min-height:52px;padding:12px 0 0;color:var(--muted)}
.video-result video{display:block;width:min(720px,100%);max-height:420px;margin-top:12px;background:#000}
.credit-rate{font-variant-numeric:tabular-nums}
@media(max-width:980px){.layout{grid-template-columns:1fr}.sidebar{position:fixed;inset:0 auto 0 0;width:min(280px,84vw);z-index:20;transform:translateX(-100%);transition:transform .2s ease;flex-direction:column;flex-wrap:nowrap}.sidebar-nav{width:100%}body.sidebar-open .sidebar{transform:translateX(0)}.sidebar-backdrop{position:fixed;inset:0;z-index:10;border:0;background:rgba(0,0,0,.5)}body.sidebar-open .sidebar-backdrop{display:block}.side-foot{margin-top:auto;border-top:1px solid var(--line);padding-top:12px}.sidebar-toggle{display:inline-grid;place-items:center}.grid{grid-template-columns:repeat(2,1fr)}.video-controls{grid-template-columns:repeat(2,minmax(0,1fr))}}
</style>
</head>
<body>
<div class="layout">
  <aside id="adminSidebar" class="sidebar">
    <div class="brand">HeyGenStudio</div>
    <nav class="sidebar-nav" aria-label="主导航">
      <button class="navbtn active" data-panel="overview" type="button" aria-current="page"><span class="nav-label"><span class="nav-icon">⌂</span>总览</span></button>
      <button class="navbtn" data-panel="accounts" type="button"><span class="nav-label"><span class="nav-icon">♙</span>账号列表</span></button>
      <button class="navbtn" data-panel="import" type="button"><span class="nav-label"><span class="nav-icon">＋</span>导入账号</span></button>
      <button class="navbtn" data-panel="video" type="button"><span class="nav-label"><span class="nav-icon">▶</span>视频生成</span></button>
      <button class="navbtn" data-panel="logs" type="button"><span class="nav-label"><span class="nav-icon">☷</span>日志列表</span></button>
      <button class="navbtn" data-panel="credit-estimates" type="button"><span class="nav-label"><span class="nav-icon">▥</span>积分估算</span></button>
      <button class="navbtn" data-panel="integration" type="button"><span class="nav-label"><span class="nav-icon">⌘</span>集成设置</span></button>
    </nav>
    <div class="side-foot">
      <button class="secondary" type="button" onclick="refreshAll()">刷新数据</button>
      <form method="post" action="/admin/logout"><button class="secondary" type="submit" style="width:100%">退出</button></form>
    </div>
  </aside>
  <button id="sidebarBackdrop" class="sidebar-backdrop" type="button" aria-label="关闭导航" onclick="closeSidebar()"></button>
  <div class="content">
    <header>
      <div class="header-title">
        <button id="sidebarToggle" class="sidebar-toggle" type="button" aria-label="打开导航" aria-controls="adminSidebar" aria-expanded="false" onclick="toggleSidebar()">☰</button>
        <h1 id="pageTitle">总览</h1>
      </div>
      <div class="muted">纯模型 seedance_2 · 最短 4s</div>
    </header>
    <main>
      <section class="panel active" id="panel-overview">
        <section class="grid" id="summary"></section>
        <section class="card">
          <h3>说明</h3>
          <div class="muted">额度来自 HeyGen 网页 <code>/v1/space/usage.report</code> 的 <code>plan_credit.amount</code>（Seedance/B-roll 主额度）。不是随便填的 1000。</div>
        </section>
      </section>

      <section class="panel" id="panel-accounts">
        <section class="card">
          <div class="row" style="justify-content:space-between">
            <h3 style="margin:0">账号列表</h3>
            <button class="secondary" type="button" onclick="refreshBalances()">同步真实额度</button>
          </div>
          <div style="overflow:auto;margin-top:10px">
            <table>
              <thead><tr><th>ID</th><th>账号</th><th>额度</th><th>可用</th><th>状态</th><th>操作</th></tr></thead>
              <tbody id="accounts"></tbody>
            </table>
          </div>
        </section>
      </section>

      <section class="panel" id="panel-import">
        <section class="card">
          <h3>导入网页账号（邮箱+密码，推荐）</h3>
          <div class="row">
            <input id="impEmail" placeholder="email" style="max-width:280px"/>
            <input id="impPassword" type="password" placeholder="password" style="max-width:220px"/>
            <input id="impProxy" placeholder="proxy 可选" style="max-width:240px"/>
          </div>
          <div class="row" style="margin-top:10px">
            <label class="muted"><input type="checkbox" id="impOffline"/> 仅存密码（不立即登录）</label>
            <button type="button" onclick="importEmail()">登录入库</button>
          </div>
          <h3 style="margin-top:16px">或导入 access_token / API Key</h3>
          <div class="row">
            <input id="impLabel" placeholder="label 可选" style="max-width:220px"/>
            <input id="impBalance" type="number" placeholder="初始额度(可0)" value="0" style="max-width:140px"/>
          </div>
          <textarea id="impKey" rows="2" placeholder="access_token 或 token||cookie" style="margin-top:8px"></textarea>
          <div class="row" style="margin-top:10px">
            <button type="button" onclick="importToken()">导入 Token</button>
          </div>
          <h3 style="margin-top:16px">批量导入（email----password 一行一个）</h3>
          <textarea id="impLines" rows="5" placeholder="a@mail.com----pass1&#10;b@mail.com----pass2"></textarea>
          <div class="row" style="margin-top:10px">
            <button type="button" onclick="importBatch()">批量导入</button>
          </div>
          <div id="importMsg" class="muted" style="margin-top:8px"></div>
        </section>
      </section>

      <section class="panel" id="panel-video">
        <section class="card">
          <div class="row" style="justify-content:space-between">
            <div><h3 style="margin:0">视频生成</h3><div class="muted" style="margin-top:4px">使用当前可用账号提交一次同步生成。</div></div>
          </div>
          <div class="video-controls" style="margin-top:14px">
            <label>模型<select id="videoModel"></select></label>
            <label>分辨率<select id="videoResolution"></select></label>
            <label>画面比例<select id="videoAspect"></select></label>
            <label>时长<select id="videoDuration"></select></label>
          </div>
          <label class="muted" for="videoPrompt" style="display:block;margin-top:14px">提示词</label>
          <textarea id="videoPrompt" rows="5" placeholder="描述希望生成的视频内容"></textarea>
          <div class="row" style="margin-top:12px">
            <input id="videoImageURL" type="url" placeholder="起始帧图片 URL（可选）" style="max-width:420px"/>
            <input id="videoEndFrameURL" type="url" placeholder="结束帧图片 URL（可选）" style="max-width:420px"/>
            <button type="button" onclick="submitVideo()">提交生成</button>
          </div>
          <div id="videoMsg" class="video-result" aria-live="polite">选择模型后填写提示词即可提交。</div>
        </section>
      </section>

      <section class="panel" id="panel-logs">
        <section class="card">
          <h3>最近生成日志</h3>
          <div style="overflow:auto">
            <table>
              <thead><tr><th>时间</th><th>账号</th><th>模型</th><th>成功</th><th>费用</th><th>错误/URL</th></tr></thead>
              <tbody id="logs"></tbody>
            </table>
          </div>
        </section>
      </section>

      <section class="panel" id="panel-credit-estimates">
        <section class="card">
          <div class="row" style="justify-content:space-between">
            <div><h3 style="margin:0">积分估算</h3><div class="muted" style="margin-top:4px">展示已记录的模型与分辨率估算样本。</div></div>
            <button class="secondary" type="button" onclick="loadCreditEstimates()">刷新估算</button>
          </div>
          <div style="overflow:auto;margin-top:10px">
            <table>
              <thead><tr><th>模型</th><th>分辨率</th><th>每秒积分</th><th>样本数</th><th>更新时间</th></tr></thead>
              <tbody id="creditEstimates"></tbody>
            </table>
          </div>
        </section>
      </section>

      <section class="panel" id="panel-integration">
        <section class="card">
          <h3>接入信息（Sub2API）</h3>
          <div id="integration" class="muted">加载中…</div>
          <div class="muted" style="margin-top:10px">
            这里的 API Key 是 <b>给 Sub2 调用本中间层</b> 的 Bearer Key，不是 HeyGen 账号密钥。<br/>
            正常使用不必轮换；只在 Key 泄露时再轮换（与 LeoStudio 同款能力）。
          </div>
          <div class="row" style="margin-top:10px">
            <input id="rotatePassword" type="password" placeholder="管理员密码（轮换 Sub2 Key 用）" style="max-width:280px"/>
            <button class="secondary" type="button" onclick="rotateKey()">轮换 Sub2 Key</button>
          </div>
        </section>
      </section>
    </main>
  </div>
</div>
<script>
const titles={overview:'总览',accounts:'账号列表',import:'导入账号',video:'视频生成',logs:'日志列表','credit-estimates':'积分估算',integration:'集成设置'};
function activatePanel(id){
  document.querySelectorAll('.navbtn').forEach(b=>{
    const active=b.dataset.panel===id;
    b.classList.toggle('active',active);
    if(active)b.setAttribute('aria-current','page'); else b.removeAttribute('aria-current');
  });
  document.querySelectorAll('.panel').forEach(p=>p.classList.toggle('active',p.id==='panel-'+id));
  document.getElementById('pageTitle').textContent=titles[id]||id;
  if(window.matchMedia('(max-width:980px)').matches)closeSidebar();
  if(id==='video')loadVideoModels().catch(e=>document.getElementById('videoMsg').textContent='模型加载失败: '+e.message);
  if(id==='credit-estimates')loadCreditEstimates().catch(e=>alert(e.message));
}
function setSidebar(open){
  document.body.classList.toggle('sidebar-open',open);
  document.getElementById('sidebarToggle').setAttribute('aria-expanded',String(open));
}
function toggleSidebar(){setSidebar(!document.body.classList.contains('sidebar-open'))}
function closeSidebar(){setSidebar(false)}
document.querySelectorAll('[data-panel]').forEach(btn=>btn.addEventListener('click',()=>activatePanel(btn.dataset.panel)));
async function jget(url){const r=await fetch(url); if(!r.ok) throw new Error(await r.text()); return r.json();}
async function jpost(url,body){const r=await fetch(url,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body||{})}); const t=await r.text(); let d={}; try{d=JSON.parse(t)}catch(e){d={raw:t}}; if(!r.ok) throw new Error((d.error&&d.error.message)||t); return d;}
async function jpatch(url,body){const r=await fetch(url,{method:'PATCH',headers:{'Content-Type':'application/json'},body:JSON.stringify(body||{})}); const t=await r.text(); let d={}; try{d=JSON.parse(t)}catch(e){d={raw:t}}; if(!r.ok) throw new Error((d.error&&d.error.message)||t); return d;}
async function jdel(url){const r=await fetch(url,{method:'DELETE'}); if(!r.ok) throw new Error(await r.text()); return r.json().catch(()=>({ok:true}));}
function fmtTS(ts){ if(!ts) return '-'; return new Date(ts*1000).toLocaleString(); }
function esc(s){return String(s||'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));}
function balText(a){
  if(a.last_checked_at>0) return a.balance;
  return a.balance>0 ? a.balance+' (未校验)' : '未同步';
}
async function loadPool(){
  const data=await jget('/admin/api/pool');
  const s=data.summary||{};
  document.getElementById('summary').innerHTML=[
    ['Ready',s.ready],['Depleted',s.depleted],['Disabled',s.disabled],['总额度',s.total_balance],
  ].map(([k,v])=>'<div class="card"><h3>'+k+'</h3><div class="v">'+(v??0)+'</div></div>').join('');
  const rows=(data.accounts||[]).map(a=>'<tr>'+
    '<td>'+a.id+'</td>'+
    '<td>'+esc(a.label)+'<div class="muted">'+esc((a.password_stored?'已存密码 · ':'')+(a.last_error||a.disabled_reason||''))+'</div></td>'+
    '<td>'+balText(a)+'</td>'+
    '<td>'+(a.last_checked_at>0?a.available_credits:balText(a))+'</td>'+
    '<td><span class="badge '+a.status+'">'+a.status+(a.enabled?'':' / off')+'</span></td>'+
    '<td class="row">'+
      '<button class="secondary" onclick="relogin('+a.id+')">重登</button>'+
      '<button class="secondary" onclick="revalidate('+a.id+')">同步额度</button>'+
      '<button class="secondary" onclick="toggle('+a.id+','+(!a.enabled)+')">'+(a.enabled?'停用':'启用')+'</button>'+
      '<button class="secondary" onclick="delAcc('+a.id+')">删除</button>'+
    '</td></tr>').join('');
  document.getElementById('accounts').innerHTML=rows||'<tr><td colspan="6" class="muted">暂无账号</td></tr>';
}
async function loadLogs(){
  const data=await jget('/admin/api/logs');
  const rows=(data.logs||[]).map(l=>'<tr>'+
    '<td>'+fmtTS(l.CreatedAt||l.created_at)+'</td>'+
    '<td>'+(l.AccountID||l.account_id||'')+'</td>'+
    '<td>'+esc(l.Model||l.model||'')+'</td>'+
    '<td>'+((l.Success||l.success)?'OK':'FAIL')+'</td>'+
    '<td>'+(l.CreditCost||l.credit_cost||0)+'</td>'+
    '<td class="muted">'+(esc(l.ErrorMessage||l.error_message||l.MP4URL||l.mp4_url||''))+'</td>'+
  '</tr>').join('');
  document.getElementById('logs').innerHTML=rows||'<tr><td colspan="6" class="muted">暂无日志</td></tr>';
}
let videoModels=[];
function modelField(model,name){return model[name]??model[name[0].toUpperCase()+name.slice(1)]}
function optionHTML(values,selected){return (values||[]).map(v=>'<option value="'+esc(v)+'"'+(String(v)===String(selected)?' selected':'')+'>'+esc(v)+'</option>').join('')}
function syncVideoModel(){
  const model=videoModels.find(m=>String(modelField(m,'slug'))===document.getElementById('videoModel').value);
  if(!model)return;
  const resolutions=modelField(model,'resolutions')||[];
  const aspects=modelField(model,'aspectRatios')||[];
  const min=Number(modelField(model,'minDuration')||4);
  const max=Number(modelField(model,'maxDuration')||min);
  const durations=Array.from({length:max-min+1},(_,i)=>min+i);
  document.getElementById('videoResolution').innerHTML=optionHTML(resolutions,modelField(model,'defaultResolution'));
  document.getElementById('videoAspect').innerHTML=optionHTML(aspects,modelField(model,'defaultAspect'));
  document.getElementById('videoDuration').innerHTML=optionHTML(durations,modelField(model,'defaultDuration'));
}
async function loadVideoModels(){
  if(videoModels.length)return;
  const data=await jget('/admin/api/models');
  videoModels=data.models||[];
  const select=document.getElementById('videoModel');
  select.innerHTML=videoModels.map(m=>{const slug=modelField(m,'slug');return '<option value="'+esc(slug)+'">'+esc(slug)+'</option>';}).join('');
  select.addEventListener('change',syncVideoModel);
  syncVideoModel();
}
function safeHTTPURL(value){
  try{const url=new URL(value);return url.protocol==='http:'||url.protocol==='https:'?url.href:''}catch(e){return ''}
}
async function submitVideo(){
  const result=document.getElementById('videoMsg');
  const prompt=document.getElementById('videoPrompt').value.trim();
  if(!prompt){result.textContent='请输入提示词。';return;}
  const model=document.getElementById('videoModel').value;
  const duration=Number(document.getElementById('videoDuration').value);
  if(!confirm('将提交 '+model+' 的 '+duration+' 秒视频，并消耗当前账号额度。确认继续？'))return;
  result.textContent='正在提交生成请求…';
  try{
    const data=await jpost('/admin/api/videos/generations',{
      model:model,
      resolution:document.getElementById('videoResolution').value,
      aspect_ratio:document.getElementById('videoAspect').value,
      duration:duration,
      prompt:prompt,
      image_url:document.getElementById('videoImageURL').value.trim(),
      end_frame_url:document.getElementById('videoEndFrameURL').value.trim()
    });
    const item=(data.data||[])[0]||{};
    const url=safeHTTPURL(item.mp4_url||item.url||'');
    const provider=data.provider||{};
    result.innerHTML='生成完成 · 账号 '+esc(provider.used_account_id||'-')+' · 费用 '+esc(provider.credit_cost||0)+(url?'<br/><a href="'+esc(url)+'" target="_blank" rel="noopener noreferrer">打开结果视频</a><video controls src="'+esc(url)+'"></video>':'');
    await Promise.all([loadPool(),loadLogs(),loadCreditEstimates()]);
  }catch(e){result.textContent='生成失败: '+e.message;}
}
async function loadCreditEstimates(){
  const data=await jget('/admin/api/credit-estimates');
  const rows=(data.estimates||[]).map(row=>'<tr>'+
    '<td>'+esc(row.model)+'</td>'+
    '<td>'+esc(row.resolution)+'</td>'+
    '<td class="credit-rate">'+Number(row.credits_per_second||0).toFixed(2)+'</td>'+
    '<td>'+Number(row.sample_count||0)+'</td>'+
    '<td>'+fmtTS(row.updated_at)+'</td>'+
  '</tr>').join('');
  document.getElementById('creditEstimates').innerHTML=rows||'<tr><td colspan="5" class="muted">暂无估算样本</td></tr>';
}
async function loadIntegration(){
  const d=await jget('/admin/api/integration');
  document.getElementById('integration').innerHTML=
    'Base URL: <code>'+esc(d.base_url)+'</code><br/>'+
    'Health: <code>'+esc(d.health)+'</code><br/>'+
    'Sub2 Key: <code>'+esc(d.api_key_masked)+'</code><br/>'+
    'Provider: <code>'+esc(d.provider_mode)+'</code>';
}
async function importEmail(){
  const msg=document.getElementById('importMsg');
  try{
    const offline=document.getElementById('impOffline').checked;
    const d=await jpost('/admin/api/accounts/import',{
      email:document.getElementById('impEmail').value,
      password:document.getElementById('impPassword').value,
      proxy:document.getElementById('impProxy').value,
      offline:offline,
      login:!offline
    });
    msg.textContent='导入成功 id='+d.id+' balance='+d.balance;
    await refreshAll();
  }catch(e){msg.textContent='导入失败: '+e.message}
}
async function importToken(){
  const msg=document.getElementById('importMsg');
  try{
    const d=await jpost('/admin/api/accounts/import',{
      label:document.getElementById('impLabel').value,
      api_key:document.getElementById('impKey').value,
      proxy:document.getElementById('impProxy').value,
      balance:Number(document.getElementById('impBalance').value||0),
      offline:true
    });
    msg.textContent='Token 导入成功 id='+d.id+' balance='+d.balance;
    await refreshAll();
  }catch(e){msg.textContent='导入失败: '+e.message}
}
async function importBatch(){
  const msg=document.getElementById('importMsg');
  try{
    const d=await jpost('/admin/api/accounts/batch-import',{
      lines:document.getElementById('impLines').value,
      proxy:document.getElementById('impProxy').value,
      offline:document.getElementById('impOffline').checked
    });
    msg.textContent='批量完成 imported='+d.imported+' failed='+d.failed;
    await refreshAll();
  }catch(e){msg.textContent='批量失败: '+e.message}
}
async function refreshBalances(){ try{ await jpost('/admin/api/accounts/refresh',{}); await refreshAll(); }catch(e){ alert(e.message); } }
async function revalidate(id){ await jpost('/admin/api/accounts/'+id+'/revalidate',{}); await refreshAll(); }
async function relogin(id){
  try{
    const d=await jpost('/admin/api/accounts/'+id+'/relogin',{});
    alert('重登成功 balance='+d.balance);
    await refreshAll();
  }catch(e){ alert('重登失败: '+e.message); }
}
async function toggle(id,enabled){ await jpatch('/admin/api/accounts/'+id,{enabled:enabled}); await refreshAll(); }
async function delAcc(id){ if(!confirm('删除账号 '+id+'?'))return; await jdel('/admin/api/accounts/'+id); await refreshAll(); }
async function rotateKey(){
  // 这是给 Sub2 用的接入 Key（HEYGENSTUDIO_API_KEY），不是 HeyGen 网页账号密码。
  if(!confirm('确认轮换 Sub2 接入 API Key？轮换后 Sub2 必须改成新 Key，否则全部 401。')) return;
  const password=document.getElementById('rotatePassword').value;
  const d=await jpost('/admin/api/integration/api-key/rotate',{password});
  alert('新 Sub2 Key: '+d.api_key);
  await loadIntegration();
}
async function refreshAll(){ await Promise.all([loadPool(),loadLogs(),loadIntegration()]); }
refreshAll().catch(e=>alert(e.message));
setInterval(()=>refreshAll().catch(()=>{}), 15000);
</script>
</body></html>`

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
.import-workspace{display:grid;gap:18px;min-width:0}
.import-heading{display:flex;align-items:flex-start;justify-content:space-between;gap:18px;padding-bottom:16px;border-bottom:1px solid var(--line)}
.import-heading h2{margin:3px 0 6px;font-size:1.25rem;letter-spacing:0}
.import-eyebrow{margin:0;color:var(--accent);font-size:.72rem;font-weight:800;text-transform:uppercase}
.import-live{display:inline-flex;align-items:center;gap:8px;flex:0 0 auto;padding:7px 10px;border:1px solid #2d4d43;border-radius:6px;background:#11251f;color:var(--ok);font-size:.78rem;font-weight:700}
.import-live-dot{width:7px;height:7px;border-radius:50%;background:currentColor}
.import-layout{display:grid;grid-template-columns:220px minmax(0,1fr);gap:18px;min-width:0}
.import-methods{display:grid;align-content:start;gap:6px}
.import-method{display:grid;grid-template-columns:30px minmax(0,1fr);gap:10px;align-items:center;width:100%;min-height:62px;padding:10px;border:1px solid transparent;border-radius:8px;background:transparent;color:var(--text);text-align:left}
.import-method:hover{border-color:#314468;background:#111c31}
.import-method.active{border-color:#3a5f9d;background:#152744}
.import-method-icon{display:grid;width:30px;height:30px;place-items:center;border-radius:6px;background:#1c2b49;color:var(--accent);font-size:1rem}
.import-method-copy{display:grid;gap:2px;min-width:0}
.import-method-copy strong{font-size:.86rem}
.import-method-copy small{color:var(--muted);font-size:.72rem;font-weight:500;white-space:normal}
.import-canvas{min-width:0;border:1px solid var(--line);border-radius:8px;background:var(--panel)}
.import-panel{display:none;gap:18px;padding:20px}
.import-panel.active{display:grid}
.import-panel-head{display:flex;align-items:flex-start;justify-content:space-between;gap:14px}
.import-panel-head h3{margin:0 0 5px;color:var(--text);font-size:1rem}
.import-step{display:grid;width:30px;height:30px;place-items:center;flex:0 0 auto;border:1px solid var(--line);border-radius:6px;color:var(--muted);font-size:.72rem;font-weight:800}
.import-fields{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px}
.import-field{display:grid;gap:7px;min-width:0;color:var(--text);font-size:.8rem;font-weight:700}
.import-field.full{grid-column:1/-1}
.import-field small{color:var(--muted);font-size:.7rem;font-weight:500}
.import-field textarea{resize:vertical;min-height:112px}
.import-actions{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;padding-top:2px}
.import-actions button{display:inline-flex;align-items:center;justify-content:center;gap:7px;min-width:150px}
.import-primary{background:#4f7ee8}
.import-primary:hover{background:#416fda}
.import-caption{color:var(--muted);font-size:.75rem}
.import-feedback{display:none;min-height:42px;align-items:center;gap:9px;border:1px solid var(--line);border-radius:8px;padding:10px 12px;background:#0f1829;color:var(--muted);font-size:.82rem;white-space:pre-wrap}
.import-feedback.visible{display:flex}
.import-feedback.success{border-color:#2d594a;background:#10251f;color:var(--ok)}
.import-feedback.error{border-color:#63343d;background:#28171d;color:#ff9aa8}
.import-feedback.busy{border-color:#365583;background:#14233b;color:#a9c6ff}
.import-batch-meta{display:flex;align-items:center;justify-content:space-between;gap:10px;color:var(--muted);font-size:.75rem}
.subscription-flow{display:grid;gap:18px}
.subscription-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px}
.subscription-field{display:grid;gap:7px;min-width:0;color:var(--text);font-size:.8rem;font-weight:700}
.subscription-field.full{grid-column:1/-1}
.subscription-field small{color:var(--muted);font-size:.7rem;font-weight:500}
  .subscription-warning{display:flex;align-items:flex-start;gap:9px;border:1px solid #5c4c28;border-radius:8px;padding:10px 12px;background:#261f12;color:#f0d48a;font-size:.78rem;line-height:1.5}
  .subscription-progress{display:grid;grid-template-columns:repeat(6,minmax(0,1fr));gap:8px}
  .subscription-progress-step{display:grid;gap:5px;min-width:0;border-top:2px solid var(--line);padding-top:9px;color:var(--muted);font-size:.72rem}
  .subscription-progress-step b{font-size:.68rem;font-variant-numeric:tabular-nums}
  .subscription-progress-step.active{border-color:var(--accent);color:#b9d0ff}
  .subscription-progress-step.done{border-color:var(--ok);color:var(--ok)}
  .subscription-actions{display:flex;align-items:center;justify-content:flex-end;gap:10px;flex-wrap:wrap}
  .subscription-actions button{display:inline-flex;align-items:center;justify-content:center;gap:7px;min-width:170px}
  .subscription-secondary{border:1px solid var(--line);background:#1b2742}
  .subscription-secondary:disabled,.import-primary:disabled{opacity:.55;cursor:not-allowed}
@media(max-width:980px){.layout{grid-template-columns:1fr}.sidebar{position:fixed;inset:0 auto 0 0;width:min(280px,84vw);z-index:20;transform:translateX(-100%);transition:transform .2s ease;flex-direction:column;flex-wrap:nowrap}.sidebar-nav{width:100%}body.sidebar-open .sidebar{transform:translateX(0)}.sidebar-backdrop{position:fixed;inset:0;z-index:10;border:0;background:rgba(0,0,0,.5)}body.sidebar-open .sidebar-backdrop{display:block}.side-foot{margin-top:auto;border-top:1px solid var(--line);padding-top:12px}.sidebar-toggle{display:inline-grid;place-items:center}.grid{grid-template-columns:repeat(2,1fr)}.video-controls{grid-template-columns:repeat(2,minmax(0,1fr))}}
  @media(max-width:760px){main{padding:16px}.import-heading{display:grid}.import-live{justify-self:start}.import-layout{grid-template-columns:1fr}.import-methods{grid-template-columns:repeat(2,minmax(0,1fr))}.import-method{grid-template-columns:1fr;justify-items:center;text-align:center;min-height:84px}.import-method-copy small{display:none}.import-fields,.subscription-grid,.subscription-progress{grid-template-columns:1fr}.import-field.full,.subscription-field.full{grid-column:auto}.import-actions,.subscription-actions{align-items:stretch}.import-actions button,.subscription-actions button{width:100%}}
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
        <section class="import-workspace">
          <div class="import-heading">
            <div>
              <p class="import-eyebrow">Account pool</p>
              <h2>添加账号</h2>
              <p class="muted">选择一种凭据来源。邮箱登录成功后会读取实时额度并保存账号。</p>
            </div>
            <span class="import-live"><span class="import-live-dot"></span>HTTP 实时验证</span>
          </div>
          <div class="import-layout">
            <div class="import-methods" role="tablist" aria-label="账号导入方式">
              <button id="import-mode-email" class="import-method active" type="button" role="tab" aria-selected="true" aria-controls="import-panel-email" data-import-mode="email">
                <span class="import-method-icon">↪</span><span class="import-method-copy"><strong>邮箱登录</strong><small>实时登录并读取额度</small></span>
              </button>
              <button id="import-mode-token" class="import-method" type="button" role="tab" aria-selected="false" aria-controls="import-panel-token" data-import-mode="token">
                <span class="import-method-icon">⌁</span><span class="import-method-copy"><strong>Token 凭据</strong><small>保存已有会话凭据</small></span>
              </button>
              <button id="import-mode-batch" class="import-method" type="button" role="tab" aria-selected="false" aria-controls="import-panel-batch" data-import-mode="batch">
                <span class="import-method-icon">≡</span><span class="import-method-copy"><strong>批量账号</strong><small>逐个登录并返回结果</small></span>
              </button>
              <button id="import-mode-subscription" class="import-method" type="button" role="tab" aria-selected="false" aria-controls="import-panel-subscription" data-import-mode="subscription">
                <span class="import-method-icon">◆</span><span class="import-method-copy"><strong>Pro 开通</strong><small>注册、优惠码与订阅</small></span>
              </button>
            </div>
            <div class="import-canvas">
              <div class="import-panel active" id="import-panel-email" role="tabpanel" aria-labelledby="import-mode-email">
                <div class="import-panel-head">
                  <div><h3>邮箱登录</h3><div class="muted">登录成功、额度可读后才会写入账号池。</div></div>
                  <span class="import-step">01</span>
                </div>
                <div class="import-fields">
                  <label class="import-field">邮箱<input id="impEmail" type="email" autocomplete="username" placeholder="name@example.com"/></label>
                  <label class="import-field">密码<input id="impPassword" type="password" autocomplete="current-password" placeholder="输入网页登录密码"/></label>
                  <label class="import-field full">代理地址 <small>可选</small><input id="impProxy" placeholder="http://user:pass@host:port"/></label>
                </div>
                <div class="import-actions">
                  <span class="import-caption">成功后自动保存凭据与实时额度</span>
                  <button id="impEmailSubmit" class="import-primary" type="button" onclick="importEmail()"><span>↪</span>登录并保存</button>
                </div>
              </div>
              <div class="import-panel" id="import-panel-token" role="tabpanel" aria-labelledby="import-mode-token" hidden>
                <div class="import-panel-head">
                  <div><h3>Token 凭据</h3><div class="muted">粘贴已有会话 Token，保存后可在账号列表同步额度。</div></div>
                  <span class="import-step">02</span>
                </div>
                <div class="import-fields">
                  <label class="import-field">账号标识 <small>可选</small><input id="impLabel" placeholder="邮箱或自定义标签"/></label>
                  <label class="import-field">代理地址 <small>可选</small><input id="impTokenProxy" placeholder="http://user:pass@host:port"/></label>
                  <label class="import-field full">Token / Cookie<textarea id="impKey" rows="3" placeholder="access_token 或 token||cookie"></textarea></label>
                </div>
                <div class="import-actions">
                  <span class="import-caption">凭据不会显示在账号列表中</span>
                  <button class="import-primary" type="button" onclick="importToken()"><span>⌁</span>保存 Token</button>
                </div>
              </div>
              <div class="import-panel" id="import-panel-batch" role="tabpanel" aria-labelledby="import-mode-batch" hidden>
                <div class="import-panel-head">
                  <div><h3>批量账号</h3><div class="muted">每行一个邮箱和密码，服务端按顺序登录并写入成功账号。</div></div>
                  <span class="import-step">03</span>
                </div>
                <div class="import-fields">
                  <label class="import-field full">统一代理 <small>可选</small><input id="impBatchProxy" placeholder="http://user:pass@host:port"/></label>
                  <label class="import-field full">账号清单<textarea id="impLines" rows="9" placeholder="a@example.com----password1&#10;b@example.com----password2"></textarea></label>
                </div>
                <div class="import-batch-meta"><span id="importBatchCount">0 个账号</span><span>失败项不会覆盖已有账号</span></div>
                <div class="import-actions">
                  <span class="import-caption">逐个请求，避免同时触发上游登录限制</span>
                  <button id="impBatchSubmit" class="import-primary" type="button" onclick="importBatch()"><span>≡</span>开始批量登录</button>
                </div>
              </div>
              <div class="import-panel" id="import-panel-subscription" role="tabpanel" aria-labelledby="import-mode-subscription" hidden>
                <div class="import-panel-head">
                  <div><h3>自动注册并开通 Pro 月付</h3><div class="muted">自动注册、验证邮箱、设置密码并打开 Stripe 月付卡表单。</div></div>
                  <span class="import-step">04</span>
                </div>
                <div class="subscription-flow">
                  <div class="subscription-grid">
                    <label class="subscription-field">注册邮箱<input id="subscriptionEmail" type="email" autocomplete="email" placeholder="name@example.com"/></label>
                    <label class="subscription-field">收件箱密码<input id="subscriptionMailPassword" type="password" autocomplete="off" placeholder="mail.com 邮箱密码"/></label>
                    <label class="subscription-field">设置密码 <small>至少 8 位，含大小写、数字和特殊字符</small><input id="subscriptionPassword" type="password" autocomplete="new-password" placeholder="设置 HeyGen 登录密码"/></label>
                    <label class="subscription-field">优惠码<input id="subscriptionPromo" autocomplete="off" placeholder="Pro 三个月优惠码"/></label>
                    <label class="subscription-field full">代理地址 <small>可选</small><input id="subscriptionProxy" autocomplete="off" placeholder="http://user:pass@host:port"/></label>
                  </div>
                  <div class="subscription-progress" id="subscriptionProgress" aria-label="自动开通进度">
                    <div class="subscription-progress-step" data-subscription-step="0"><b>01</b><span>注册</span></div>
                    <div class="subscription-progress-step" data-subscription-step="1"><b>02</b><span>邮箱验证</span></div>
                    <div class="subscription-progress-step" data-subscription-step="2"><b>03</b><span>设置密码</span></div>
                    <div class="subscription-progress-step" data-subscription-step="3"><b>04</b><span>打开月付</span></div>
                    <div class="subscription-progress-step" data-subscription-step="4"><b>05</b><span>等待付款</span></div>
                    <div class="subscription-progress-step" data-subscription-step="5"><b>06</b><span>校验入库</span></div>
                  </div>
                  <div class="subscription-warning"><span>!</span><span>Stripe 卡号、有效期和安全码只在官方页面填写；后台只等待付款回调，不保存或代提交银行卡。</span></div>
                  <div class="subscription-actions">
                    <button id="subscriptionStartButton" class="import-primary" type="button" onclick="startSubscription()"><span>▶</span>开始自动开通</button>
                    <button id="subscriptionCancelButton" class="subscription-secondary" type="button" onclick="cancelSubscription()" hidden><span>×</span>取消任务</button>
                  </div>
                  <div id="subscriptionMsg" class="import-feedback" role="status" aria-live="polite"></div>
                </div>
              </div>
            </div>
          </div>
          <div id="importMsg" class="import-feedback" role="status" aria-live="polite"></div>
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
function setImportMode(mode){
  const selected=['email','token','batch','subscription'].includes(mode)?mode:'email';
  document.querySelectorAll('[data-import-mode]').forEach(btn=>{
    const active=btn.dataset.importMode===selected;
    btn.classList.toggle('active',active);
    btn.setAttribute('aria-selected',String(active));
  });
  document.querySelectorAll('.import-panel').forEach(panel=>{
    const active=panel.id==='import-panel-'+selected;
    panel.classList.toggle('active',active);
    panel.hidden=!active;
  });
  return selected;
}
document.querySelectorAll('[data-import-mode]').forEach(btn=>btn.addEventListener('click',()=>setImportMode(btn.dataset.importMode)));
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
function setImportFeedback(message,state){
  const target=document.getElementById('importMsg');
  target.textContent=message||'';
  target.className='import-feedback'+(message?' visible':'')+(state?' '+state:'');
}
function parseBatchAccounts(value){
  const entries=[];
  const invalid=[];
  String(value||'').split(/\r?\n/).forEach((raw,index)=>{
    const line=raw.trim();
    if(!line)return;
    const separator=line.indexOf('----');
    if(separator<=0){invalid.push('第 '+(index+1)+' 行格式错误');return;}
    const email=line.slice(0,separator).trim();
    const password=line.slice(separator+4).trim();
    if(!email.includes('@')||!password){invalid.push('第 '+(index+1)+' 行邮箱或密码无效');return;}
    entries.push({email:email,password:password});
  });
  return {entries:entries,invalid:invalid};
}
function updateBatchCount(){
  const parsed=parseBatchAccounts(document.getElementById('impLines').value);
  const suffix=parsed.invalid.length?' · '+parsed.invalid.length+' 行待修正':'';
  document.getElementById('importBatchCount').textContent=parsed.entries.length+' 个账号'+suffix;
}
document.getElementById('impLines').addEventListener('input',updateBatchCount);
async function importEmail(){
  const button=document.getElementById('impEmailSubmit');
  const email=document.getElementById('impEmail').value.trim();
  const password=document.getElementById('impPassword').value;
  if(!email.includes('@')||!password){setImportFeedback('请填写有效邮箱和密码。','error');return;}
  button.disabled=true;
  setImportFeedback('正在登录并读取实时额度…','busy');
  try{
    const d=await jpost('/admin/api/accounts/login',{
      email:email,
      password:password,
      proxy:document.getElementById('impProxy').value.trim()
    });
    document.getElementById('impPassword').value='';
    setImportFeedback('已登录并保存 · '+d.label+' · 实时额度 '+d.balance,'success');
    await refreshAll();
  }catch(e){setImportFeedback('登录失败，账号未保存：'+e.message,'error')}
  finally{button.disabled=false;}
}
async function importToken(){
  const key=document.getElementById('impKey').value.trim();
  if(!key){setImportFeedback('请粘贴 Token 或完整会话凭据。','error');return;}
  setImportFeedback('正在保存 Token 凭据…','busy');
  try{
    const d=await jpost('/admin/api/accounts/import',{
      label:document.getElementById('impLabel').value.trim(),
      api_key:key,
      proxy:document.getElementById('impTokenProxy').value.trim(),
      balance:0,
      offline:true
    });
    document.getElementById('impKey').value='';
    setImportFeedback('Token 已保存 · '+d.label+' · 当前额度 '+d.balance,'success');
    await refreshAll();
  }catch(e){setImportFeedback('Token 保存失败：'+e.message,'error')}
}
async function importBatch(){
  const parsed=parseBatchAccounts(document.getElementById('impLines').value);
  const button=document.getElementById('impBatchSubmit');
  if(parsed.invalid.length){setImportFeedback(parsed.invalid.join('；'),'error');return;}
  if(!parsed.entries.length){setImportFeedback('请按“邮箱----密码”每行填写一个账号。','error');return;}
  button.disabled=true;
  let success=0;
  const failures=[];
  const proxy=document.getElementById('impBatchProxy').value.trim();
  try{
    for(let index=0;index<parsed.entries.length;index++){
      const entry=parsed.entries[index];
      setImportFeedback('正在登录 '+(index+1)+' / '+parsed.entries.length+' · '+entry.email,'busy');
      try{
        await jpost('/admin/api/accounts/login',{email:entry.email,password:entry.password,proxy:proxy});
        success++;
      }catch(e){failures.push(entry.email+'：'+e.message);}
    }
    const summary='批量登录完成 · 成功 '+success+' · 失败 '+failures.length;
    setImportFeedback(failures.length?summary+'\n'+failures.join('\n'):summary,failures.length?'error':'success');
    if(success>0)await refreshAll();
  }finally{button.disabled=false;}
}
const subscriptionStateIndex={
  queued:0,opening_signup:0,waiting_signup:0,captcha_required:0,
  waiting_magic_link:1,opening_magic_link:1,
  setting_password:2,opening_checkout:3,waiting_payment:4,syncing_account:5,
  completed:5
};
const subscriptionStateText={
  queued:'任务已排队',opening_signup:'正在打开隔离浏览器',waiting_signup:'等待 HeyGen 发送验证邮件',captcha_required:'请在弹出的浏览器中完成真人校验',
  waiting_magic_link:'正在等待最新 Magic Link',opening_magic_link:'正在打开 Magic Link 并建立会话',setting_password:'正在设置 HeyGen 密码',
  opening_checkout:'正在打开 Pro 月付结算页并应用优惠码',waiting_payment:'Stripe 月付卡表单已打开，请手动填写并确认付款',
  syncing_account:'付款已回调，正在校验最新额度并保存账号',completed:'Pro 月付已确认，账号和实时额度已保存',
  failed:'自动开通失败',canceled:'自动开通已取消'
};
let subscriptionFlowID=sessionStorage.getItem('heygenstudio.subscription.id')||'';
let subscriptionPollTimer=0;
let subscriptionLastIndex=0;
function subscriptionTerminal(state){return ['completed','failed','canceled'].includes(state)}
function setSubscriptionMessage(message,state){
  const target=document.getElementById('subscriptionMsg');
  target.textContent=message||'';
  target.className='import-feedback'+(message?' visible':'')+(state?' '+state:'');
}
function renderSubscription(status){
  if(!status)return;
  const current=subscriptionStateIndex[status.state];
  if(Number.isInteger(current))subscriptionLastIndex=Math.max(subscriptionLastIndex,current);
  document.querySelectorAll('[data-subscription-step]').forEach(step=>{
    const index=Number(step.dataset.subscriptionStep);
    step.classList.toggle('done',status.state==='completed'||index<subscriptionLastIndex);
    step.classList.toggle('active',status.state!=='completed'&&status.state!=='failed'&&status.state!=='canceled'&&index===current);
  });
  const active=!subscriptionTerminal(status.state);
  document.getElementById('subscriptionStartButton').disabled=active;
  document.getElementById('subscriptionCancelButton').hidden=!active;
  if(status.state==='completed')setSubscriptionMessage(subscriptionStateText.completed+' · 额度 '+status.balance,'success');
  else if(status.state==='failed')setSubscriptionMessage(status.message,'error');
  else if(status.state==='canceled')setSubscriptionMessage(subscriptionStateText.canceled,'error');
  else setSubscriptionMessage(subscriptionStateText[status.state]||status.message,'busy');
  if(status.state==='completed')refreshAll().catch(()=>{});
}
async function pollSubscription(id){
  if(id!==subscriptionFlowID)return;
  try{
    const status=await jget('/admin/api/subscriptions/'+encodeURIComponent(id));
    renderSubscription(status);
    if(subscriptionTerminal(status.state)){
      subscriptionFlowID='';
      sessionStorage.removeItem('heygenstudio.subscription.id');
      return;
    }
  }catch(e){
    if(String(e.message).includes('subscription flow not found')){
      subscriptionFlowID='';
      sessionStorage.removeItem('heygenstudio.subscription.id');
      document.getElementById('subscriptionStartButton').disabled=false;
      document.getElementById('subscriptionCancelButton').hidden=true;
      setSubscriptionMessage('原任务已结束或服务已重启，请重新开始。','error');
      return;
    }
    setSubscriptionMessage('任务状态读取失败：'+e.message,'error');
  }
  if(id===subscriptionFlowID)subscriptionPollTimer=window.setTimeout(()=>pollSubscription(id),1000);
}
async function startSubscription(){
  const button=document.getElementById('subscriptionStartButton');
  const email=document.getElementById('subscriptionEmail').value.trim();
  const mailPassword=document.getElementById('subscriptionMailPassword').value;
  const password=document.getElementById('subscriptionPassword').value;
  const promo=document.getElementById('subscriptionPromo').value.trim();
  if(!email.includes('@')||!mailPassword||!password||!promo){setSubscriptionMessage('请填写邮箱、收件箱密码、HeyGen 密码和优惠码。','error');return;}
  if(password.length<8||!/[A-Z]/.test(password)||!/[a-z]/.test(password)||!/[0-9]/.test(password)||!/[^A-Za-z0-9\s]/.test(password)){setSubscriptionMessage('HeyGen 密码至少 8 位，并包含大写、小写、数字和特殊字符。','error');return;}
  button.disabled=true;
  setSubscriptionMessage('正在启动自动开通任务……','busy');
  try{
    const status=await jpost('/admin/api/subscriptions',{email:email,mail_password:mailPassword,password:password,promo_code:promo,proxy:document.getElementById('subscriptionProxy').value.trim()});
    subscriptionFlowID=status.id;
    subscriptionLastIndex=0;
    sessionStorage.setItem('heygenstudio.subscription.id',subscriptionFlowID);
    document.getElementById('subscriptionMailPassword').value='';
    document.getElementById('subscriptionPassword').value='';
    document.getElementById('subscriptionPromo').value='';
    renderSubscription(status);
    window.clearTimeout(subscriptionPollTimer);
    pollSubscription(subscriptionFlowID);
  }catch(e){button.disabled=false;setSubscriptionMessage('自动开通未启动：'+e.message,'error');}
}
async function cancelSubscription(){
  if(!subscriptionFlowID)return;
  try{
    await jdel('/admin/api/subscriptions/'+encodeURIComponent(subscriptionFlowID));
    subscriptionFlowID='';
    sessionStorage.removeItem('heygenstudio.subscription.id');
    window.clearTimeout(subscriptionPollTimer);
    setSubscriptionMessage('自动开通已取消（浏览器会话正在关闭）。','error');
    document.getElementById('subscriptionStartButton').disabled=false;
    document.getElementById('subscriptionCancelButton').hidden=true;
  }catch(e){setSubscriptionMessage('取消失败：'+e.message,'error');}
}
if(subscriptionFlowID)pollSubscription(subscriptionFlowID);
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

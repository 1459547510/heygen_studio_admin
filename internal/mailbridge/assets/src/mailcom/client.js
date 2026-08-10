'use strict';

const fs = require('node:fs/promises');
const path = require('node:path');
const crypto = require('node:crypto');
const { clampNumber } = require('../utils');

const PROVIDER = 'mail.com';
const TRANSPORT = 'webmailer';
const DEFAULT_LIMIT = 10;
const MAX_LIMIT = 50;
const SESSION_CACHE_TTL_MS = 10 * 60 * 1000;
const USER_AGENT =
  'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/148.0.0.0 Safari/537.36';

// Public SPA client secret is literally seven asterisks in shipped configs.
const PASSPORT_PUBLIC_SECRET = '*******';
const LIST_CLIENT_ID = 'mailcom_webmailermaillist_passport_live';
const LIST_DEVICE_NAME = 'webmailer-mail-list';
const LIST_X_UI_APP = 'mailcom.@mamdev/webmailer.domains.mail-list/6.5.4';
const DETAIL_CLIENT_ID = 'mailcom_maildetail_passport_live';
const DETAIL_DEVICE_NAME = 'webmailer-mail-detail';
const DETAIL_X_UI_APP = 'mailcom.@mamdev/webmailer.domains.mail-detail/7.38.2';
const OAUTH_TOKEN_URL = 'https://oauthbridge.navigator-lxa.mail.com/navigator/oauth2/token';
const MAIL_LIST_URL = 'https://maillist.mail.com/Mailbox/Mail';
const MAIL_BODY_URL = 'https://webmail-cats-live.mail.com/mailbox/primary/mailbody';

const RUNTIME_ROOT = process.env.MAILCOM_RUNTIME_ROOT
  ? path.resolve(process.env.MAILCOM_RUNTIME_ROOT)
  : path.join(__dirname, '..', '..', 'runtime', 'mailcom');
const PERSIST_PASSWORD = process.env.MAILCOM_PERSIST_PASSWORD === '1';
const ACCOUNTS_FILE = path.join(RUNTIME_ROOT, 'accounts.json');
const SESSIONS_DIR = path.join(RUNTIME_ROOT, 'sessions');
const DEBUG_DIR = path.join(RUNTIME_ROOT, 'debug');

const accountLocks = new Map();

class MailComError extends Error {
  constructor(code, message, statusCode = 500, details = null) {
    super(message);
    this.name = 'MailComError';
    this.code = code;
    this.statusCode = statusCode;
    this.details = details;
  }
}

class CookieJar {
  constructor(seed) {
    this.cookies = new Map(Object.entries(seed || {}));
  }

  ingest(headers) {
    const setCookies = typeof headers.getSetCookie === 'function' ? headers.getSetCookie() : [];
    for (const headerValue of setCookies) {
      const [pair, ...attributes] = String(headerValue).split(';');
      const separatorIndex = pair.indexOf('=');
      if (separatorIndex === -1) {
        continue;
      }

      const name = pair.slice(0, separatorIndex).trim();
      const value = pair.slice(separatorIndex + 1).trim();
      const normalizedAttributes = attributes.map((item) => item.trim().toLowerCase());
      const expired =
        normalizedAttributes.includes('max-age=0') ||
        normalizedAttributes.includes('expires=thu, 01 jan 1970 00:00:00 gmt');

      if (expired) {
        this.cookies.delete(name);
      } else {
        this.cookies.set(name, value);
      }
    }
  }

  headerValue() {
    return [...this.cookies.entries()]
      .map(([name, value]) => `${name}=${value}`)
      .join('; ');
  }

  isEmpty() {
    return this.cookies.size === 0;
  }

  toJSON() {
    return Object.fromEntries(this.cookies.entries());
  }
}

async function fetchMailViaMailCom(input) {
  const username = normalizeUsername(input.username);
  const limit = clampNumber(input.limit, {
    min: 1,
    max: MAX_LIMIT,
    defaultValue: DEFAULT_LIMIT
  });

  return withAccountLock(username, async () => {
    const mailbox = await ensureMailboxAccess({
      username,
      password: normalizeOptionalText(input.password),
      otpCode: normalizeOptionalText(input.otpCode)
    });
    const messages = await listInboxMessages({
      jar: mailbox.jar,
      sid: mailbox.sid,
      accessToken: mailbox.listAccessToken,
      limit
    });

    return {
      provider: PROVIDER,
      transport: TRANSPORT,
      auth: mailbox.auth,
      mailbox: {
        path: 'INBOX',
        exists: null
      },
      count: messages.length,
      messages
    };
  });
}

async function previewMailViaMailCom(input) {
  const username = normalizeUsername(input.username);
  const mailId = normalizeRequiredText(input.mailId, 'mailId 不能为空。', 'MAILBOX_LOAD_FAILED');
  const folderId = normalizeOptionalText(input.folderId) || 'INBOX';

  return withAccountLock(username, async () => {
    const mailbox = await ensureMailboxAccess({
      username,
      password: normalizeOptionalText(input.password),
      otpCode: normalizeOptionalText(input.otpCode)
    });

    const messages = await listInboxMessages({
      jar: mailbox.jar,
      sid: mailbox.sid,
      accessToken: mailbox.listAccessToken,
      limit: 50
    });
    const meta = messages.find((item) => item.id === mailId) || {
      id: mailId,
      folderId,
      subject: '(No Subject)',
      from: '',
      date: ''
    };

    const rawHtml = await loadMailBody({
      username,
      jar: mailbox.jar,
      sid: mailbox.sid,
      accessToken: mailbox.detailAccessToken,
      mailId
    });

    return {
      provider: PROVIDER,
      transport: TRANSPORT,
      auth: mailbox.auth,
      message: {
        id: mailId,
        folderId: meta.folderId || folderId,
        subject: meta.subject || '(No Subject)',
        from: meta.from || '',
        date: meta.date || '',
        html: sanitizeMailHtml(rawHtml)
      }
    };
  });
}

async function ensureMailboxAccess({ username, password = null, otpCode = null }) {
  await ensureRuntimeDirs();

  let usedCachedSession = false;
  let usedCachedCredentials = false;
  let usedOtpCode = false;

  let accountStore = await readAccountStore();
  const cachedAccount = accountStore[username.toLowerCase()] || null;
  const passwordToUse = password || (PERSIST_PASSWORD ? cachedAccount?.password : null);
  const sessionState = await readSessionState(username);
  let restored = null;
  let sessionError = null;

  if (sessionState) {
    if (isSessionStateExpired(sessionState)) {
      sessionError = new MailComError('SESSION_RESTORE_FAILED', '缓存 session 已过期。', 401);
      await deleteSessionState(username);
    } else {
      try {
        restored = await tryRestoreSession(username, sessionState);
        usedCachedSession = true;
      } catch (error) {
        sessionError = error;
        await deleteSessionState(username);
      }
    }
  }

  if (!restored) {
    if (!passwordToUse) {
      if (sessionError) {
        throw new MailComError(
          'ACCOUNT_NOT_CACHED',
          '缓存登录态已失效，且当前账号没有可用密码缓存，请提供 password 重新登录。',
          401
        );
      }

      throw new MailComError(
        'ACCOUNT_NOT_CACHED',
        '当前账号未缓存，首次抓取必须提供 password。',
        401
      );
    }

    usedCachedCredentials = PERSIST_PASSWORD && !password && Boolean(cachedAccount?.password);
    restored = await loginAndLoadInbox({ username, password: passwordToUse, otpCode });
    usedOtpCode = restored.usedOtpCode;

    if (passwordToUse && PERSIST_PASSWORD) {
      accountStore = await upsertAccountPassword(username, passwordToUse, accountStore);
    }

    await writeSessionState(username, {
      username,
      savedAt: new Date().toISOString(),
      expiresAt: new Date(Date.now() + SESSION_CACHE_TTL_MS).toISOString(),
      sid: restored.sid,
      inboxUrl: restored.inboxUrl,
      folderUrl: restored.folderUrl,
      cookies: restored.jar.toJSON()
    });
  }

  return {
    ...restored,
    auth: {
      usedCachedSession,
      usedCachedCredentials,
      usedOtpCode
    }
  };
}

async function loginAndLoadInbox({ username, password, otpCode }) {
  const jar = new CookieJar();
  let usedOtpCode = false;

  const homepage = await requestPage('https://www.mail.com/', { jar, stage: 'homepage' });
  const loginForm = extractLoginForm(homepage.text);
  if (!loginForm) {
    const debugId = await writeDebugDump(username, 'homepage-login-form-missing', homepage);
    throw new MailComError('LOGIN_REQUIRED', '无法解析 mail.com 登录表单。', 502, { debugId });
  }

  const loginResponse = await requestPage(resolveUrl(loginForm.action, homepage.finalUrl), {
    method: 'POST',
    body: buildFormParams(loginForm, { username, password }),
    jar,
    referer: homepage.finalUrl,
    stage: 'login-submit'
  });

  const loginOutcome = evaluateLoginResponse(loginResponse);
  if (loginOutcome.error) {
    throw loginOutcome.error;
  }

  let loginGate = loginResponse;
  let navigatorLoginUrl = null;
  if (loginOutcome.redirectUrl) {
    navigatorLoginUrl = loginOutcome.redirectUrl;
    loginGate = await requestPage(loginOutcome.redirectUrl, {
      jar,
      referer: homepage.finalUrl,
      stage: 'navigator-login'
    });
  }

  let haloginUrl = extractRedirectUrl(loginGate.text);
  if (!haloginUrl && isRedirectStatus(loginGate.response.status)) {
    haloginUrl = loginGate.response.headers.get('location');
  }

  if (!haloginUrl) {
    const otpAttempt = await maybeHandleOtpChallenge({
      username,
      page: loginGate,
      jar,
      otpCode
    });
    if (otpAttempt) {
      usedOtpCode = otpAttempt.usedOtpCode;
      haloginUrl = extractRedirectUrl(otpAttempt.page.text);
      if (!haloginUrl && isRedirectStatus(otpAttempt.page.response.status)) {
        haloginUrl = otpAttempt.page.response.headers.get('location');
      }
    }
  }

  if (!haloginUrl) {
    const challengeError = classifyInteractiveChallenge(loginGate, Boolean(otpCode));
    if (challengeError) {
      throw challengeError;
    }
    const debugId = await writeDebugDump(username, 'halogin-url-missing', loginGate);
    throw new MailComError('LOGIN_REQUIRED', 'mail.com 登录链路未返回预期的 halogin 跳转。', 502, {
      debugId
    });
  }

  // /halogin is relative to navigator login URL, not the original login POST URL.
  const haloBase = navigatorLoginUrl || loginGate.finalUrl;
  return completeInboxBootstrap({
    username,
    jar,
    haloginUrl: resolveUrl(haloginUrl, haloBase),
    usedOtpCode
  });
}

async function completeInboxBootstrap({ username, jar, haloginUrl, usedOtpCode }) {
  const haloPage = await requestPage(haloginUrl, { jar, stage: 'halogin' });

  const haloChallengeError = classifyInteractiveChallenge(haloPage, usedOtpCode);
  if (haloChallengeError) {
    throw haloChallengeError;
  }

  const sidLocation = haloPage.response.headers.get('location');
  if (!sidLocation || !/[?&]sid=/.test(sidLocation)) {
    const debugId = await writeDebugDump(username, 'sid-missing', haloPage);
    throw new MailComError('LOGIN_REQUIRED', 'mail.com halogin 未返回 sid。', 502, { debugId });
  }

  const sidUrl = resolveUrl(sidLocation, haloPage.finalUrl);
  const sid = extractQueryParam(sidUrl, 'sid');
  if (!sid) {
    const debugId = await writeDebugDump(username, 'sid-parse-failed', haloPage);
    throw new MailComError('LOGIN_REQUIRED', 'mail.com sid 解析失败。', 502, { debugId });
  }

  await requestPage(sidUrl, { jar, stage: 'navigator-home' });
  const resolver = await requestJson(
    `https://navigator-lxa.mail.com/navigator/resolve/applications/mail?sid=${encodeURIComponent(sid)}`,
    { jar, stage: 'resolve-mail-app' }
  );

  const mailApp = resolver?.data?.apps?.mail || resolver?.apps?.mail || null;
  const inboxUrl = mailApp?.url_map?.inbox || mailApp?.url_map?.default || null;

  if (!inboxUrl) {
    const debugId = await writeDebugDump(username, 'mail-app-url-missing', {
      finalUrl: resolver?.finalUrl || '',
      text: JSON.stringify(resolver?.data || resolver || {}, null, 2),
      response: resolver?.response || { status: 200, headers: new Headers() }
    });
    throw new MailComError('MAILBOX_LOAD_FAILED', 'mail.com 未返回 Inbox 入口地址。', 502, {
      debugId
    });
  }

  // Touch webmailer shell so session cookies settle on the new SPA domain.
  await openWebmailerShell({ username, jar, entryUrl: inboxUrl });

  const listAccessToken = await fetchPassportAccessToken({
    jar,
    sid,
    clientId: LIST_CLIENT_ID,
    deviceName: LIST_DEVICE_NAME,
    scopes: ['mail_mailbox_r'],
    xUiApp: LIST_X_UI_APP
  });
  const detailAccessToken = await fetchPassportAccessToken({
    jar,
    sid,
    clientId: DETAIL_CLIENT_ID,
    deviceName: DETAIL_DEVICE_NAME,
    scopes: ['mail_mailbox_r'],
    xUiApp: DETAIL_X_UI_APP
  });

  // Validate mailbox access early so login failures surface here.
  await listInboxMessages({ jar, sid, accessToken: listAccessToken, limit: 1 });

  return {
    sid,
    inboxUrl,
    folderUrl: inboxUrl,
    jar,
    listAccessToken,
    detailAccessToken,
    usedOtpCode
  };
}

async function tryRestoreSession(username, sessionState) {
  if (!sessionState || !sessionState.cookies || typeof sessionState.cookies !== 'object') {
    throw new MailComError('SESSION_RESTORE_FAILED', '缓存 session 数据不完整。', 401);
  }
  if (!sessionState.sid) {
    throw new MailComError('SESSION_RESTORE_FAILED', '缓存 session 缺少 sid。', 401);
  }

  const jar = new CookieJar(sessionState.cookies);
  let inboxUrl = sessionState.inboxUrl || null;

  try {
    if (!inboxUrl) {
      const resolver = await requestJson(
        `https://navigator-lxa.mail.com/navigator/resolve/applications/mail?sid=${encodeURIComponent(sessionState.sid)}`,
        {
          jar,
          stage: 'restore-resolve-mail-app',
          tolerateHttpErrors: true
        }
      );
      const mailApp = resolver?.data?.apps?.mail || resolver?.apps?.mail || null;
      inboxUrl = mailApp?.url_map?.inbox || mailApp?.url_map?.default || null;
    }

    if (inboxUrl) {
      await openWebmailerShell({ username, jar, entryUrl: inboxUrl, silent: true });
    }

    const listAccessToken = await fetchPassportAccessToken({
      jar,
      sid: sessionState.sid,
      clientId: LIST_CLIENT_ID,
      deviceName: LIST_DEVICE_NAME,
      scopes: ['mail_mailbox_r'],
      xUiApp: LIST_X_UI_APP
    });
    const detailAccessToken = await fetchPassportAccessToken({
      jar,
      sid: sessionState.sid,
      clientId: DETAIL_CLIENT_ID,
      deviceName: DETAIL_DEVICE_NAME,
      scopes: ['mail_mailbox_r'],
      xUiApp: DETAIL_X_UI_APP
    });

    // Probe list endpoint to ensure session is still valid.
    await listInboxMessages({
      jar,
      sid: sessionState.sid,
      accessToken: listAccessToken,
      limit: 1
    });

    return {
      sid: sessionState.sid,
      inboxUrl,
      folderUrl: sessionState.folderUrl || inboxUrl,
      jar,
      listAccessToken,
      detailAccessToken
    };
  } catch (error) {
    if (error instanceof MailComError) {
      throw error;
    }
    throw new MailComError('SESSION_RESTORE_FAILED', '缓存 session 已失效。', 401, {
      cause: error?.message || String(error)
    });
  }
}

async function openWebmailerShell({ username, jar, entryUrl, silent = false }) {
  let currentUrl = entryUrl;
  let lastPage = null;

  for (let step = 0; step < 8; step += 1) {
    const page = await requestPage(currentUrl, {
      jar,
      stage: `webmailer-step-${step + 1}`
    });
    lastPage = page;

    const challengeError = classifyInteractiveChallenge(page, false);
    if (challengeError) {
      if (silent) {
        return null;
      }
      throw challengeError;
    }

    if (isWebmailerShell(page.text) || page.response.status === 200) {
      return page;
    }

    if (!isRedirectStatus(page.response.status)) {
      break;
    }

    const nextLocation = page.response.headers.get('location');
    if (!nextLocation) {
      break;
    }
    currentUrl = resolveUrl(nextLocation, page.finalUrl);
  }

  if (silent) {
    return lastPage;
  }

  const debugId = await writeDebugDump(username, 'webmailer-shell-failed', lastPage || {
    finalUrl: currentUrl,
    text: '',
    response: { status: 0, headers: new Headers() }
  });
  throw new MailComError('MAILBOX_LOAD_FAILED', 'mail.com webmailer 入口加载失败。', 502, {
    debugId
  });
}

async function fetchPassportAccessToken({
  jar,
  sid,
  clientId,
  deviceName,
  scopes,
  xUiApp
}) {
  const url = `${OAUTH_TOKEN_URL}?sid=${encodeURIComponent(sid)}`;
  const basic = Buffer.from(`${clientId}:${PASSPORT_PUBLIC_SECRET}`).toString('base64');
  const body = `grant_type=${encodeURIComponent('urn:mam:oauth:grant-type:spa')}&scope=${encodeURIComponent(
    scopes.join(' ')
  )}`;

  const response = await fetchWithJar(url, {
    method: 'POST',
    jar,
    body,
    accept: 'application/json',
    referer: 'https://webmailer.mail.com/',
    headers: {
      origin: 'https://webmailer.mail.com',
      authorization: `Basic ${basic}`,
      'content-type': 'application/x-www-form-urlencoded',
      'x-ui-app': xUiApp,
      'x-ui-device': deviceName
    },
    timeoutMs: 30000
  });

  const text = await response.text();
  if (!response.ok) {
    let detail = text.slice(0, 300);
    try {
      const parsed = JSON.parse(text);
      detail = parsed.error_description || parsed.error || detail;
    } catch (_error) {
      // keep raw text
    }
    throw new MailComError(
      'SESSION_RESTORE_FAILED',
      `mail.com OAuth 获取 access_token 失败：${detail}`,
      401,
      { status: response.status, clientId }
    );
  }

  let json = null;
  try {
    json = JSON.parse(text);
  } catch (_error) {
    throw new MailComError('MAILBOX_LOAD_FAILED', 'mail.com OAuth 返回了无法解析的 token。', 502);
  }

  if (!json?.access_token) {
    throw new MailComError('MAILBOX_LOAD_FAILED', 'mail.com OAuth 未返回 access_token。', 502);
  }

  return json.access_token;
}

async function listInboxMessages({ jar, sid, accessToken, limit }) {
  const amount = clampNumber(limit, { min: 1, max: MAX_LIMIT, defaultValue: DEFAULT_LIMIT });
  const url = new URL(MAIL_LIST_URL);
  url.searchParams.set('folderTypeOrId', 'INBOX');
  url.searchParams.set('offset', '0');
  url.searchParams.set('amount', String(amount));
  url.searchParams.set('orderBy', 'INTERNALDATE DESC');

  const response = await fetchWithJar(url.toString(), {
    method: 'POST',
    jar,
    body: 'null',
    accept: 'application/vnd.1and1.mms.unified-maillist-v1+json; charset=utf-8',
    referer: 'https://webmailer.mail.com/',
    headers: {
      origin: 'https://webmailer.mail.com',
      authorization: `Bearer ${accessToken}`,
      'content-type': 'application/vnd.1and1.mms.inboxadrequest-v1+json; charset=utf-8',
      'x-ui-app': LIST_X_UI_APP
    },
    timeoutMs: 30000
  });

  const text = await response.text();
  if (!response.ok) {
    throw new MailComError(
      response.status === 401 ? 'SESSION_RESTORE_FAILED' : 'MAILBOX_LOAD_FAILED',
      `mail.com 收件列表请求失败：HTTP ${response.status}`,
      response.status === 401 ? 401 : 502,
      { body: text.slice(0, 300), sid }
    );
  }

  let data = null;
  try {
    data = JSON.parse(text);
  } catch (_error) {
    throw new MailComError('MAILBOX_LOAD_FAILED', 'mail.com 收件列表返回了无法解析的 JSON。', 502);
  }

  return mapMailListElements(data?.mailListElements || [], amount);
}

function mapMailListElements(elements, limit) {
  const messages = [];
  for (const element of elements) {
    const raw = element?.rawData || element || {};
    const attribute = raw.attribute || {};
    const header = raw.mailHeader || raw.header || {};
    const id = String(attribute.mailIdentifier || raw.mailIdentifier || element?.id || '').trim();
    if (!id) {
      continue;
    }

    const subject = normalizeOptionalText(header.subject) || '(No Subject)';
    const from = normalizeOptionalText(header.from) || '';
    const dateMs = Number(header.date || attribute.internalDate || 0);
    const date = Number.isFinite(dateMs) && dateMs > 0 ? new Date(dateMs).toISOString() : '';
    const unread = attribute.read === false || attribute.new === true;
    const hasAttachments =
      Boolean(attribute.hasDownloadableAttachments) ||
      (Array.isArray(raw.attachments?.attachment) && raw.attachments.attachment.length > 0);

    messages.push({
      id,
      folderId: String(attribute.folderIdentifier || attribute.folderType || 'INBOX'),
      subject,
      from,
      date,
      snippet: subject,
      unread,
      hasAttachments
    });

    if (messages.length >= limit) {
      break;
    }
  }
  return messages;
}

async function loadMailBody({ username, jar, sid, accessToken, mailId }) {
  const url = `${MAIL_BODY_URL}/${encodeURIComponent(mailId)}/Body?absoluteURI=false`;
  const response = await fetchWithJar(url, {
    jar,
    accept: 'text/html, application/json, */*',
    referer: 'https://webmailer.mail.com/',
    headers: {
      origin: 'https://webmailer.mail.com',
      authorization: `Bearer ${accessToken}`,
      'x-ui-app': DETAIL_X_UI_APP
    },
    timeoutMs: 30000
  });
  const text = await response.text();

  if (!response.ok) {
    // Fallback to mailbody-ui plain body endpoint.
    const fallback = await fetchWithJar(
      `https://mailcom.mailbody-ui.de/Mailbox/Mail/${encodeURIComponent(mailId)}/Body`,
      {
        jar,
        accept: 'text/plain, text/html, application/json, */*',
        referer: 'https://webmailer.mail.com/',
        headers: {
          origin: 'https://webmailer.mail.com',
          authorization: `Bearer ${accessToken}`,
          'x-ui-app': DETAIL_X_UI_APP
        },
        timeoutMs: 30000
      }
    );
    const fallbackText = await fallback.text();
    if (fallback.ok && fallbackText) {
      if (/<html|<body/i.test(fallbackText)) {
        return fallbackText;
      }
      return `<html><body><pre>${escapeHtml(fallbackText)}</pre></body></html>`;
    }

    const debugId = await writeDebugDump(username, 'preview-mailbody-failed', {
      finalUrl: url,
      text,
      response
    });
    throw new MailComError('MAILBOX_LOAD_FAILED', 'mail.com 邮件正文加载失败。', 502, {
      debugId,
      mailId,
      sid
    });
  }

  if (!text) {
    throw new MailComError('MAILBOX_LOAD_FAILED', 'mail.com 邮件正文返回内容为空。', 502, {
      mailId
    });
  }

  if (/<html|<body/i.test(text)) {
    return text;
  }

  // Some endpoints return plain text.
  return `<html><body><pre>${escapeHtml(text)}</pre></body></html>`;
}

function sanitizeMailHtml(html) {
  let output = String(html || '');
  output = output.replace(/<script\b[^>]*>[\s\S]*?<\/script>/gi, '');
  output = output.replace(/<iframe\b[^>]*>[\s\S]*?<\/iframe>/gi, '');
  output = output.replace(/<meta\b[^>]*http-equiv\s*=\s*["']?refresh["']?[^>]*>/gi, '');
  output = output.replace(/\son[a-z]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/gi, '');
  output = output.replace(/\s(src|href)\s*=\s*(['"]?)javascript:[^'" >]*\2/gi, '');
  output = output.replace(/<base\b[^>]*>/gi, '');
  output = output.replace(
    /<link\b[^>]*rel\s*=\s*['"]?(preload|modulepreload|prefetch|preconnect|dns-prefetch)['"]?[^>]*>/gi,
    ''
  );
  return output;
}

function escapeHtml(value) {
  return String(value || '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

async function requestPage(url, options = {}) {
  const response = await fetchWithJar(url, options);
  const text = await response.text();
  return {
    response,
    text,
    finalUrl: url
  };
}

async function requestJson(url, options = {}) {
  const response = await fetchWithJar(url, {
    ...options,
    accept: 'application/json, text/plain, */*'
  });

  if (!options.tolerateHttpErrors && !response.ok) {
    throw new MailComError(
      'MAILBOX_LOAD_FAILED',
      `mail.com JSON 请求失败：HTTP ${response.status}`,
      502
    );
  }

  let data = null;
  try {
    data = await response.json();
  } catch (_error) {
    data = null;
  }

  return {
    response,
    data,
    finalUrl: url
  };
}

async function fetchWithJar(url, options = {}) {
  const headers = new Headers({
    'accept-language': 'en-US,en;q=0.9',
    accept:
      options.accept ||
      'text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8',
    'cache-control': 'no-cache',
    pragma: 'no-cache',
    'user-agent': USER_AGENT
  });

  if (options.referer) {
    headers.set('referer', options.referer);
  }

  if (options.body instanceof URLSearchParams) {
    headers.set('content-type', 'application/x-www-form-urlencoded;charset=UTF-8');
  } else if (typeof options.body === 'string' && !headers.has('content-type')) {
    // leave to explicit headers if provided
  }

  if (options.headers) {
    for (const [key, value] of Object.entries(options.headers)) {
      if (value !== undefined && value !== null) {
        headers.set(key, value);
      }
    }
  }

  if (options.jar && !options.jar.isEmpty()) {
    headers.set('cookie', options.jar.headerValue());
  }

  const response = await fetch(url, {
    method: options.method || 'GET',
    headers,
    body: options.body,
    redirect: 'manual',
    signal: AbortSignal.timeout(options.timeoutMs || 20000)
  }).catch((error) => {
    if (error?.name === 'TimeoutError' || error?.name === 'AbortError') {
      throw new MailComError('UPSTREAM_TIMEOUT', 'mail.com 响应超时，请稍后重试。', 504);
    }
    throw new MailComError('UPSTREAM_NETWORK_ERROR', `mail.com 网络异常：${error.message}`, 502);
  });

  if (options.jar) {
    options.jar.ingest(response.headers);
  }

  return response;
}

function extractLoginForm(html) {
  const forms = parseForms(html);
  return (
    forms.find(
      (form) =>
        /login\.mail\.com\/login/i.test(form.action) &&
        form.inputs.some((input) => input.name === 'username') &&
        form.inputs.some((input) => input.name === 'password')
    ) || null
  );
}

function parseForms(html) {
  const forms = [];
  for (const match of html.matchAll(/<form\b[\s\S]*?<\/form>/gi)) {
    const raw = match[0];
    const openTagMatch = raw.match(/<form\b[^>]*>/i);
    if (!openTagMatch) {
      continue;
    }

    const openTag = openTagMatch[0];
    const innerHtml = raw.slice(openTag.length, raw.length - '</form>'.length);
    const form = {
      action: extractAttribute(openTag, 'action') || '',
      method: (extractAttribute(openTag, 'method') || 'POST').toUpperCase(),
      inputs: []
    };

    for (const inputMatch of innerHtml.matchAll(/<(input|button)\b[^>]*>/gi)) {
      const tag = inputMatch[0];
      const tagName = inputMatch[1].toLowerCase();
      form.inputs.push({
        tagName,
        name: extractAttribute(tag, 'name'),
        type: (extractAttribute(tag, 'type') || (tagName === 'button' ? 'button' : 'text')).toLowerCase(),
        value: extractAttribute(tag, 'value') || '',
        id: extractAttribute(tag, 'id') || ''
      });
    }

    forms.push(form);
  }

  return forms;
}

function buildFormParams(form, overrides) {
  const params = new URLSearchParams();
  const consumed = new Set();

  for (const input of form.inputs) {
    if (!input.name || input.type === 'submit' || input.type === 'button') {
      continue;
    }

    if (Object.prototype.hasOwnProperty.call(overrides, input.name)) {
      const overrideValue = overrides[input.name];
      if (overrideValue !== null && overrideValue !== undefined) {
        params.append(input.name, String(overrideValue));
        consumed.add(input.name);
      }
      continue;
    }

    if (input.value !== undefined && input.value !== null) {
      params.append(input.name, input.value);
    }
  }

  for (const [key, value] of Object.entries(overrides)) {
    if (!consumed.has(key) && value !== null && value !== undefined) {
      params.append(key, String(value));
    }
  }

  return params;
}

async function maybeHandleOtpChallenge({ username, page, jar, otpCode }) {
  const challengeType = detectChallengeType(page);
  if (challengeType !== 'mfa') {
    return null;
  }

  if (!otpCode) {
    throw new MailComError('MFA_REQUIRED', '检测到 mail.com 二次验证，请提供 otpCode。', 401);
  }

  const forms = parseForms(page.text);
  const otpForm = forms.find((form) =>
    form.inputs.some((input) =>
      /(otp|code|token|verification|authenticator|security)/i.test(input.name || input.id)
    )
  );

  if (!otpForm) {
    const debugId = await writeDebugDump(username, 'otp-form-missing', page);
    throw new MailComError(
      'INTERACTIVE_LOGIN_REQUIRED',
      '检测到 2FA，但当前页面无法自动解析 otp 提交表单。',
      409,
      { debugId }
    );
  }

  const otpField =
    otpForm.inputs.find((input) =>
      /(otp|code|token|verification|authenticator|security)/i.test(input.name || input.id)
    ) || null;

  if (!otpField?.name) {
    const debugId = await writeDebugDump(username, 'otp-field-missing', page);
    throw new MailComError(
      'INTERACTIVE_LOGIN_REQUIRED',
      '检测到 2FA，但当前页面缺少可提交的 otp 字段。',
      409,
      { debugId }
    );
  }

  if (otpForm.method === 'GET') {
    const url = new URL(resolveUrl(otpForm.action || page.finalUrl, page.finalUrl));
    url.search = buildFormParams(otpForm, {
      [otpField.name]: otpCode
    }).toString();
    return {
      page: await requestPage(url.toString(), {
        jar,
        referer: page.finalUrl,
        stage: 'otp-submit-get'
      }),
      usedOtpCode: true
    };
  }

  const otpPage = await requestPage(resolveUrl(otpForm.action || page.finalUrl, page.finalUrl), {
    method: 'POST',
    body: buildFormParams(otpForm, {
      [otpField.name]: otpCode
    }),
    jar,
    referer: page.finalUrl,
    stage: 'otp-submit'
  });

  const challengeError = classifyInteractiveChallenge(otpPage, true);
  if (challengeError && challengeError.code !== 'MFA_REQUIRED') {
    throw challengeError;
  }

  return {
    page: otpPage,
    usedOtpCode: true
  };
}

function evaluateLoginResponse(page) {
  const location = page.response.headers.get('location');

  if (location && /[?&]ls=(wd|te)\b/i.test(location)) {
    return {
      error: new MailComError('LOGIN_REQUIRED', '账号或密码错误，mail.com 登录失败。', 401)
    };
  }

  if (location) {
    return {
      redirectUrl: resolveUrl(location, page.finalUrl),
      error: null
    };
  }

  if (detectWrongCredentialState(page)) {
    return {
      error: new MailComError('LOGIN_REQUIRED', '账号或密码错误，mail.com 登录失败。', 401)
    };
  }

  const challengeError = classifyInteractiveChallenge(page, false);
  if (challengeError) {
    return {
      error: challengeError
    };
  }

  return {
    redirectUrl: null,
    error: null
  };
}

function classifyInteractiveChallenge(page, otpProvided) {
  const challengeType = detectChallengeType(page);
  if (!challengeType) {
    return null;
  }

  if (challengeType === 'mfa') {
    if (!otpProvided) {
      return new MailComError('MFA_REQUIRED', '检测到 mail.com 二次验证，请提供 otpCode。', 401);
    }

    return new MailComError(
      'INTERACTIVE_LOGIN_REQUIRED',
      'mail.com 需要进一步交互式 2FA 验证，当前流程无法自动完成。',
      409
    );
  }

  if (challengeType === 'captcha') {
    return new MailComError('CAPTCHA_REQUIRED', 'mail.com 触发了验证码或人机校验。', 409);
  }

  return new MailComError(
    'INTERACTIVE_LOGIN_REQUIRED',
    'mail.com 触发了恢复、手机验证或其他交互式登录流程。',
    409
  );
}

function detectChallengeType(page) {
  const haystack = `${page.finalUrl}\n${page.text}`.toLowerCase();

  if (
    /captcha|recaptcha|hcaptcha|i am not a robot|robot check|prove you('?| a)re human|human verification/i.test(
      haystack
    )
  ) {
    return 'captcha';
  }

  if (
    /two[- ]factor|2fa|otp|one[- ]time|authenticator|verification code|security code|mfa/i.test(
      haystack
    )
  ) {
    return 'mfa';
  }

  if (/recover|phone verification|mobile verification|identity verification/i.test(haystack)) {
    return 'interactive';
  }

  return null;
}

function detectWrongCredentialState(page) {
  const haystack = `${page.finalUrl}\n${page.text}`.toLowerCase();
  return (
    /wrong password|wrong username|incorrect password|incorrect username|invalid login|login failed/i.test(
      haystack
    )
  );
}

function extractRedirectUrl(html) {
  const match = html.match(/"redirectUrl"\s*:\s*"([^"]+)"/i);
  if (!match) {
    return null;
  }

  try {
    return JSON.parse(`"${match[1]}"`);
  } catch (_error) {
    return decodeHtml(match[1].replace(/\\\//g, '/'));
  }
}

function isWebmailerShell(html) {
  return (
    /webmailer-mail-list/i.test(html) ||
    /mailcom - live/i.test(html) ||
    /webmailer-confix\.mail\.com/i.test(html)
  );
}

function normalizeUsername(value) {
  const username = normalizeOptionalText(value);
  if (!username) {
    throw new MailComError('LOGIN_REQUIRED', 'username 不能为空。', 400);
  }
  if (!/@mail\.com$/i.test(username)) {
    throw new MailComError('LOGIN_REQUIRED', '当前仅支持 @mail.com 账号。', 400);
  }
  return username;
}

function normalizeRequiredText(value, message, code = 'LOGIN_REQUIRED') {
  const text = normalizeOptionalText(value);
  if (!text) {
    throw new MailComError(code, message, 400);
  }
  return text;
}

function normalizeOptionalText(value) {
  if (value === null || value === undefined) {
    return null;
  }
  const text = String(value).trim();
  return text ? text : null;
}

function resolveUrl(target, baseUrl) {
  return new URL(target, baseUrl).toString();
}

function extractQueryParam(urlString, key) {
  try {
    return new URL(urlString).searchParams.get(key);
  } catch (_error) {
    return null;
  }
}

function isRedirectStatus(status) {
  return [301, 302, 303, 307, 308].includes(status);
}

function extractAttribute(tag, attributeName) {
  if (!tag) {
    return '';
  }
  const pattern = new RegExp(
    `\\b${escapeRegExp(attributeName)}\\s*=\\s*(?:"([^"]*)"|'([^']*)'|([^\\s>]+))`,
    'i'
  );
  const match = tag.match(pattern);
  return decodeHtml(match?.[1] || match?.[2] || match?.[3] || '');
}

function stripTags(value) {
  return decodeHtml(String(value || '').replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim());
}

function decodeHtml(value) {
  const source = String(value || '');
  const named = {
    '&amp;': '&',
    '&lt;': '<',
    '&gt;': '>',
    '&quot;': '"',
    '&#39;': "'",
    '&nbsp;': ' '
  };

  return source
    .replace(/&(amp|lt|gt|quot|nbsp);/gi, (entity) => named[entity.toLowerCase()] || entity)
    .replace(/&#39;/gi, "'")
    .replace(/&#(\d+);/g, (_, code) => String.fromCharCode(Number.parseInt(code, 10)))
    .replace(/&#x([a-f0-9]+);/gi, (_, code) => String.fromCharCode(Number.parseInt(code, 16)));
}

function escapeRegExp(value) {
  return String(value).replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

async function ensureRuntimeDirs() {
  await fs.mkdir(RUNTIME_ROOT, { recursive: true });
  await fs.mkdir(SESSIONS_DIR, { recursive: true });
  await fs.mkdir(DEBUG_DIR, { recursive: true });
}

async function readAccountStore() {
  try {
    const content = await fs.readFile(ACCOUNTS_FILE, 'utf8');
    const parsed = JSON.parse(content);
    return parsed && typeof parsed === 'object' ? parsed : {};
  } catch (error) {
    if (error && error.code === 'ENOENT') {
      return {};
    }
    throw error;
  }
}

async function upsertAccountPassword(username, password, existingStore) {
  const store = existingStore || (await readAccountStore());
  store[username.toLowerCase()] = {
    username,
    password,
    updatedAt: new Date().toISOString()
  };
  await writeJsonAtomic(ACCOUNTS_FILE, store);
  return store;
}

async function readSessionState(username) {
  const filePath = getSessionFilePath(username);
  try {
    return JSON.parse(await fs.readFile(filePath, 'utf8'));
  } catch (error) {
    if (error && error.code === 'ENOENT') {
      return null;
    }
    throw new MailComError('SESSION_RESTORE_FAILED', '缓存 session 文件读取失败。', 401);
  }
}

async function writeSessionState(username, sessionState) {
  await writeJsonAtomic(getSessionFilePath(username), sessionState);
}

async function deleteSessionState(username) {
  try {
    await fs.unlink(getSessionFilePath(username));
  } catch (error) {
    if (error && error.code !== 'ENOENT') {
      throw error;
    }
  }
}

function getSessionFilePath(username) {
  return path.join(SESSIONS_DIR, `${createSafeAccountId(username)}.json`);
}

function createSafeAccountId(username) {
  const normalized = username.toLowerCase();
  const prefix =
    normalized.replace(/[^a-z0-9]+/gi, '_').replace(/^_+|_+$/g, '').slice(0, 32) || 'mailcom';
  const digest = crypto.createHash('sha256').update(normalized).digest('hex').slice(0, 12);
  return `${prefix}-${digest}`;
}

function isSessionStateExpired(sessionState) {
  const expiresAt = resolveSessionExpiryTimestamp(sessionState);
  return !Number.isFinite(expiresAt) || Date.now() >= expiresAt;
}

function resolveSessionExpiryTimestamp(sessionState) {
  if (sessionState?.expiresAt) {
    const expiresAt = Date.parse(sessionState.expiresAt);
    if (Number.isFinite(expiresAt)) {
      return expiresAt;
    }
  }

  if (sessionState?.savedAt) {
    const savedAt = Date.parse(sessionState.savedAt);
    if (Number.isFinite(savedAt)) {
      return savedAt + SESSION_CACHE_TTL_MS;
    }
  }

  return Number.NaN;
}

async function writeJsonAtomic(targetPath, data) {
  const tempPath = `${targetPath}.${process.pid}.${Date.now()}.tmp`;
  await fs.mkdir(path.dirname(targetPath), { recursive: true });
  await fs.writeFile(tempPath, JSON.stringify(data, null, 2), 'utf8');
  await fs.rename(tempPath, targetPath);
}

async function writeDebugDump(username, stage, page) {
  try {
    const safeId = createSafeAccountId(username);
    const timestamp = new Date().toISOString().replace(/[:.]/g, '-');
    const prefix = path.join(DEBUG_DIR, `${timestamp}-${safeId}-${stage}`);
    const titleMatch = page.text ? page.text.match(/<title>([\s\S]*?)<\/title>/i) : null;
    const metadata = {
      stage,
      username,
      url: page.finalUrl || '',
      status: page.response?.status || 0,
      location: page.response?.headers?.get ? page.response.headers.get('location') : null,
      title: titleMatch ? stripTags(titleMatch[1]) : '',
      capturedAt: new Date().toISOString()
    };

    await fs.writeFile(`${prefix}.json`, JSON.stringify(metadata, null, 2), 'utf8');
    await fs.writeFile(`${prefix}.html`, page.text || '', 'utf8');
    return path.basename(prefix);
  } catch (_error) {
    return null;
  }
}

async function withAccountLock(username, task) {
  const key = username.toLowerCase();
  const previous = accountLocks.get(key) || Promise.resolve();
  let release;
  const gate = new Promise((resolve) => {
    release = resolve;
  });
  const queued = previous.then(() => gate, () => gate);

  accountLocks.set(key, queued);
  await previous.catch(() => {});

  try {
    return await task();
  } finally {
    release();
    if (accountLocks.get(key) === queued) {
      accountLocks.delete(key);
    }
  }
}

module.exports = {
  MailComError,
  fetchMailViaMailCom,
  previewMailViaMailCom,
  sanitizeMailHtml
};

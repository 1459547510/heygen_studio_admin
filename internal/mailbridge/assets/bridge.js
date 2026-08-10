'use strict';

const http = require('node:http');
const { fetchMailViaMailCom, previewMailViaMailCom, MailComError } = require('./src/mailcom/client');

const host = process.env.MAILCOM_BRIDGE_HOST || '127.0.0.1';
const port = Number.parseInt(process.env.MAILCOM_BRIDGE_PORT || '19150', 10);

function sendJson(response, status, payload) {
  const body = JSON.stringify(payload);
  response.writeHead(status, {
    'content-type': 'application/json; charset=utf-8',
    'cache-control': 'no-store',
    'content-length': Buffer.byteLength(body)
  });
  response.end(body);
}

function readJson(request) {
  return new Promise((resolve, reject) => {
    let body = '';
    request.setEncoding('utf8');
    request.on('data', (chunk) => {
      body += chunk;
      if (body.length > 1_048_576) {
        reject(new Error('request body too large'));
        request.destroy();
      }
    });
    request.on('end', () => {
      try {
        resolve(body ? JSON.parse(body) : {});
      } catch (_error) {
        reject(new Error('invalid JSON'));
      }
    });
    request.on('error', reject);
  });
}

function normalizeInput(body) {
  return {
    username: typeof body.username === 'string' ? body.username.trim() : '',
    password: typeof body.password === 'string' && body.password.length ? body.password : undefined,
    otpCode: typeof body.otpCode === 'string' && body.otpCode.trim() ? body.otpCode.trim() : undefined,
    limit: body.limit
  };
}

async function handle(request, response) {
  if (request.method === 'GET' && request.url === '/health') {
    sendJson(response, 200, { ok: true, service: 'heygenstudio-mailbridge', provider: 'mail.com' });
    return;
  }

  if (request.method !== 'POST' || !['/fetch', '/preview'].includes(request.url)) {
    sendJson(response, 404, { ok: false, error: { code: 'NOT_FOUND', message: 'not found' } });
    return;
  }

  try {
    const body = await readJson(request);
    const result = request.url === '/fetch'
      ? await fetchMailViaMailCom(normalizeInput(body))
      : await previewMailViaMailCom({
          ...normalizeInput(body),
          mailId: typeof body.mailId === 'string' ? body.mailId.trim() : '',
          folderId: typeof body.folderId === 'string' ? body.folderId.trim() : 'INBOX'
        });
    sendJson(response, 200, { ok: true, ...result });
  } catch (error) {
    const status = Number.isInteger(error?.statusCode) ? error.statusCode : 500;
    sendJson(response, status, {
      ok: false,
      error: {
        code: error?.code || (error instanceof MailComError ? 'MAILBOX_ERROR' : 'BRIDGE_ERROR'),
        message: error?.message || String(error)
      }
    });
  }
}

const server = http.createServer((request, response) => {
  handle(request, response).catch((error) => {
    sendJson(response, 500, { ok: false, error: { code: 'BRIDGE_ERROR', message: error?.message || String(error) } });
  });
});

server.listen(port, host, () => {
  process.stdout.write(`heygenstudio-mailbridge listening on http://${host}:${port}\n`);
});

process.on('SIGTERM', () => server.close(() => process.exit(0)));
process.on('SIGINT', () => server.close(() => process.exit(0)));

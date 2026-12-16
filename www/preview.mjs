// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createServer } from 'node:http';
import { readFile } from 'node:fs/promises';
import { extname, join, normalize } from 'node:path';
const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.svg': 'image/svg+xml' };
createServer(async (req, res) => {
  let p = normalize(decodeURIComponent(new URL(req.url, 'http://x').pathname)).replace(/^(\.\.[/\\])+/, '');
  if (p.endsWith('/')) p += 'index.html';
  try { res.setHeader('content-type', types[extname(p)] ?? 'application/octet-stream'); res.end(await readFile(join('dist', p))); }
  catch { res.statusCode = 404; res.end('not found'); }
}).listen(4173, '127.0.0.1', () => console.log('http://127.0.0.1:4173/'));

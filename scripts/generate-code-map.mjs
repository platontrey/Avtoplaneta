#!/usr/bin/env node
/**
 * Автогенератор карты паттернов и маршрутов Avtoplaneta -> docs/CODE_MAP.md.
 * Сканирует реальный исходный код backend/, frontend/src/ и docker-compose.yml.
 * Использование:
 *   node scripts/generate-code-map.mjs          # обновить docs/CODE_MAP.md
 *   node scripts/generate-code-map.mjs --check  # проверить актуальность (exit 1 при расхождении)
 */

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const projectRoot = path.resolve(__dirname, '..');
const checkOnly = process.argv.includes('--check');

const backendDir = path.join(projectRoot, 'backend');
const composePath = path.join(projectRoot, 'docker-compose.yml');
const outputPath = path.join(projectRoot, 'docs', 'CODE_MAP.md');

// Внутри изолированного Docker-контейнера (frontend/Dockerfile) корня репозитория нет.
if (!fs.existsSync(backendDir) || !fs.existsSync(composePath)) {
  console.log('[generate-code-map] Repo root not accessible (container environment), skipping.');
  process.exit(0);
}

function toRel(absPath) {
  return path.relative(projectRoot, absPath).split(path.sep).join('/');
}

function walkFiles(dir, predicate, out = []) {
  if (!fs.existsSync(dir)) return out;
  const entries = fs.readdirSync(dir, { withFileTypes: true });
  entries.sort((a, b) => a.name.localeCompare(b.name));
  for (const entry of entries) {
    if (
      entry.name === '.git' ||
      entry.name === 'node_modules' ||
      entry.name === 'dist' ||
      entry.name === 'testdata' ||
      entry.name === 'gen' ||
      entry.name === 'bin'
    ) {
      continue;
    }
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      walkFiles(full, predicate, out);
    } else if (entry.isFile() && predicate(full, entry.name)) {
      out.push(full);
    }
  }
  return out;
}

function readText(filePath) {
  return fs.readFileSync(filePath, 'utf8');
}

function escapeCell(str) {
  return String(str).replace(/\|/g, '\\|').replace(/\r?\n/g, ' ').trim();
}

function formatFileList(relPaths, limit = 8) {
  if (relPaths.length === 0) return '—';
  const sorted = [...new Set(relPaths)].sort();
  if (sorted.length <= limit) {
    return sorted.map((p) => `\`${p}\``).join('<br>');
  }
  // Группировка по модулю (backend/<service>/... или frontend/src/<area>/...)
  const groups = new Map();
  for (const rel of sorted) {
    const parts = rel.split('/');
    let key = parts[0];
    if (parts[0] === 'backend' && parts.length >= 2) {
      key = `backend/${parts[1]}`;
    } else if (parts[0] === 'frontend' && parts.length >= 3) {
      key = `frontend/${parts[1]}/${parts[2]}`;
    }
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(rel);
  }
  const lines = [];
  for (const [group, files] of [...groups.entries()].sort((a, b) => a[0].localeCompare(b[0]))) {
    if (files.length <= 2) {
      lines.push(files.map((f) => `\`${f}\``).join(', '));
    } else {
      const sample = files.slice(0, 2).map((f) => `\`${f}\``).join(', ');
      lines.push(`**${group}** (${files.length} файл.: ${sample}, …)`);
    }
  }
  return lines.join('<br>');
}

// 1. Сканирование Go файлов (без тестов)
const goDirs = fs
  .readdirSync(backendDir, { withFileTypes: true })
  .filter(
    (d) =>
      d.isDirectory() &&
      (d.name.endsWith('-service') || d.name === 'tools' || d.name === 'template-service')
  )
  .map((d) => path.join(backendDir, d.name))
  .sort();

const goProdFiles = [];
for (const dir of goDirs) {
  walkFiles(dir, (_full, name) => name.endsWith('.go') && !name.endsWith('_test.go'), goProdFiles);
}

const goContents = new Map();
for (const f of goProdFiles) {
  goContents.set(toRel(f), readText(f));
}

// Список всех пакетов в backend/pkg/*
const pkgDir = path.join(backendDir, 'pkg');
const pkgNames = fs
  .readdirSync(pkgDir, { withFileTypes: true })
  .filter((d) => d.isDirectory())
  .map((d) => d.name)
  .sort();

const pkgRows = pkgNames.map((pkg) => {
  const importNeedle = `"avtoplaneta/pkg/${pkg}"`;
  const matched = [];
  for (const [rel, content] of goContents.entries()) {
    if (content.includes(importNeedle)) {
      matched.push(rel);
    }
  }
  return `| \`pkg/${pkg}\` | ${formatFileList(matched, 6)} |`;
});

// Ключевые Go / SQL паттерны
const sqlQueryFiles = [];
const sqlSchemaFiles = [];
const sqlMigrationFiles = [];
for (const dir of goDirs) {
  walkFiles(
    dir,
    (full, name) => name.endsWith('.sql') && full.includes(`${path.sep}db${path.sep}queries${path.sep}`),
    sqlQueryFiles
  );
  walkFiles(
    dir,
    (full, name) => name.endsWith('.sql') && full.includes(`${path.sep}db${path.sep}schema${path.sep}`),
    sqlSchemaFiles
  );
  walkFiles(
    dir,
    (full, name) =>
      name.endsWith('.up.sql') && full.includes(`${path.sep}db${path.sep}migrations${path.sep}`),
    sqlMigrationFiles
  );
}
const sqlDdlFiles = sqlSchemaFiles.length > 0 ? sqlSchemaFiles : sqlMigrationFiles;

function findGoByContent(regex) {
  const matched = [];
  for (const [rel, content] of goContents.entries()) {
    if (regex.test(content)) matched.push(rel);
  }
  return matched;
}

function findSqlByContent(files, regex) {
  const matched = [];
  for (const f of files) {
    if (regex.test(readText(f))) matched.push(toRel(f));
  }
  return matched;
}

const backendPatternRows = [
  [
    '**Transactional Outbox + `LISTEN/NOTIFY`**',
    'Публикация событий в одной `pgx.Tx` и lease-диспетчер без удержания БД-блокировки поверх I/O',
    [
      ...findGoByContent(/"avtoplaneta\/pkg\/outbox"/),
      ...sqlQueryFiles.filter((f) => path.basename(f) === 'outbox.sql').map(toRel),
    ],
  ],
  [
    '**Redis Streams (`XAutoClaim` + DLQ)**',
    'At-Least-Once доставка, восстановление PEL и Dead-Letter Queue',
    findGoByContent(/"avtoplaneta\/pkg\/redisstream"/),
  ],
  [
    '**Keyset / Cursor Pagination**',
    'Курсорная пагинация `(created_at, id)` вместо `OFFSET`',
    findGoByContent(/"avtoplaneta\/pkg\/cursor"/),
  ],
  [
    '**HTTP ETag / `304 Not Modified`**',
    'Условное кэширование витрины и статистики',
    findGoByContent(/"avtoplaneta\/pkg\/httpcache"/),
  ],
  [
    '**CQRS (Elasticsearch + PG Fallback)**',
    'Поисковый индекс ES + fallback в PostgreSQL строго при `err != nil`',
    goProdFiles.map(toRel).filter((rel) => /\/internal\/search\//.test(rel)),
  ],
  [
    '**Статический SQL (`sqlc`)**',
    'Типобезопасные запросы по субдоменам (`90%` операций)',
    sqlQueryFiles.map(toRel),
  ],
  [
    '**Динамический SQL (`squirrel` + whitelist)**',
    'Фильтры каталога/заказов и типизированные `PATCH`-апдейты (`10%` операций)',
    findGoByContent(/github\.com\/Masterminds\/squirrel/),
  ],
  [
    '**Пакетная вставка (`pgx.Batch`)**',
    'Массовые вставки/обновления без `INSERT` в цикле',
    findGoByContent(/pgx\.Batch|SendBatch/),
  ],
  [
    '**Конкурентность (`errgroup`)**',
    'Управляемые горутины с отменой по `ctx` и graceful shutdown',
    findGoByContent(/golang\.org\/x\/sync\/errgroup/),
  ],
  [
    '**Protobuf контракты (`ToProto`)**',
    'Явная конвертация доменных сущностей в gRPC Protobuf',
    findGoByContent(/\bToProto\(/),
  ],
  [
    '**Идемпотентность склада и выручки**',
    'Дедупликация по `operation_id` (`part_stock_operations`) и `order_id` (`processed_order_earnings`)',
    [
      ...findSqlByContent(sqlDdlFiles, /part_stock_operations|processed_order_earnings/),
      ...findSqlByContent(sqlQueryFiles, /part_stock_operations|processed_order_earnings/),
    ],
  ],
  [
    '**HOT Updates (`fillfactor = 85`)**',
    'Резерв страницы PostgreSQL для уменьшения Index Bloat',
    findSqlByContent(sqlDdlFiles, /fillfactor\s*=/i),
  ],
  [
    '**Триграммы (`gin_trgm_ops`) и BRIN**',
    'Индексация `ILIKE` поиска и временных рядов логов',
    findSqlByContent(sqlDdlFiles, /gin_trgm_ops|USING\s+BRIN/i),
  ],
];

// 2. Сканирование Frontend файлов
const feSrcDir = path.join(projectRoot, 'frontend', 'src');
const feFiles = [];
walkFiles(
  feSrcDir,
  (full, name) => {
    const rel = toRel(full);
    if (rel.startsWith('frontend/src/docs/') || rel.startsWith('frontend/src/data/')) return false;
    if (/\.(test|spec)\.(ts|tsx)$/.test(name)) return false;
    return /\.(ts|tsx)$/.test(name);
  },
  feFiles
);

const feContents = new Map();
for (const f of feFiles) {
  feContents.set(toRel(f), readText(f));
}

function findFeByContent(regex) {
  const matched = [];
  for (const [rel, content] of feContents.entries()) {
    if (regex.test(content)) matched.push(rel);
  }
  return matched;
}

const frontendPatternRows = [
  [
    '**Защита от HTML-fallback (`safeFetchJson`)**',
    'Проверка `Content-Type` и JSON ошибок вместо парсинга `index.html`',
    findFeByContent(/\bsafeFetchJson\b/),
  ],
  [
    '**CSRF-защита (`getAuthHeaders` / `ensureCsrfToken`)**',
    'Подстановка `X-CSRF-Token` для мутирующих запросов',
    findFeByContent(/from ['"][^'"]*csrf['"]|\bgetAuthHeaders\b|\bensureCsrfToken\b/),
  ],
  [
    '**Серверное состояние (TanStack Query)**',
    '`useQuery` / `useMutation` / `invalidateQueries`',
    findFeByContent(/@tanstack\/react-query/),
  ],
  [
    '**Валидация форм и схем (`Zod`)**',
    'Декларативные схемы и проверка ввода на клиенте',
    findFeByContent(/from [\x27"]zod[\x27"]/),
  ],
  [
    '**Infinite Scroll (`IntersectionObserver`)**',
    'Постепенная подгрузка каталога по мере прокрутки',
    findFeByContent(/\bIntersectionObserver\b/),
  ],
  [
    '**Real-time / Polling (`WebSocket` / `setInterval`)**',
    'Обновление чатов и сообщений',
    findFeByContent(/\bnew WebSocket\b|\/api\/messaging\/ws|\bsetInterval\(|\brefetchInterval\b/),
  ],
];

// 3. Парсинг маршрутов Traefik из docker-compose.yml
function parseTraefikRoutes(composeText) {
  const lines = composeText.split(/\r?\n/);
  let inServices = false;
  let currentService = null;
  const routers = new Map(); // routerKey -> { service, name, rule, priority, entrypoints, middlewares, targetService }

  for (const line of lines) {
    if (/^services:\s*$/.test(line)) {
      inServices = true;
      continue;
    }
    if (inServices && /^[a-zA-Z0-9_-]+:\s*$/.test(line)) {
      inServices = false;
      currentService = null;
      continue;
    }
    if (!inServices) continue;

    const svcMatch = line.match(/^  ([a-zA-Z0-9_-]+):\s*$/);
    if (svcMatch) {
      currentService = svcMatch[1];
      continue;
    }
    if (!currentService) continue;

    const labelMatch = line.match(
      /^\s*-\s*["']?traefik\.http\.routers\.([a-zA-Z0-9_-]+)\.([a-zA-Z0-9_.]+)=(.*?)["']?\s*$/
    );
    if (!labelMatch) continue;

    const [, routerName, prop, rawVal] = labelMatch;
    // Убираем возможные внешние кавычки в конце, если строка была вида - "traefik...=..."
    const val = rawVal.replace(/["']$/, '');
    const key = `${currentService}:${routerName}`;
    if (!routers.has(key)) {
      routers.set(key, {
        composeService: currentService,
        routerName,
        rule: '',
        priority: 'auto',
        entrypoints: 'default',
        middlewares: '—',
        targetService: currentService,
      });
    }
    const r = routers.get(key);
    if (prop === 'rule') r.rule = val;
    else if (prop === 'priority') r.priority = val;
    else if (prop === 'entrypoints') r.entrypoints = val;
    else if (prop === 'middlewares') r.middlewares = val;
    else if (prop === 'service') r.targetService = val;
  }

  return [...routers.values()].sort((a, b) => {
    const s = a.composeService.localeCompare(b.composeService);
    return s !== 0 ? s : a.routerName.localeCompare(b.routerName);
  });
}

const traefikRoutes = parseTraefikRoutes(readText(composePath));

// Сборка итогового Markdown
const outLines = [
  '<!-- AUTO-GENERATED by scripts/generate-code-map.mjs. Do not edit manually. Run: cd frontend && npm run sync:docs -->',
  '',
  '# Карта паттернов и маршрутов в коде (`docs/CODE_MAP.md`)',
  '',
  '> Этот документ **генерируется автоматически** из реального кода (`backend/`, `frontend/src/`, `docker-compose.yml`) скриптом [`scripts/generate-code-map.mjs`](scripts/generate-code-map.mjs) при запуске `npm run sync:docs`, `npm run dev`, `npm run build` и в `.githooks/pre-commit`. Не редактируйте его вручную.',
  '',
  '---',
  '',
  '## 1. Где в коде применяются архитектурные паттерны Backend',
  '',
  '| Паттерн | Назначение | Где применяется в коде |',
  '| :--- | :--- | :--- |',
  ...backendPatternRows.map(
    ([name, desc, files]) => `| ${name} | ${escapeCell(desc)} | ${formatFileList(files, 6)} |`
  ),
  '',
  '---',
  '',
  '## 2. Где используются модули общей библиотеки `backend/pkg/*`',
  '',
  '| Модуль `pkg/*` | Сервисы и файлы, которые его импортируют |',
  '| :--- | :--- |',
  ...pkgRows,
  '',
  '---',
  '',
  '## 3. Где в коде применяются паттерны Frontend (`frontend/src/`)',
  '',
  '| Паттерн | Назначение | Где применяется в коде |',
  '| :--- | :--- | :--- |',
  ...frontendPatternRows.map(
    ([name, desc, files]) => `| ${name} | ${escapeCell(desc)} | ${formatFileList(files, 6)} |`
  ),
  '',
  '---',
  '',
  '## 4. Актуальная карта маршрутов Traefik (из `docker-compose.yml`)',
  '',
  '| Контейнер | Роутер | Entrypoint | Priority | Middlewares | Правило (`rule`) |',
  '| :--- | :--- | :--- | :--- | :--- | :--- |',
  ...traefikRoutes.map(
    (r) =>
      `| \`${escapeCell(r.composeService)}\` | \`${escapeCell(r.routerName)}\` | \`${escapeCell(r.entrypoints)}\` | \`${escapeCell(r.priority)}\` | ${r.middlewares === '—' ? '—' : `\`${escapeCell(r.middlewares)}\``} | \`${escapeCell(r.rule)}\` |`
  ),
  '',
];

const generated = outLines.join('\n');

if (checkOnly) {
  if (!fs.existsSync(outputPath)) {
    console.error('❌ [generate-code-map] Отсутствует docs/CODE_MAP.md (выполните: cd frontend && npm run sync:docs)');
    process.exit(1);
  }
  const existing = fs.readFileSync(outputPath, 'utf8');
  if (existing !== generated) {
    console.error('❌ [generate-code-map] docs/CODE_MAP.md устарел относительно кода/docker-compose.yml (выполните: cd frontend && npm run sync:docs)');
    process.exit(1);
  }
  console.log('✅ [generate-code-map] docs/CODE_MAP.md актуален.');
  process.exit(0);
}

fs.mkdirSync(path.dirname(outputPath), { recursive: true });
const existing = fs.existsSync(outputPath) ? fs.readFileSync(outputPath, 'utf8') : null;
if (existing !== generated) {
  fs.writeFileSync(outputPath, generated, 'utf8');
  console.log(`[generate-code-map] Updated ${toRel(outputPath)} (${pkgRows.length} pkg modules, ${traefikRoutes.length} Traefik routers)`);
} else {
  console.log(`[generate-code-map] ${toRel(outputPath)} is already up to date`);
}

// Tests for the vendored dsh-api plugin (MIT; see ../LICENSE). They cover the
// per-user workspace and task-ownership rules MedRouter relies on.
//
// Run with: node --test images/dsh/plugins/dsh-api/test/isolation.test.mjs
// The dsh-api core has no Node imports, so it loads directly in Node.

import assert from 'node:assert/strict'
import test from 'node:test'

import {
  claimSessionReservation,
  collectArtifacts,
  collectReportSiteEntries,
  findBareReportPath,
  ensureDirectory,
  installQuestionTimeout,
  ownerFrom,
  persistedSessionMeta,
  probePersistedSession,
  selectAgentModel,
  runTask,
  buildStoredZip,
  resolveWorkspace,
  snapshotCwd,
  validateQuestionAnswers,
} from '../lib/core.js'

test('ownerFrom reads the header, the body, or both', () => {
  assert.deepEqual(ownerFrom({ headers: { 'x-dsh-user-id': '42' } }), { owner: '42' })
  assert.deepEqual(ownerFrom({ headers: {} }, { userId: '42' }), { owner: '42' })
  assert.deepEqual(ownerFrom({ headers: {} }, { userId: 42 }), { owner: '42' })
  assert.deepEqual(
    ownerFrom({ headers: { 'x-dsh-user-id': '42' } }, { userId: '42' }),
    { owner: '42' },
  )
  assert.deepEqual(ownerFrom({ headers: {} }), { owner: undefined })
  assert.deepEqual(ownerFrom(undefined, {}), { owner: undefined })
})

test('ownerFrom rejects malformed or conflicting identities', () => {
  assert.match(ownerFrom({ headers: { 'x-dsh-user-id': '0' } }).error, /positive integer/)
  assert.match(ownerFrom({ headers: { 'x-dsh-user-id': '01' } }).error, /positive integer/)
  assert.match(ownerFrom({ headers: { 'x-dsh-user-id': 'abc' } }).error, /positive integer/)
  assert.match(ownerFrom({ headers: {} }, { userId: 'abc' }).error, /positive integer/)
  assert.match(ownerFrom({ headers: {} }, { userId: 1.5 }).error, /positive integer/)
  assert.match(ownerFrom({ headers: {} }, { userId: {} }).error, /positive integer/)
  assert.match(
    ownerFrom({ headers: { 'x-dsh-user-id': '7' } }, { userId: '8' }).error,
    /disagree/,
  )
})

test('resolveWorkspace keeps legacy behavior without an owner', () => {
  assert.deepEqual(resolveWorkspace('/data/workspace', undefined, undefined, undefined, false), {
    cwd: '/data/workspace',
  })
  assert.deepEqual(
    resolveWorkspace('/data/workspace', undefined, '/tmp/legacy', undefined, false),
    { cwd: '/tmp/legacy' },
  )
})

test('resolveWorkspace places owned tasks under the user directory', () => {
  assert.deepEqual(resolveWorkspace('/data/workspace', '7', undefined, undefined, false), {
    cwd: '/data/workspace/7',
  })
  assert.deepEqual(
    resolveWorkspace('/data/workspace/', '7', '/data/workspace/7/deck', undefined, false),
    { cwd: '/data/workspace/7/deck' },
  )
  assert.deepEqual(resolveWorkspace('/', '7', undefined, undefined, false), { cwd: '/7' })
})

test('resolveWorkspace can isolate owned sessions by session id', () => {
  assert.deepEqual(
    resolveWorkspace('/data/workspace', '7', undefined, undefined, false, 'api-abc', true),
    { cwd: '/data/workspace/7/api-abc' },
  )
  assert.ok(
    resolveWorkspace('/data/workspace', '7', undefined, undefined, false, '../escape', true).error,
  )
  assert.deepEqual(
    resolveWorkspace('/data/workspace', '7', undefined, '/data/workspace/7/api-abc', true, 'api-abc', true),
    { cwd: '/data/workspace/7/api-abc' },
  )
})

test('resolveWorkspace confines an explicit cwd to the user directory', () => {
  const root = '/data/workspace'
  for (const requested of [
    '/data/workspace/70',
    '/data/workspace/7/../8',
    '/data/workspace/7/../../etc',
    '/etc',
    'relative/path',
    '/data/workspace/7/../../data/workspace/7',
  ]) {
    assert.ok(
      resolveWorkspace(root, '7', requested, undefined, false).error,
      'expected rejection for ' + requested,
    )
  }
  assert.ok(!resolveWorkspace(root, '7', '/data/workspace/7/sub', undefined, false).error)
  assert.ok(!resolveWorkspace(root, '7', '/data/workspace/7/', undefined, false).error)
})

test('resolveWorkspace always inherits the previous cwd on continuations', () => {
  assert.deepEqual(
    resolveWorkspace('/data/workspace', '7', undefined, '/data/workspace/7', true),
    { cwd: '/data/workspace/7' },
  )
  assert.deepEqual(
    resolveWorkspace('/data/workspace', '7', '/data/workspace/7/', '/data/workspace/7', true),
    { cwd: '/data/workspace/7' },
  )
  assert.match(
    resolveWorkspace('/data/workspace', '7', '/data/workspace/8', '/data/workspace/7', true).error,
    /cannot change/,
  )
  assert.match(
    resolveWorkspace('/data/workspace', '7', undefined, undefined, true).error,
    /missing/,
  )
})

test('ensureDirectory short-circuits when the directory exists', async () => {
  const calls = []
  const fs = {
    resolve: async (path) => ({ path }),
    stat: async () => ({ type: 'directory' }),
    writeText: async () => calls.push('write'),
    deleteFile: async () => calls.push('delete'),
  }
  assert.equal(await ensureDirectory(fs, '/data/workspace/7', 'task-1'), true)
  assert.deepEqual(calls, [])
})

test('ensureDirectory creates missing parents through writeText and cleans up', async () => {
  const calls = []
  const fs = {
    resolve: async (path) => ({ path }),
    stat: async () => undefined,
    writeText: async (target, content) => {
      calls.push(['write', target.path, content])
    },
    deleteFile: async (target) => {
      calls.push(['delete', target.path])
    },
  }
  assert.equal(await ensureDirectory(fs, '/data/workspace/7/', 'task-1'), true)
  assert.deepEqual(calls, [
    ['write', '/data/workspace/7/.dsh-api-bootstrap-task-1', ''],
    ['delete', '/data/workspace/7/.dsh-api-bootstrap-task-1'],
  ])
})

test('ensureDirectory reports failure instead of throwing', async () => {
  const denied = {
    resolve: async (path) => ({ path }),
    stat: async () => undefined,
    writeText: async () => {
      throw new Error('FS_SANDBOX_DENIED')
    },
  }
  assert.equal(await ensureDirectory(denied, '/data/workspace/7', 'task-1'), false)
  assert.equal(await ensureDirectory(undefined, '/data/workspace/7', 'task-1'), false)
})

test('persistedSessionMeta resumes an owned session and checks ownership', async () => {
  const handle = (cwd, preset) => ({
    agent: { session: { header: { cwd, ...(preset ? { agentPreset: preset } : {}) } } },
    dispose: async () => {},
  })
  const ctx = {
    get(name) {
      if (name !== 'agents') return undefined
      return {
        resume: async ({ resumeSessionId }) => {
          if (resumeSessionId !== 'sess-1') throw new Error('missing session')
          return handle('/data/workspace/7/sub', 'chat')
        },
      }
    },
  }
  const cfg = { defaultCwd: '/data/workspace' }
  assert.deepEqual(await persistedSessionMeta(ctx, cfg, 'sess-1', '7'), {
    cwd: '/data/workspace/7/sub',
    preset: 'chat',
  })
  assert.equal(await persistedSessionMeta(ctx, cfg, 'sess-1', '8'), null)
  assert.equal(await persistedSessionMeta(ctx, cfg, 'sess-1', undefined), null)
  assert.equal(await persistedSessionMeta(ctx, cfg, 'missing', '7'), null)
  assert.equal(await persistedSessionMeta({ get: () => undefined }, cfg, 'sess-1', '7'), null)
})

test('persistedSessionMeta accepts only root cwd for legacy ownerless sessions', async () => {
  const ctx = {
    get: () => ({
      resume: async () => ({
        agent: { session: { header: { cwd: '/data/workspace' } } },
        dispose: async () => {},
      }),
    }),
  }
  const cfg = { defaultCwd: '/data/workspace/' }
  assert.deepEqual(await persistedSessionMeta(ctx, cfg, 'sess-2', undefined), {
    cwd: '/data/workspace',
    preset: '',
  })
  assert.equal(await persistedSessionMeta(ctx, cfg, 'sess-2', '7'), null)
})


test('installQuestionTimeout exposes a pending question and returns an API answer', async () => {
  let listener
  const ctx = {
    on(event, fn) {
      if (event === 'user-questions/request') listener = fn
      return () => {}
    },
    get() { return undefined },
    timeout(fn, ms) {
      const handle = setTimeout(fn, ms)
      return () => clearTimeout(handle)
    },
  }
  let exposed
  let settledCallId
  installQuestionTimeout(ctx, 60000, {
    onQuestion: (pending) => { exposed = pending },
    onQuestionDone: (callId) => { settledCallId = callId },
  })
  const request = {
    wait: { callId: 'call-1', timed: true },
    questions: [
      { id: 'q1', question: '主题是什么？', options: [{ label: '技术' }, { label: '商务' }] },
    ],
  }
  const pending = listener(request, () => new Promise(() => {}))
  assert.equal(exposed.callId, 'call-1')
  assert.deepEqual(exposed.questions, request.questions)
  exposed.answer([{ id: 'q1', selected: ['技术'] }])
  assert.deepEqual(await pending, { answers: [{ id: 'q1', selected: ['技术'] }] })
  assert.equal(settledCallId, 'call-1')
})

test('installQuestionTimeout still exposes questions when the deadline is zero', async () => {
  let listener
  let timerCalled = false
  const ctx = {
    on(event, fn) {
      if (event === 'user-questions/request') listener = fn
      return () => {}
    },
    get() { return undefined },
    timeout() {
      timerCalled = true
      return () => {}
    },
  }
  let exposed
  let settledCallId
  installQuestionTimeout(ctx, 0, {
    onQuestion: (pending) => { exposed = pending },
    onQuestionDone: (callId) => { settledCallId = callId },
  })
  assert.equal(typeof listener, 'function')
  const request = {
    wait: { callId: 'call-0', timed: false },
    questions: [{ id: 'q1', question: '继续吗？', options: [{ label: '继续' }] }],
  }
  const pending = listener(request, () => new Promise(() => {}))
  assert.equal(timerCalled, false)
  assert.equal(exposed.callId, 'call-0')
  exposed.answer([{ id: 'q1', selected: ['继续'] }])
  assert.deepEqual(await pending, { answers: [{ id: 'q1', selected: ['继续'] }] })
  assert.equal(settledCallId, 'call-0')
})

test('validateQuestionAnswers requires one answer per question id', () => {
  const questions = [
    { id: 'q1', options: [{ label: 'A' }, { label: 'B' }] },
    { id: 'q2' },
  ]
  assert.equal(validateQuestionAnswers(questions, []), 'answers must name each of the 2 questions exactly once')
  assert.match(validateQuestionAnswers(questions, [{ id: 'q1', selected: [] }]), /exactly once/)
  assert.match(validateQuestionAnswers(questions, [
    { id: 'q1', selected: ['A'] },
    { id: 'q1', selected: ['B'] },
  ]), /exactly once/)
  assert.match(validateQuestionAnswers(questions, [
    { id: 'q1', selected: ['A'] },
    { id: 'q2', selected: 'B' },
  ]), /selected must be an array/)
  assert.match(validateQuestionAnswers(questions, [
    { id: 'q1', selected: ['not-an-option'] },
    { id: 'q2', selected: [] },
  ]), /only contain labels offered/)
  assert.match(validateQuestionAnswers(questions, [
    { id: 'q1', selected: ['A', 'B'] },
    { id: 'q2', selected: [] },
  ]), /single-select question/)
  assert.match(validateQuestionAnswers(questions, [
    { id: 'q1', selected: ['A', 'A'] },
    { id: 'q2', selected: [] },
  ]), /duplicate option labels/)
  assert.equal(validateQuestionAnswers(questions, [
    { id: 'q1', selected: ['A'] },
    { id: 'q2', selected: [], custom: '其他' },
  ]), '')
  assert.equal(validateQuestionAnswers([
    { id: 'q1', multiSelect: true, options: [{ label: 'A' }, { label: 'B' }] },
  ], [{ id: 'q1', selected: ['A', 'B'] }]), '')
})


test('artifact collection includes figures created in nested workspace folders', async () => {
  const files = new Map([
    ['/ws', { type: 'directory' }],
    ['/ws/figures', { type: 'directory' }],
    ['/ws/figures/new.png', { type: 'file', version: 'v1', size: 123 }],
    ['/ws/figures/old.png', { type: 'file', version: 'v1', size: 123 }],
    ['/ws/.cache', { type: 'directory' }],
    ['/ws/.cache/scratch.png', { type: 'file', version: 'v1', size: 123 }],
  ])
  const fs = {
    async resolve(path) {
      return { displayPath: path, path }
    },
    async listDir(target) {
      const base = target.displayPath
      const prefix = base === '/' ? '/' : base + '/'
      const entries = []
      for (const [path, meta] of files) {
        if (!path.startsWith(prefix)) continue
        const rest = path.slice(prefix.length)
        if (!rest || rest.includes('/')) continue
        entries.push({
          name: rest,
          type: meta.type,
          version: meta.version,
          target: { displayPath: path, path },
        })
      }
      return entries
    },
    async stat(target) {
      const meta = files.get(target.displayPath)
      return meta ? { type: meta.type, version: meta.version, size: meta.size } : undefined
    },
  }

  const before = await snapshotCwd(fs, '/ws')
  // A shell script writes a new figure and rewrites an existing one; one
  // untouched figure and a cache entry must stay out of the artifact list.
  files.set('/ws/figures/new.png', { type: 'file', version: 'v2', size: 456 })
  files.set('/ws/figures/old.png', { type: 'file', version: 'v2', size: 456 })
  files.set('/ws/figures/unchanged.png', { type: 'file', version: 'v1', size: 123 })
  const snapshotWithUnchanged = new Map(before)
  snapshotWithUnchanged.set('/ws/figures/unchanged.png', 'v1')

  const artifacts = await collectArtifacts(fs, '/ws', [], snapshotWithUnchanged)
  assert.deepEqual(
    artifacts.map((artifact) => artifact.name).sort(),
    ['new.png', 'old.png'],
  )
  assert.equal(artifacts.find((artifact) => artifact.name === 'new.png')?.mimeType, 'image/png')
  assert.equal(artifacts.find((artifact) => artifact.name === 'new.png')?.relativePath, 'figures/new.png')
})

test('artifact collection keeps files referenced by the reply ahead of the cap', async () => {
  const files = new Map([
    ['/ws', { type: 'directory' }],
    ['/ws/figures', { type: 'directory' }],
    ['/ws/figures/result.png', { type: 'file', version: 'v1', size: 123 }],
    ['/ws/reports', { type: 'directory' }],
    ['/ws/reports/report.pdf', { type: 'file', version: 'v1', size: 456 }],
  ])
  for (let index = 0; index < 150; index += 1) {
    files.set(`/ws/artifacts/a${index}.json`, { type: 'file', version: 'v1', size: 1 })
  }
  const fs = {
    async resolve(path) {
      return { displayPath: path, path }
    },
    async listDir(target) {
      const base = target.displayPath
      const prefix = base === '/' ? '/' : base + '/'
      const entries = []
      for (const [path, meta] of files) {
        if (!path.startsWith(prefix)) continue
        const rest = path.slice(prefix.length)
        const slash = rest.indexOf('/')
        if (slash >= 0) {
          const name = rest.slice(0, slash)
          if (!entries.some((entry) => entry.name === name)) {
            entries.push({ name, type: 'directory', target: { displayPath: `${prefix}${name}`, path: `${prefix}${name}` } })
          }
          continue
        }
        if (!rest) continue
        entries.push({ name: rest, type: meta.type, version: meta.version, target: { displayPath: path, path } })
      }
      return entries
    },
    async stat(target) {
      const meta = files.get(target.displayPath)
      return meta ? { type: meta.type, version: meta.version, size: meta.size } : undefined
    },
  }

  const artifacts = await collectArtifacts(
    fs,
    '/ws',
    [],
    new Map(),
    '![result](figures/result.png) and [report](reports/report.pdf)',
  )
  assert.deepEqual(
    artifacts.slice(0, 2).map((artifact) => artifact.relativePath),
    ['figures/result.png', 'reports/report.pdf'],
  )
  assert.equal(artifacts.length, 128)
})


test('reply references support parentheses, angle brackets, reference links and suffixes', async () => {
  const files = new Map([
    ['/ws', { type: 'directory' }],
    ['/ws/figures', { type: 'directory' }],
    ['/ws/figures/plot(1).png', { type: 'file', version: 'v1', size: 10 }],
    ['/ws/figures/with space.png', { type: 'file', version: 'v1', size: 10 }],
    ['/ws/reports', { type: 'directory' }],
    ['/ws/reports/out.pdf', { type: 'file', version: 'v1', size: 10 }],
  ])
  const fs = {
    async resolve(path) { return { displayPath: path, path } },
    async listDir(target) {
      const base = target.displayPath
      const prefix = base === '/' ? '/' : base + '/'
      return [...files.keys()].filter((path) => path.startsWith(prefix) && !path.slice(prefix.length).includes('/')).map((path) => ({
        name: path.slice(prefix.length),
        type: files.get(path).type,
        version: files.get(path).version,
        target: { displayPath: path, path },
      }))
    },
    async stat(target) {
      const meta = files.get(target.displayPath)
      return meta ? { ...meta, size: meta.size } : undefined
    },
  }
  const reply = [
    '![p](figures/plot(1).png)',
    '![s](<figures/with space.png>)',
    '[report][r]',
    '',
    '[r]: reports/out.pdf?v=1#page=2',
  ].join('\n')
  const artifacts = await collectArtifacts(fs, '/ws', [], new Map(), reply)
  assert.deepEqual(
    artifacts.map((artifact) => artifact.relativePath),
    ['figures/plot(1).png', 'figures/with space.png', 'reports/out.pdf'],
  )
})

test('reply references cannot escape the task workspace', async () => {
  const fs = {
    async resolve(path) {
      if (path.includes('linked.png')) return { displayPath: '/etc/passwd', path: '/etc/passwd' }
      return { displayPath: path, path }
    },
    async listDir() { return [] },
    async stat(target) {
      if (target.displayPath === '/etc/passwd') return { type: 'file', size: 10 }
      return undefined
    },
  }
  const reply = [
    '![a](../secret.png)',
    '![b](%2Fetc%2Fpasswd)',
    '![c](figures/linked.png)',
  ].join('\n')
  const artifacts = await collectArtifacts(fs, '/ws', [], new Map(), reply)
  assert.deepEqual(artifacts, [])
})


test('probePersistedSession distinguishes missing, forbidden and resume errors', async () => {
  const ctxFor = (resume) => ({ get: (name) => (name === 'agents' ? { resume } : undefined) })
  const cfg = { defaultCwd: '/data/workspace' }
  const missingError = Object.assign(new Error('session "api-x" not found'), { name: 'SessionPersistenceNotFoundError' })
  assert.equal(
    (await probePersistedSession(ctxFor(async () => { throw missingError }), cfg, 'api-x', '7')).state,
    'missing',
  )
  assert.equal(
    (await probePersistedSession(ctxFor(async () => { throw new Error('unknown storage error') }), cfg, 'api-x', '7')).state,
    'error',
  )
  assert.equal(
    (await probePersistedSession(ctxFor(async () => { throw new Error('backend unavailable') }), cfg, 'api-x', '7')).state,
    'error',
  )
  const handle = (cwd) => ({
    agent: { session: { header: { cwd } } },
    dispose: async () => {},
  })
  assert.equal(
    (await probePersistedSession(ctxFor(async () => handle('/data/workspace/8/api-x')), cfg, 'api-x', '7')).state,
    'forbidden',
  )
  assert.equal(
    (await probePersistedSession(ctxFor(async () => handle('/data/workspace/7/api-x')), cfg, 'api-x', '7')).state,
    'found',
  )
})

test('claimSessionReservation rejects overlapping new-session submissions', () => {
  const state = { bySession: new Map(), reservations: new Set() }
  assert.deepEqual(claimSessionReservation(state, 'api-new', true), { reserved: true, sessionId: 'api-new' })
  assert.deepEqual(claimSessionReservation(state, 'api-new', true), { busy: true })
  assert.deepEqual(claimSessionReservation(state, 'session_busy', true), { reserved: true, sessionId: 'session_busy' })
  assert.deepEqual(claimSessionReservation(state, 'api-new', false), { reserved: false })
  state.reservations.delete('api-new')
  assert.deepEqual(claimSessionReservation(state, 'api-new', true), { reserved: true, sessionId: 'api-new' })
})


test('selectAgentModel commits a changed route before step preparation', () => {
  let current = { provider: 'mr-ext-deepseek-chat', model: 'deepseek-v4.1-flash' }
  const selected = []
  const agent = {
    model: {
      current: () => current,
      select: (route) => { selected.push(route); current = route },
    },
  }
  assert.equal(selectAgentModel(agent, { provider: 'mr-ext-deepseek-chat', model: 'deepseek-flash' }), true)
  assert.deepEqual(selected, [{ provider: 'mr-ext-deepseek-chat', model: 'deepseek-flash' }])
  assert.equal(selectAgentModel(agent, { provider: 'mr-ext-deepseek-chat', model: 'deepseek-flash' }), false)
  assert.equal(selectAgentModel({}, { provider: 'mr-ext-deepseek-chat', model: 'deepseek-flash' }), false)
})


test('live continuation A -> B -> A keeps the installed request hook in sync', async () => {
  const handlers = new Map()
  const agentCtx = {
    on(event, fn) {
      if (!handlers.has(event)) handlers.set(event, [])
      handlers.get(event).push(fn)
      return () => {}
    },
    get() { return undefined },
  }
  let current = { provider: 'p', model: 'A' }
  let defaultSelection = { provider: 'p', model: 'A' }
  const agent = {
    status: 'idle',
    model: {
      current: () => current,
      select: (route) => { current = route },
    },
    session: {
      seq: 0,
      snapshotEvents: () => [],
      requestHeader: () => ({ config: current }),
      append: () => {},
    },
    whenIdle: async () => {},
    followup: () => {},
    inject: () => {},
    cancel: () => {},
  }
  const agents = {
    create: async ({ agentOptions, setup }) => {
      current = { provider: agentOptions.provider, model: agentOptions.model }
      await setup(agentCtx)
      return { agent, dispose: async () => {} }
    },
    resume: async () => { throw new Error('should reuse live agent') },
  }
  const state = {
    cfg: { questionTimeoutMs: 0, imageReviewLimit: 0, defaultTimeoutMs: 60000, maxTimeoutMs: 120000 },
    handles: new Map(),
    running: 0,
  }
  const ctx = {
    get(name) {
      if (name === 'agents') return agents
      if (name === 'agentDefaultModel') return { currentSelection: () => defaultSelection }
      if (name === 'timer') return { timeout: () => () => {} }
      return undefined
    },
    timeout: () => () => {},
  }
  const baseTask = (model, continuation) => ({
    taskId: 'task-' + model + '-' + continuation,
    sessionId: 'sess-a',
    prompt: 'hi',
    continuation,
    provider: 'p',
    model,
    pendingQuestions: [],
    transcript: [],
    toolCalls: [],
    produced: [],
    artifacts: [],
  })
  const requestRoute = async () => {
    let assembled = {}
    for (const fn of handlers.get('system-prompt/assemble') || []) {
      assembled = await fn({}, {}, async () => assembled)
    }
    let resolved = { provider: 'p', model: 'unset' }
    for (const fn of handlers.get('agent/request') || []) {
      resolved = await fn({}, async () => resolved)
    }
    return resolved
  }

  const first = baseTask('A', false)
  await runTask(ctx, state, first)
  assert.deepEqual(await requestRoute(), { provider: 'p', model: 'A' })
  const second = baseTask('B', true)
  await runTask(ctx, state, second)
  assert.deepEqual(current, { provider: 'p', model: 'B' })
  assert.deepEqual(await requestRoute(), { provider: 'p', model: 'B' })
  const third = baseTask('A', true)
  await runTask(ctx, state, third)
  assert.deepEqual(current, { provider: 'p', model: 'A' })
  assert.deepEqual(await requestRoute(), { provider: 'p', model: 'A' })

  // A continuation that omits provider/model follows the new default route.
  defaultSelection = { provider: 'p', model: 'B' }
  const omitted = baseTask(undefined, true)
  delete omitted.provider
  delete omitted.model
  await runTask(ctx, state, omitted)
  assert.deepEqual(current, { provider: 'p', model: 'B' })
  assert.deepEqual(await requestRoute(), { provider: 'p', model: 'B' })
  assert.equal(state.handles.get('sess-a').agent, agent)
})


test('buildStoredZip packages a report site with all relative assets', () => {
  const encoder = new TextEncoder()
  const zip = buildStoredZip([
    { name: 'index.html', data: encoder.encode('<!doctype html><link rel="stylesheet" href="styles.css">') },
    { name: 'styles.css', data: encoder.encode('body{}') },
    { name: 'site_libs/quarto-html/quarto.js', data: encoder.encode('console.log(1)') },
  ])
  assert.deepEqual(Array.from(zip.slice(0, 4)), [0x50, 0x4b, 0x03, 0x04])
  const text = new TextDecoder().decode(zip)
  for (const name of ['index.html', 'styles.css', 'site_libs/quarto-html/quarto.js']) {
    assert.ok(text.includes(name), 'missing zip entry ' + name)
  }
  const view = new DataView(zip.buffer, zip.byteOffset, zip.byteLength)
  assert.equal(view.getUint16(zip.length - 12, true), 3)
  assert.equal(view.getUint16(zip.length - 2, true), 0)
})


test('collectReportSiteEntries returns explicit statuses instead of partial sites', async () => {
  const data = new TextEncoder().encode('hello')
  const listFiles = (count) => async () => Array.from({ length: count }, (_, index) => ({
    type: 'file',
    name: `f${index}.txt`,
    target: { path: `/ws/reports/_site/f${index}.txt` },
  }))
  const baseFs = {
    resolve: async (path) => ({ path }),
    stat: async (target) => (
      target.path === 'reports/_site' || target.path === 'nested/reports/_site'
        ? { type: 'directory' }
        : { type: 'file', size: data.length }
    ),
    listDir: listFiles(1),
    readBytes: async () => data,
  }
  const ok = await collectReportSiteEntries(baseFs, '/ws', 'nested/reports/_site', 10)
  assert.equal(ok.status, 'ok')
  assert.equal(ok.entries[0].name, 'f0.txt')

  const missingFs = { ...baseFs, stat: async () => { throw Object.assign(new Error('no such file'), { code: 'ENOENT' }) } }
  assert.equal((await collectReportSiteEntries(missingFs, '/ws', 'reports/_site', 10)).status, 'missing')

  const tooLarge = await collectReportSiteEntries(baseFs, '/ws', 'reports/_site', 1)
  assert.equal(tooLarge.status, 'too_large')

  const tooMany = await collectReportSiteEntries({ ...baseFs, listDir: listFiles(1001) }, '/ws', 'reports/_site', 1_000_000)
  assert.equal(tooMany.status, 'too_many_files')

  const brokenFs = { ...baseFs, listDir: async () => { throw new Error('read failure') } }
  await assert.rejects(() => collectReportSiteEntries(brokenFs, '/ws', 'reports/_site', 10), /read failure/)

  // Host readBytes may throw when a single asset exceeds the limit. The size
  // check must detect it first and map it to 413 rather than a 500 error.
  const oversizedFs = {
    ...baseFs,
    stat: async (target) => (target.path === 'reports/_site'
      ? { type: 'directory' }
      : { type: 'file', size: 100 }),
    readBytes: async () => { throw new Error('file exceeds limit') },
  }
  assert.equal((await collectReportSiteEntries(oversizedFs, '/ws', 'reports/_site', 10)).status, 'too_large')
})

test('findBareReportPath is linear and supports nested paths', () => {
  assert.equal(findBareReportPath('see reports/_site/index.html'), 'reports/_site/index.html')
  assert.equal(findBareReportPath('报告：nested/reports/_site/index.html。'), 'nested/reports/_site/index.html')
  assert.equal(findBareReportPath('/data/workspace/2/x/reports/_site/index.html'), '/data/workspace/2/x/reports/_site/index.html')
  const started = Date.now()
  assert.equal(findBareReportPath('A'.repeat(32000)), null)
  assert.ok(Date.now() - started < 100, 'long non-matching reply must be scanned linearly')
})

test('bare report paths outside task.cwd are rejected by the workspace check', async () => {
  const fs = {
    resolve: async (path) => ({ path, displayPath: path }),
    stat: async (target) => ({ type: 'file', size: 10 }),
  }
  const artifacts = await collectArtifacts(fs, '/data/workspace/7', [], null, 'see /data/workspace/8/reports/_site/index.html')
  // The path is remembered as a reply reference, then rejected because it is
  // outside the task workspace.
  assert.equal(artifacts.length, 0)
})

test('collectArtifacts prioritizes a bare report path ahead of noisy figures', async () => {
  const files = new Map()
  for (let i = 0; i < 130; i += 1) files.set(`/ws/figures/f${String(i).padStart(3, '0')}.png`, 1)
  files.set('/ws/reports/_site/index.html', 10)
  const fs = {
    resolve: async (path) => ({ path, displayPath: path }),
    stat: async (target) => {
      if (!files.has(target.path)) throw Object.assign(new Error('no such file'), { code: 'ENOENT' })
      return { type: 'file', size: files.get(target.path) }
    },
  }
  const produced = [...files.keys()].filter((path) => path.endsWith('.png'))
  const artifacts = await collectArtifacts(fs, '/ws', produced, null, '报告：reports/_site/index.html')
  assert.equal(artifacts.length, 128)
  assert.equal(artifacts[0].relativePath, 'reports/_site/index.html')
})

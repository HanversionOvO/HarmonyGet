// Check installed HarmonyGet Harnesses in fresh, disposable homes.
// No model requests, account credentials, workspace edits or tool calls.
'use strict'
const fs = require('node:fs')
const os = require('node:os')
const cp = require('node:child_process')
const path = require('node:path')
const real = process.env.HARMONYGET_HOME || path.join(os.homedir(), '.harmonyget')
const profiles = {
  kiro: ['acp'],
  amp: [],
  opencode: ['acp'],
  'claude-code': [
    '--input-format',
    'stream-json',
    '--output-format',
    'stream-json',
    '--verbose',
    '--print',
  ],
  auggie: ['--acp'],
  autohand: ['--acp'],
  goose: ['acp'],
  trae: ['acp', 'serve'],
  cline: ['--acp'],
  codewhale: ['serve', '--acp'],
  devin: ['acp'],
  nova: ['acp'],
  'corust-agent': [],
  'crow-cli': ['acp'],
  cursor: ['acp'],
  deepseek: ['--profile', 'acp'],
  dimcode: ['acp'],
  dirac: ['--acp'],
  pi: ['--mode', 'rpc'],
  droid: ['exec', '--output-format', 'acp-daemon'],
  'fast-agent': ['-x'],
  copilot: ['--acp'],
  antigravity: ['acp'],
  gemini: ['--acp'],
  deveco: ['acp'],
  bob: ['acp'],
  junie: ['--acp=true'],
  kilo: ['acp'],
  kimchi: ['--mode', 'acp'],
  deepagents: [],
  muse: ['acp'],
  minimax: ['acp'],
  minion: ['acp'],
  'mistral-vibe': [],
  kimi: ['acp'],
  hermes: ['acp'],
  omp: ['acp'],
  codex: ['app-server'],
  poolside: ['acp'],
  qoder: ['--acp'],
  'qoder-cn': ['--acp'],
  qwen: ['--acp'],
  sigit: [],
  'cortex-code': ['acp', 'serve'],
  stakpak: ['acp'],
  codebuddy: ['--acp'],
  vtcode: ['acp'],
  grok: ['agent', 'stdio'],
  glm: [],
  zcode: ['app-server'],
}

function handshake(k) {
  if (k === 'zcode') return { method: 'session/list', params: {}, id: 1 }
  if (k === 'claude-code')
    return {
      type: 'control_request',
      request_id: 'probe',
      request: { subtype: 'initialize', hooks: {}, sdkMcpServers: [], agents: {} },
    }
  if (k === 'pi') return { type: 'get_state', id: '1' }
  let params = { clientInfo: { name: 'harmonyget', title: 'HarmonyGet', version: '0.1.4' } }
  if (k !== 'codex') Object.assign(params, { protocolVersion: 1, clientCapabilities: {} })
  return { id: 1, jsonrpc: '2.0', method: 'initialize', params }
}
async function test(item, dir) {
  const k = item.id
  const folder = fs.mkdtempSync(path.join(dir, 'hg-check-'))
  const home = path.join(folder, 'home')
  const cwd = path.join(folder, 'project')
  fs.mkdirSync(home)
  fs.mkdirSync(cwd)
  const env = {
    HOME: home,
    SHELL: '/usr/bin/zsh',
    TERM: 'xterm-256color',
    TMPDIR: dir,
    LANG: 'en_US.UTF-8',
    USER: 'currentUser',
    PATH: real + '/bin:/usr/bin:/bin:/system/bin',
    AGY_CLI_DISABLE_AUTO_UPDATE: '1',
    CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: '1',
    DISABLE_AUTOUPDATER: '1',
    OPENCODE_DISABLE_AUTOUPDATE: '1',
    DO_NOT_TRACK: '1',
    NO_COLOR: '1',
    SSL_CERT_FILE: '/etc/ssl/certs/cacert.pem',
  }
  if (k === 'vtcode')
    Object.assign(env, {
      VT_ACP_ENABLED: '1',
      ANTHROPIC_API_KEY: 'local-test',
      ANTHROPIC_BASE_URL: 'http://127.0.0.1:1',
    })
  if (k === 'fast-agent') env.FAST_AGENT_MODEL = 'passthrough'

  const cmd = path.join(real, 'bin', item.cmd)
  try {
    return await new Promise((resolve) => {
      let finished = false,
        text = '',
        err = '',
        timer,
        child
      const done = (result) => {
        if (finished) return
        finished = true
        clearTimeout(timer)
        child.stdin.end()
        if (child.exitCode == null && child.signalCode == null) {
          const kill = setTimeout(() => {
            try {
              child.kill('SIGKILL')
            } catch {}
          }, 900)
          child.once('close', () => {
            clearTimeout(kill)
            resolve(result)
          })
        } else resolve(result)
      }
      child = cp.spawn(cmd, item.args, { cwd, env, stdio: 'pipe' })
      timer = setTimeout(() => done('timeout'), 20000)
      child.stdin.on('error', () => {})
      child.on('error', (e) => done(e.code || 'spawn'))
      child.stderr.on('data', (data) => {
        if (err.length < 16000) err += data
      })
      child.stdout.on('data', (data) => {
        text += data
        const lines = text.split('\n')
        text = lines.pop()
        if (text.length > 3000000) done('large-output')
        for (const line of lines) {
          let reply
          try {
            reply = JSON.parse(line)
          } catch {
            continue
          }
          if (
            k === 'claude-code' &&
            reply.response?.request_id === 'probe' &&
            reply.response?.subtype === 'success'
          )
            done('OK')
          if (k === 'pi' && reply.command === 'get_state' && reply.success) done('OK')
          if (k === 'zcode' && reply.id === 1 && Array.isArray(reply.result?.sessions)) done('OK')
          if (
            reply.id === 1 &&
            (k === 'codex' ? reply.result?.userAgent : reply.result?.protocolVersion)
          )
            done('OK')
          if (reply.id === 1 && reply.error) done('rpc-error')
        }
      })
      child.once('close', (code, signal) =>
        done(
          signal ||
            (/not signed in|api key not found|not logged in/i.test(err)
              ? 'login'
              : /libz|libutil|libdl|shared librar/.test(err)
                ? 'library'
                : /cannot find|not found|no module|ERR_MODULE_NOT_FOUND/i.test(err)
                  ? 'dependency'
                  : 'exit-' + code),
        ),
      )
      child.stdin.write(JSON.stringify(handshake(k)) + '\n')
    })
  } finally {
    try {
      fs.rmSync(folder, { recursive: true, force: true })
    } catch {}
  }
}

async function run() {
  const list = JSON.parse(
    cp.execFileSync(path.join(real, 'bin', 'harmonyget'), ['list', '--json'], { encoding: 'utf8' }),
  )
  const selected = process.argv.slice(2)
  let count = 0
  for (const { harness: id, command: cmd, version } of list) {
    if (selected.length && !selected.includes(id) && !selected.includes(cmd)) continue
    if (!Object.hasOwn(profiles, id) || !/^[a-z][a-z0-9_-]*$/.test(cmd))
      throw new Error('Unexpected harness command')
    const result = await test({ id, cmd, args: profiles[id] }, os.tmpdir())
    console.log(id, version, result)
    count++
    if (result !== 'OK') process.exitCode = 1
  }
  if (!count) throw new Error('No matching installed harnesses')
}
run().catch((error) => {
  console.error(error.message)
  process.exitCode = 1
})

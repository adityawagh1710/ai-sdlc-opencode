// Runs Mailpit, the local mail catcher, for end-to-end tests and local use:
// SMTP on 127.0.0.1:1025 and the web UI and API on 127.0.0.1:8025, or the
// MAILPIT_SMTP_PORT and MAILPIT_HTTP_PORT given (e2e uses its own, apart from dev).
// Uses a `mailpit` binary on PATH when there is one, otherwise the pinned
// Docker image. Both bind to loopback only. Stops when this process does.
import { spawn, spawnSync } from 'node:child_process'

export const MAILPIT_IMAGE =
  'axllent/mailpit:v1.34.1@sha256:1c0beb8db617aa61841cfcbb166529a6c246f606059038e3b0bf08d609fbfb3d'
const SMTP = `127.0.0.1:${process.env.MAILPIT_SMTP_PORT ?? '1025'}`
const HTTP = `127.0.0.1:${process.env.MAILPIT_HTTP_PORT ?? '8025'}`

const hasBinary = spawnSync('mailpit', ['version'], { stdio: 'ignore' }).status === 0
const [cmd, args] = hasBinary
  ? ['mailpit', ['--smtp', SMTP, '--listen', HTTP]]
  : [
      'docker',
      [
        'run',
        '--rm',
        '--name',
        `ott-mailpit-${process.pid}`,
        '-p',
        `${SMTP}:1025`,
        '-p',
        `${HTTP}:8025`,
        MAILPIT_IMAGE,
      ],
    ]

const child = spawn(cmd, args, { stdio: 'inherit' })
child.on('exit', (code) => process.exit(code ?? 0))
for (const signal of ['SIGINT', 'SIGTERM']) {
  process.on(signal, () => {
    // Docker's CLI forwards the signal, but stop the container explicitly in case it doesn't.
    if (!hasBinary) spawnSync('docker', ['rm', '-f', `ott-mailpit-${process.pid}`], { stdio: 'ignore' })
    child.kill(signal)
  })
}

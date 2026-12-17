import { describe, it, expect } from 'vitest'
import { shouldSkipHistoryCommand } from './commandHistoryFilter'

describe('shouldSkipHistoryCommand', () => {
  it.each([
    '',
    ' ',
    'a',
    '# just a comment',
    'exit',
    'logout',
    'clear',
    'reboot',
    'sudo shutdown -h now',
    'init 0',
    'x'.repeat(201),
    'echo __AI_DONE__',
  ])('skips noise and control commands: %s', (cmd) => {
    expect(shouldSkipHistoryCommand(cmd)).toBe(true)
  })

  it.each([
    // inline client passwords (the form that leaked into the local history file)
    'mysql -uroot -pjizhe@JIZHE',
    "mysql -uroot -p'jizhe@JIZHE'",
    'mysql -uroot -p"secret"',
    'mysqldump -u root -psecret db > dump.sql',
    'psql postgresql://admin:secret@db.local/app',
    'redis-cli -a secret',
    // long-form / env / CLI credentials
    'mysql --password=secret',
    'export GITHUB_TOKEN=ghp_abc123',
    'TOKEN=abc123 curl https://example.com',
    'AWS_SECRET_ACCESS_KEY=abc123 terraform plan',
    'sshpass -p secret ssh user@host',
    'curl -u admin:secret https://example.com',
    'wget --user=admin:secret https://example.com',
    'curl -H "Authorization: Bearer abc" https://example.com',
    'docker login -u admin -p secret',
    'mysql -uroot -p mydb',
  ])('skips commands carrying credentials: %s', (cmd) => {
    expect(shouldSkipHistoryCommand(cmd)).toBe(true)
  })

  it.each([
    'ls -la',
    'git status',
    'sh /project/atom-server/deploy.sh',
    'docker compose up -d',
    'mysql -uroot -p',
    'curl https://example.com',
    'echo hello',
    "awk '{print $1}' access.log",
  ])('keeps ordinary commands: %s', (cmd) => {
    expect(shouldSkipHistoryCommand(cmd)).toBe(false)
  })
})

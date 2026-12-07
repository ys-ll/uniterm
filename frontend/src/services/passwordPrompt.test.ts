import { describe, expect, it } from 'vitest'
import { assessPasswordOffer, commandFromScreenLine, commandWords, PROMPT_TRIGGER_WINDOW_MS, rankSavedCredentials, userHintFrom, type PasswordPromptEvent } from './passwordPrompt'

const NOW = 1_000_000

function sudoOffer(over: Partial<PasswordPromptEvent> = {}): PasswordPromptEvent {
  return {
    type: 'offer',
    offerId: '1',
    prompt: '[sudo] password for alice:',
    kind: 'sudo',
    promptUser: 'alice',
    loginUser: 'alice',
    userMatches: true,
    source: 'saved',
    ...over,
  }
}

const ran = (line: string, ago = 500) => ({ line, at: NOW - ago })

describe('commandWords', () => {
  it('finds the command in every segment, skipping prefixes', () => {
    expect(commandWords('sudo apt update')).toEqual(['sudo'])
    expect(commandWords('FOO=1 time /usr/bin/sudo -E make')).toEqual(['sudo'])
    expect(commandWords('cd /srv && sudo systemctl restart nginx | tee log')).toEqual(['cd', 'sudo', 'tee'])
    expect(commandWords('')).toEqual([])
  })
})

describe('commandFromScreenLine', () => {
  it('strips common shell prompts', () => {
    expect(commandFromScreenLine('[admin@docker01 ~]$ sudo ls')).toBe('sudo ls')
    expect(commandFromScreenLine('alice@web1:~$ sudo apt update')).toBe('sudo apt update')
    expect(commandFromScreenLine('root@web1:/# su - bob')).toBe('su - bob')
    // Redirection later in the command is not mistaken for the prompt.
    expect(commandFromScreenLine('alice@web1:~$ echo hi > out.txt')).toBe('echo hi > out.txt')
    expect(commandFromScreenLine('[alice@web1 ~]$ ')).toBe('')
  })
})

describe('assessPasswordOffer', () => {
  it('trusts a sudo prompt right after sudo for the login user', () => {
    const a = assessPasswordOffer(sudoOffer(), ran('sudo apt update'), NOW)
    expect(a.trust).toBe('expected')
    expect(a.allowShortcut).toBe(true)
    expect(a.trigger).toBe('sudo apt update')
  })

  it('flags a prompt nobody asked for as suspect and click-only', () => {
    // e.g. `cat notes.txt` printing a fake "[sudo] password for alice:"
    const a = assessPasswordOffer(sudoOffer(), ran('cat notes.txt'), NOW)
    expect(a.trust).toBe('suspect')
    expect(a.allowShortcut).toBe(false)
    expect(a.reasons[0]).toBe('passwordPrompt.reasonUnrequested')
  })

  it('flags a prompt with no command at all as suspect', () => {
    expect(assessPasswordOffer(sudoOffer(), null, NOW).trust).toBe('suspect')
  })

  it('treats an old sudo command as not the trigger', () => {
    const a = assessPasswordOffer(sudoOffer(), ran('sudo ls', PROMPT_TRIGGER_WINDOW_MS + 1), NOW)
    expect(a.trust).toBe('suspect')
  })

  it('warns when the prompt names a different user', () => {
    const a = assessPasswordOffer(
      sudoOffer({ prompt: '[sudo] password for bob:', promptUser: 'bob', userMatches: false }),
      ran('sudo -u bob true'),
      NOW,
    )
    expect(a.trust).toBe('caution')
    expect(a.reasons).toContain('passwordPrompt.reasonUserMismatch')
  })

  it('warns that su wants another account password', () => {
    const a = assessPasswordOffer(
      { type: 'offer', offerId: '2', prompt: 'Password:', kind: 'generic', loginUser: 'alice', source: 'saved' },
      ran('su -'),
      NOW,
    )
    expect(a.trust).toBe('caution')
    expect(a.reasons).toContain('passwordPrompt.reasonOtherAccount')
  })

  it('marks a login to another host as suspect even after ssh', () => {
    const a = assessPasswordOffer(
      { type: 'offer', offerId: '3', prompt: "bob@db01's password:", kind: 'remote', promptUser: 'bob', promptHost: 'db01', loginUser: 'alice' },
      ran('ssh bob@db01'),
      NOW,
    )
    expect(a.trust).toBe('suspect')
    expect(a.reasons).toContain('passwordPrompt.reasonRemoteHost')
  })

  it('never trusts a password that already failed', () => {
    const a = assessPasswordOffer(sudoOffer({ previouslyFailed: true }), ran('sudo apt update'), NOW)
    expect(a.trust).toBe('suspect')
    expect(a.allowShortcut).toBe(false)
  })
})

describe('saved credentials for other secrets', () => {
  const MONGO = 'docker exec -it mongo1 mongosh "mongodb://db.example.com:30717,db.example.com:30718/?replicaSet=rs0&authSource=admin" -u root --password'
  const generic = (over: Partial<PasswordPromptEvent> = {}): PasswordPromptEvent => ({
    type: 'offer', offerId: '9', prompt: 'Enter password:', kind: 'generic', loginUser: 'alice', hasPassword: true, ...over,
  })

  it('reads the user the command logs in as', () => {
    expect(userHintFrom(MONGO)).toBe('root')
    expect(userHintFrom('mysql -uadmin -p')).toBe('admin')
    expect(userHintFrom('mysql --user=app -p')).toBe('app')
    expect(userHintFrom('psql -h db -U postgres')).toBe('postgres')
    expect(userHintFrom('mongosh mongodb://svc@db1/admin')).toBe('svc')
    expect(userHintFrom('mysql -p')).toBeUndefined()
  })

  it("never offers the login password to a program's prompt (no program list)", () => {
    const a = assessPasswordOffer(generic({ kind: 'other' }), ran(MONGO), NOW)
    expect(a.allowConnectionPassword).toBe(false)
    expect(a.savedCredentialsFirst).toBe(true)
    expect(a.userHint).toBe('root')
    expect(a.trust).toBe('expected')
  })

  it('a bare "Password:" with no privilege command gets saved credentials, not the login password', () => {
    const a = assessPasswordOffer(generic({ prompt: 'Password:' }), ran('some-unknown-tool --login'), NOW)
    expect(a.allowConnectionPassword).toBe(false)
    expect(a.savedCredentialsFirst).toBe(true)
  })

  it('a bare "Password:" after su or sudo is the login-style prompt', () => {
    for (const cmd of ['su -', 'sudo -i', 'doas sh', 'pkexec bash']) {
      const a = assessPasswordOffer(generic({ prompt: 'Password:' }), ran(cmd), NOW)
      expect(a.allowConnectionPassword).toBe(true)
    }
  })

  it('backend "other" prompts are saved-credentials only, even unrequested', () => {
    const a = assessPasswordOffer(generic({ kind: 'other', prompt: 'Enter MySQL password:' }), null, NOW)
    expect(a.allowConnectionPassword).toBe(false)
    expect(a.trust).toBe('suspect')
    expect(a.allowShortcut).toBe(false)
  })

  it('LDAP bind prompt after sudo: saved credentials only, ranked by the DN user', () => {
    const ev = generic({ kind: 'other', prompt: 'Bind password for uid=ldapuser,cn=users,dc=example,dc=com:', promptUser: 'ldapuser' })
    const a = assessPasswordOffer(ev, ran('sudo ./ldap-setup.sh --config profiles/site.conf'), NOW)
    expect(a.allowConnectionPassword).toBe(false)
    expect(a.savedCredentialsFirst).toBe(true)
    expect(a.userHint).toBe('ldapuser')
    expect(a.allowShortcut).toBe(true)
  })

  it('sudo after a database command still offers the login password', () => {
    const a = assessPasswordOffer(sudoOffer({ hasPassword: true }), ran('sudo mysql'), NOW)
    expect(a.allowConnectionPassword).toBe(true)
  })

  it('ranks saved credentials: user match first, skips ones without a password', () => {
    const list = rankSavedCredentials([
      { id: 'a', name: 'Prod DB', username: 'app', password: 'x' },
      { id: 'b', name: 'Mongo root', username: 'root', password: 'y' },
      { id: 'c', name: 'Key only', username: 'root' },
    ], 'root')
    expect(list.map(c => c.id)).toEqual(['b', 'a'])
    expect(list[0].matches).toBe(true)
  })
})

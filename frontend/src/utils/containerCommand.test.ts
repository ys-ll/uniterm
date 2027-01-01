import { expect, it } from 'vitest'
import { splitContainerCommand as split } from './containerCommand'

it('keeps shell scripts and empty arguments intact without evaluation', () => {
  expect(split('sh -c "echo hello world"')).toEqual(['sh', '-c', 'echo hello world'])
  expect(split("cmd '' a\\ b --key='a b' '$HOME'")).toEqual(['cmd', '', 'a b', '--key=a b', '$HOME'])
  expect(split('cmd "say \\"hi\\""')).toEqual(['cmd', 'say "hi"'])
  expect(split('  ')).toEqual([])
  expect(split("cmd 'oops")).toBeNull()
  expect(split('cmd \\')).toBeNull()
})

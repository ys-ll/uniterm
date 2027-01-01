import { it, expect } from 'vitest'
import { imageRelations, volumeRelations } from './containerRelations'
import type { ContainerInfo, ContainerResource } from '../types/container'

const containers = [
  { id: '123456789abc', state: 'running', image: 'nginx' },
  { id: '2', state: 'exited', image: 'docker.io/library/nginx:latest' },
  { id: '3', state: 'exited', image: 'sha256:abcdef123456' },
] as ContainerInfo[]

it('counts the same volume only once per container and handles full IDs and paths', () => {
  const result = volumeRelations(containers, [{ name: 'db', mountpoint: '/data' } as ContainerResource], [
    { volume: 'db', id: '123456789abcdef' }, { volume: 'db', id: '123456789abcdef' },
    { volume: '/data', id: '2' }, { volume: '/unrelated', id: '3' },
  ])
  expect(result.get('db')).toEqual(containers.slice(0, 2))
})

it('matches implicit latest, full tags and short image IDs', () => {
  const related = imageRelations(containers)
  expect(related('nginx:latest', 'abcdef1234567')).toEqual(containers)
  expect(related('nginx:1.2', 'another')).toEqual([])
})

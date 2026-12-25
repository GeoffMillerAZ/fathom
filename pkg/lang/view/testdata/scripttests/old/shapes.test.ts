import { describe, expect, it, test } from 'vitest'

it('removed', () => {
  expect(10).toBe(10)
})

it('renamed before', () => {
  // a comment
  expect([2]).toEqual([2])
})

it('moved away', () => {
  expect('m').toContain('m')
})

it('gains skip', () => {
  expect(3).not.toBe(4)
})

test('becomes todo', () => {
  expect(5).toBe(5)
})

it('gains x', () => {
  expect(6).toBe(6)
})

describe('group gains skip', () => {
  it('below', () => {
    expect(7).toBe(7)
  })
})

describe('outer', () => {
  describe('inner', () => {
    it('loses one', async () => {
      expect(8).toBe(8)
      await expect(Promise.resolve(9)).resolves.toBe(9)
      expect(9)
    })
  })
})

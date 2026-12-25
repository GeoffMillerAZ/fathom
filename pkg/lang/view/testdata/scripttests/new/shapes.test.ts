import { describe, expect, it, test } from 'vitest'

it('renamed after', () => { expect([2]).toEqual([2]) })

it.skip('gains skip', () => {
  expect(3).not.toBe(4)
})

test.todo('becomes todo')

xit('gains x', () => {
  expect(6).toBe(6)
})

describe.skip('group gains skip', () => {
  it('below', () => {
    expect(7).toBe(7)
  })
})

describe('outer', () => {
  describe('inner', () => {
    it('loses one', async () => {
      expect(8).toBe(8)
    })
  })
})

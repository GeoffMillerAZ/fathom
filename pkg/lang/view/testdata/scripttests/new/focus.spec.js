describe('one', () => {
  it('kept', () => { expect(1).toBe(1) })
  it.only('focused', () => { expect(2).toBe(2) })
})

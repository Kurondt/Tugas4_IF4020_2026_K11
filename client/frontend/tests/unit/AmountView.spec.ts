import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import AmountView from '@/components/AmountView.vue'

describe('AmountView', () => {
  it('shows the decrypted value beside its ciphertext preview and flags a negative balance', () => {
    const result = mount(AmountView, {
      props: { label: 'Balance', amount: { value: -11500, preview: 'AAABAg…' }, balance: true },
    })
    expect(result.text()).toContain('11,500.00')
    expect(result.text()).toContain('Negative balance')
    expect(result.get('code').text()).toBe('AAABAg…')
  })

  it('does not flag sub-cent CKKS noise around zero as a negative balance', () => {
    const result = mount(AmountView, {
      props: { label: 'Balance', amount: { value: -0.000001, preview: 'AAABAg…' }, balance: true },
    })
    expect(result.text()).toContain('IDR 0.00')
    expect(result.text()).not.toContain('Negative balance')
  })
})

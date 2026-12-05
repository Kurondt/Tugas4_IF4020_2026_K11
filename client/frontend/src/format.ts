import type { Discount } from '@/api/types'

const currency = new Intl.NumberFormat('en', {
  style: 'currency',
  currency: 'IDR',
  currencyDisplay: 'code',
  minimumFractionDigits: 2,
  maximumFractionDigits: 2,
})

export function money(value: number) {
  return currency.format(Math.abs(value) < 0.005 ? 0 : value)
}

export function discountLabel(rule: Discount) {
  if (rule.rate === 0 && rule.fixed_cut === 0) return 'No discount'
  const parts = [rule.code]
  if (rule.rate)
    parts.push(
      `${new Intl.NumberFormat('en', { style: 'percent', maximumFractionDigits: 2 }).format(rule.rate)} off`,
    )
  if (rule.fixed_cut) parts.push(`${money(rule.fixed_cut)} off`)
  return parts.join(' · ')
}

export interface Account {
  user_id: string
  profile: string
  slots: number
  pending_activation: boolean
}

export interface Amount {
  value: number
  preview: string
}

export interface BalanceResult {
  balance: Amount
  account: Account
}

export interface Product {
  id: string
  num_id: number
  name: string
  price: number
}

export interface Discount {
  code: string
  num_id: number
  rate: number
  fixed_cut: number
}

export interface Catalog {
  products: Product[]
  discounts: Discount[]
}

export interface OrderLine {
  product_id: string
  discount_code: string
  quantity: number
}

export interface Receipt {
  transaction_id: string
  bill: Amount
  balance: Amount
}

export interface HistoryEntry {
  transaction_id: string
  metadata_preview: string
  details?: { product: string; quantity: number; discount: string }
  bill?: Amount
}

export interface Quote {
  bills: number[]
  preview: string
}

export interface Profiles {
  default_profile: string
  profiles: { name: string; slots: number }[]
}

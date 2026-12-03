import { http } from './http'
import type { AssetScore, PairScore, AssetScoreHistory, PairScoreHistory  } from '@/types/market'

export async function listAssetScores(): Promise<AssetScore[]> {
  const { data } = await http.get<AssetScore[]>('/api/market/assets')
  return data
}

export async function getAssetScore(code: string): Promise<AssetScore> {
  const { data } = await http.get<AssetScore>(`/api/market/assets/${code}`)
  return data
}

export async function listPairScores(currency?: string): Promise<PairScore[]> {
  const params = currency ? { currency } : undefined
  const { data } = await http.get<PairScore[]>('/api/market/pairs', { params })
  return data
}

export async function getPairScore(symbol: string): Promise<PairScore> {
  const { data } = await http.get<PairScore>(`/api/market/pairs/${symbol}`)
  return data
}


export async function getScoreHistory(
  days?: number,
  assetClass?: string,
): Promise<AssetScoreHistory[]> {
  const params: Record<string, string> = {}
  if (days) params.days = String(days)
  if (assetClass) params.class = assetClass
  const { data } = await http.get<AssetScoreHistory[]>('/api/market/scores/history', {
    params,
  })
  return data
}

export async function getPairScoreHistory(
  days?: number,
  currency?: string,
): Promise<PairScoreHistory[]> {
  const params: Record<string, string> = {}
  if (days) params.days = String(days)
  if (currency) params.currency = currency
  const { data } = await http.get<PairScoreHistory[]>(
    '/api/market/pairs/history',
    { params },
  )
  return data
}
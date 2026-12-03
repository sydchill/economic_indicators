<template>
  <div>
    <AppNavbar />

    <section class="section">
      <div class="container is-max-widescreen">

        <div class="level mb-5">
          <div class="level-left">
            <div>
              <h1 class="title is-3 mb-1">Pair Score History</h1>
              <p class="subtitle is-6 has-text-grey mb-0">
                Differential of base vs. quote over time — see whether pairs are strengthening or weakening
              </p>
            </div>
          </div>
          <div class="level-right">
            <button
              class="button is-small is-light"
              :class="{ 'is-loading': loading }"
              @click="refresh"
            >
              Refresh
            </button>
          </div>
        </div>

        <p v-if="error" class="notification is-danger is-light">{{ error }}</p>

        <!-- Toolbar -->
        <div class="toolbar mb-4">
          <div class="chips">
            <button
              class="chip"
              :class="{ 'is-active': activeCurrency === '' }"
              @click="activeCurrency = ''"
            >
              All pairs
            </button>
            <button
              v-for="ccy in availableCurrencies"
              :key="ccy"
              class="chip"
              :class="{ 'is-active': activeCurrency === ccy }"
              @click="activeCurrency = ccy"
            >
              {{ ccy }}
            </button>
          </div>

          <div class="range-selector">
            <label class="range-label">Range</label>
            <select v-model="activeRange" class="select-input">
              <option value="7">Last 7 days</option>
              <option value="30">Last 30 days</option>
              <option value="90">Last 90 days</option>
              <option value="0">All time</option>
            </select>
          </div>
        </div>

        <!-- Pair selector -->
        <div v-if="availablePairs.length" class="asset-selector mb-5">
          <button
            v-for="p in availablePairs"
            :key="p.symbol"
            class="asset-toggle"
            :class="{ 'is-on': selectedSymbols.has(p.symbol) }"
            :style="{ '--toggle-color': colorFor(p.symbol) }"
            @click="togglePair(p.symbol)"
          >
            <span class="dot" />
            {{ p.symbol }}
          </button>
          <button class="asset-toggle is-ghost" @click="selectMajors">Majors only</button>
          <button class="asset-toggle is-ghost" @click="selectAll">Select all</button>
          <button class="asset-toggle is-ghost" @click="clearAll">Clear</button>
        </div>

        <!-- Chart -->
        <div v-if="loading && !series.length" class="has-text-grey">Loading history…</div>

        <div v-else-if="!filteredPairs.length || !hasAnyHistory" class="box has-text-centered has-text-grey">
          No pair score history yet.
          <p class="is-size-7 mt-2">
            Run <code class="inline">go run ./backend/worker/cmd/score --apply</code> on
            multiple days to build up history.
          </p>
        </div>

        <div v-else class="chart-card">
          <apexchart
            type="line"
            height="520"
            :options="chartOptions"
            :series="series"
          />
        </div>

        <!-- Latest snapshot table -->
        <div v-if="filteredPairs.length" class="latest-section mt-6">
          <h2 class="title is-5 mb-3">Latest Differentials</h2>
          <table class="table is-fullwidth is-hoverable scores-table">
            <thead>
              <tr>
                <th>Pair</th>
                <th class="has-text-right">Base</th>
                <th class="has-text-right">Quote</th>
                <th class="has-text-right">Differential</th>
                <th>Signal</th>
                <th>Points</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="p in sortedByLatest" :key="p.symbol">
                <td>
                  <span class="asset-code">{{ p.symbol }}</span>
                </td>
                <td class="has-text-right num">
                  <span :class="scoreColor(latestPoint(p)?.base_score)">
                    {{ formatSigned(latestPoint(p)?.base_score) }}
                  </span>
                  <span class="ccy-note">{{ p.base_currency }}</span>
                </td>
                <td class="has-text-right num">
                  <span :class="scoreColor(latestPoint(p)?.quote_score)">
                    {{ formatSigned(latestPoint(p)?.quote_score) }}
                  </span>
                  <span class="ccy-note">{{ p.quote_currency }}</span>
                </td>
                <td class="has-text-right">
                  <span class="score-value" :class="scoreColor(latestPoint(p)?.differential)">
                    {{ formatSigned(latestPoint(p)?.differential) }}
                  </span>
                </td>
                <td>
                  <span
                    class="bucket-tag"
                    :class="bucketClass(latestPoint(p)?.bucket)"
                  >
                    {{ bucketLabel(latestPoint(p)?.bucket) }}
                  </span>
                </td>
                <td class="has-text-grey is-size-7">{{ p.history.length }}</td>
              </tr>
            </tbody>
          </table>
        </div>

      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import AppNavbar from '../components/Navigation.vue'
import VueApexCharts from 'vue3-apexcharts'
import { getPairScoreHistory } from '@/api/market'
import type { PairScoreHistory, PairHistoryPoint, PairBucket } from '@/types/market'

const apexchart = VueApexCharts

const MAJORS = ['EURUSD', 'GBPUSD', 'USDJPY', 'USDCHF', 'USDCAD', 'AUDUSD', 'NZDUSD']

// ---------- State ----------

const allPairs = ref<PairScoreHistory[]>([])
const loading = ref(false)
const error = ref('')

const activeCurrency = ref<string>('')
const activeRange = ref<string>('30')

const selectedSymbols = ref<Set<string>>(new Set())

// ---------- Derived ----------

const availableCurrencies = computed(() => {
  const set = new Set<string>()
  allPairs.value.forEach((p) => {
    set.add(p.base_currency)
    set.add(p.quote_currency)
  })
  return Array.from(set).sort()
})

const availablePairs = computed(() => {
  if (!activeCurrency.value) return allPairs.value
  return allPairs.value.filter(
    (p) =>
      p.base_currency === activeCurrency.value ||
      p.quote_currency === activeCurrency.value,
  )
})

const filteredPairs = computed(() =>
  availablePairs.value.filter((p) => selectedSymbols.value.has(p.symbol)),
)

const hasAnyHistory = computed(() =>
  allPairs.value.some((p) => p.history.length > 0),
)

// ---------- Colors ----------

const PALETTE = [
  '#4f8cf7', '#4ade80', '#facc15', '#f87171', '#c084fc',
  '#22d3ee', '#fb923c', '#a3e635', '#f472b6', '#fcd34d',
  '#38bdf8', '#e879f9', '#fbbf24', '#818cf8', '#34d399',
]

function colorFor(symbol: string): string {
  let hash = 0
  for (let i = 0; i < symbol.length; i++) {
    hash = symbol.charCodeAt(i) + ((hash << 5) - hash)
  }
  return PALETTE[Math.abs(hash) % PALETTE.length]
}

// ---------- Chart series ----------

const series = computed(() =>
  filteredPairs.value.map((pair) => ({
    name: pair.symbol,
    data: pair.history.map((p, i) => ({
      x: `${i + 1}`,
      y: p.differential,
      base: p.base_score,
      quote: p.quote_score,
      bucket: p.bucket,
    })),
  })),
)

const chartOptions = computed(() => ({
  chart: {
    type: 'line' as const,
    background: 'transparent',
    toolbar: { show: true, tools: { download: false } },
    zoom: { enabled: false },
    animations: { enabled: true, speed: 400 },
  },
  colors: filteredPairs.value.map((p) => colorFor(p.symbol)),
  stroke: { curve: 'smooth' as const, width: 2 },
  markers: { size: 3, hover: { size: 6 } },
  grid: {
    borderColor: '#2c3038',
    strokeDashArray: 3,
    xaxis: { lines: { show: false } },
  },
  xaxis: {
    type: 'category' as const,
    title: {
      text: 'Snapshot #',
      style: { color: '#8b909a', fontSize: '11px', fontWeight: 500 },
    },
    labels: { style: { colors: '#8b909a', fontSize: '11px' } },
    axisBorder: { color: '#2c3038' },
    axisTicks: { color: '#2c3038' },
  },
  yaxis: {
    min: -200,
    max: 200,
    tickAmount: 8,
    labels: {
      style: { colors: '#8b909a', fontSize: '11px' },
      formatter: (v: number) => (v >= 0 ? `+${v.toFixed(0)}` : v.toFixed(0)),
    },
  },
  annotations: {
    yaxis: [
      { y: 0,  borderColor: '#3f4451', strokeDashArray: 0, label: { text: '', borderWidth: 0 } },
      { y: 60, borderColor: '#4ade80', strokeDashArray: 4, opacity: 0.35,
        label: { text: '+60', style: { background: 'transparent', color: '#4ade80', fontSize: '10px' } } },
      { y: -60, borderColor: '#f87171', strokeDashArray: 4, opacity: 0.35,
        label: { text: '-60', style: { background: 'transparent', color: '#f87171', fontSize: '10px' } } },
    ],
  },
  legend: {
    show: true,
    position: 'top' as const,
    horizontalAlign: 'left' as const,
    labels: { colors: '#e6e8eb' },
    markers: { size: 5 },
    itemMargin: { horizontal: 8, vertical: 4 },
  },
  tooltip: {
    theme: 'dark' as const,
    custom: ({ dataPointIndex, seriesIndex, w }: any) => {
      const point = w.config.series[seriesIndex].data[dataPointIndex]
      const name = w.config.series[seriesIndex].name
      const diffStr = point.y >= 0 ? `+${point.y.toFixed(2)}` : point.y.toFixed(2)
      const baseStr = point.base >= 0 ? `+${point.base.toFixed(2)}` : point.base.toFixed(2)
      const quoteStr = point.quote >= 0 ? `+${point.quote.toFixed(2)}` : point.quote.toFixed(2)
      return `
        <div style="padding: 10px; font-family: -apple-system, sans-serif; font-size: 12px;">
          <div style="font-weight: 600; margin-bottom: 6px; color: #fff;">${name} · Snapshot ${point.x}</div>
          <div style="display: flex; justify-content: space-between; gap: 16px;">
            <span style="color: #8b909a;">Differential</span>
            <strong style="color: ${point.y >= 0 ? '#4ade80' : '#f87171'};">${diffStr}</strong>
          </div>
          <div style="display: flex; justify-content: space-between; gap: 16px; margin-top: 3px; color: #8b909a; font-size: 11px;">
            <span>Base / Quote</span>
            <span>${baseStr} / ${quoteStr}</span>
          </div>
        </div>
      `
    },
  },
  noData: { text: 'No pairs selected' },
}))

// ---------- Latest ----------

const sortedByLatest = computed(() =>
  [...filteredPairs.value].sort(
    (a, b) => (latestPoint(b)?.differential ?? -999) - (latestPoint(a)?.differential ?? -999),
  ),
)

function latestPoint(p: PairScoreHistory): PairHistoryPoint | null {
  if (!p.history.length) return null
  return p.history[p.history.length - 1]
}

// ---------- Data loading ----------

async function refresh() {
  loading.value = true
  error.value = ''
  try {
    const days = activeRange.value === '0' ? undefined : Number(activeRange.value)
    const data = await getPairScoreHistory(days)
    allPairs.value = data

    if (selectedSymbols.value.size === 0) {
      // First load — select majors if present, else first 5
      const presentMajors = data.filter((p) => MAJORS.includes(p.symbol)).map((p) => p.symbol)
      const initial = presentMajors.length > 0 ? presentMajors : data.slice(0, 5).map((p) => p.symbol)
      selectedSymbols.value = new Set(initial)
    } else {
      const existing = new Set(data.map((p) => p.symbol))
      selectedSymbols.value.forEach((s) => {
        if (!existing.has(s)) selectedSymbols.value.delete(s)
      })
      selectedSymbols.value = new Set(selectedSymbols.value)
    }
  } catch (e: any) {
    error.value = e?.response?.data?.error ?? e?.message ?? 'Failed to load pair history'
  } finally {
    loading.value = false
  }
}

function togglePair(symbol: string) {
  if (selectedSymbols.value.has(symbol)) selectedSymbols.value.delete(symbol)
  else selectedSymbols.value.add(symbol)
  selectedSymbols.value = new Set(selectedSymbols.value)
}

function selectAll() {
  selectedSymbols.value = new Set(availablePairs.value.map((p) => p.symbol))
}

function selectMajors() {
  const present = availablePairs.value.filter((p) => MAJORS.includes(p.symbol)).map((p) => p.symbol)
  selectedSymbols.value = new Set(present)
}

function clearAll() {
  selectedSymbols.value = new Set()
}

onMounted(refresh)

// ---------- Helpers ----------

function formatSigned(v: number | null | undefined): string {
  if (v == null) return '—'
  return (v >= 0 ? '+' : '') + v.toFixed(2)
}

function scoreColor(v: number | null | undefined): string {
  if (v == null) return ''
  if (v >= 60) return 'col-very-bull'
  if (v > 0) return 'col-bull'
  if (v > -60) return 'col-bear'
  return 'col-very-bear'
}

function bucketClass(b: PairBucket | undefined): string {
  if (!b) return ''
  return {
    VERY_BULLISH: 'bucket-very-bull',
    BULLISH: 'bucket-bull',
    NEUTRAL: 'bucket-neutral',
    BEARISH: 'bucket-bear',
    VERY_BEARISH: 'bucket-very-bear',
  }[b]
}

function bucketLabel(b: PairBucket | undefined): string {
  if (!b) return '—'
  return {
    VERY_BULLISH: 'Very Bullish',
    BULLISH: 'Bullish',
    NEUTRAL: 'Neutral',
    BEARISH: 'Bearish',
    VERY_BEARISH: 'Very Bearish',
  }[b]
}
</script>

<style lang="scss" scoped>
/* Same styles as AssetHistoryView + a couple of pair-specific additions */

.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  flex-wrap: wrap;
}

.chips { display: flex; gap: 0.4rem; flex-wrap: wrap; }

.chip {
  padding: 0.35rem 0.75rem;
  border: 1px solid var(--border);
  border-radius: 999px;
  background: transparent;
  color: var(--text-muted);
  font-size: 0.8125rem;
  font-family: var(--font);
  cursor: pointer;
  transition: background 0.15s, color 0.15s, border-color 0.15s;

  &:hover { color: var(--text); border-color: var(--text-muted); }
  &.is-active { color: #fff; background: var(--accent); border-color: var(--accent); }
}

.range-selector { display: flex; align-items: center; gap: 0.5rem; }
.range-label { font-size: 0.8125rem; color: var(--text-muted); }

.select-input {
  padding: 0.35rem 0.6rem;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: var(--surface-2);
  color: var(--text);
  font-family: var(--font);
  font-size: 0.8125rem;
  cursor: pointer;
}

.asset-selector { display: flex; flex-wrap: wrap; gap: 0.4rem; }

.asset-toggle {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  padding: 0.3rem 0.65rem;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: transparent;
  color: var(--text-muted);
  font-size: 0.75rem;
  font-family: 'SF Mono', Menlo, Consolas, monospace;
  cursor: pointer;
  transition: all 0.15s;

  .dot { display: inline-block; width: 8px; height: 8px; border-radius: 50%; background: var(--toggle-color, #555); opacity: 0.3; }
  &:hover { border-color: var(--text-muted); }
  &.is-on { color: var(--text); border-color: var(--toggle-color); background: rgba(255,255,255,0.03); .dot { opacity: 1; } }
  &.is-ghost { font-family: var(--font); color: var(--text-muted); border-style: dashed; &:hover { color: var(--text); } }
}

.chart-card {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 1rem;
}

.scores-table {
  background: transparent;
  th { color: var(--text-muted); font-size: 0.75rem; font-weight: 500; text-transform: uppercase; letter-spacing: 0.05em; border-color: var(--border); }
  td { border-color: var(--border); vertical-align: middle; }
}

.asset-code {
  font-family: 'SF Mono', Menlo, Consolas, monospace;
  font-weight: 600;
}

.num { font-family: 'SF Mono', Menlo, Consolas, monospace; }

.ccy-note {
  display: block;
  font-size: 0.6875rem;
  color: var(--text-muted);
  margin-top: 2px;
  letter-spacing: 0.05em;
}

.score-value {
  font-family: 'SF Mono', Menlo, Consolas, monospace;
  font-weight: 600;
  font-size: 0.9375rem;
}

.bucket-tag {
  display: inline-block;
  padding: 3px 9px;
  border-radius: 6px;
  font-size: 0.75rem;
  font-weight: 500;

  &.bucket-very-bull { background: rgba(34,197,94,0.18);  color: #4ade80; }
  &.bucket-bull      { background: rgba(34,197,94,0.10);  color: #86efac; }
  &.bucket-neutral   { background: rgba(139,144,154,0.15); color: #8b909a; }
  &.bucket-bear      { background: rgba(249,115,22,0.12); color: #fb923c; }
  &.bucket-very-bear { background: rgba(239,68,68,0.18);  color: #f87171; }
}

.col-very-bull { color: #4ade80; }
.col-bull      { color: #86efac; }
.col-bear      { color: #fb923c; }
.col-very-bear { color: #f87171; }
</style>
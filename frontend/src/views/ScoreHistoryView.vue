<template>
  <div>
    <AppNavbar />

    <section class="section">
      <div class="container is-max-widescreen">

        <div class="level mb-5">
          <div class="level-left">
            <div>
              <h1 class="title is-3 mb-1">Score History</h1>
              <p class="subtitle is-6 has-text-grey mb-0">
                Composite score over time — see whether assets are improving or deteriorating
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
              v-for="f in classFilters"
              :key="f.key"
              class="chip"
              :class="{ 'is-active': activeClass === f.key }"
              @click="activeClass = f.key"
            >
              {{ f.label }}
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

        <!-- Asset selector -->
        <div v-if="availableAssets.length" class="asset-selector mb-5">
          <button
            v-for="a in availableAssets"
            :key="a.code"
            class="asset-toggle"
            :class="{ 'is-on': selectedCodes.has(a.code) }"
            :style="{ '--toggle-color': colorFor(a.code) }"
            @click="toggleAsset(a.code)"
          >
            <span class="dot" />
            {{ a.code }}
          </button>
          <button class="asset-toggle is-ghost" @click="selectAll">Select all</button>
          <button class="asset-toggle is-ghost" @click="clearAll">Clear</button>
        </div>

        <!-- Chart -->
        <div v-if="loading && !series.length" class="has-text-grey">Loading history…</div>

        <div v-else-if="!filteredAssets.length || !hasAnyHistory" class="box has-text-centered has-text-grey">
          No score history yet.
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
        <div v-if="filteredAssets.length" class="latest-section mt-6">
          <h2 class="title is-5 mb-3">Latest Scores</h2>
          <table class="table is-fullwidth is-hoverable scores-table">
            <thead>
              <tr>
                <th>Asset</th>
                <th>Class</th>
                <th class="has-text-right">Score</th>
                <th>Signal</th>
                <th>Points</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="a in sortedByLatest" :key="a.code">
                <td>
                  <span class="asset-code">{{ a.code }}</span>
                  <span class="asset-name">{{ a.name }}</span>
                </td>
                <td>
                  <span class="class-tag" :class="`class-${a.category}`">
                    {{ a.category }}
                  </span>
                </td>
                <td class="has-text-right">
                  <span class="score-value" :class="scoreColor(latestScore(a))">
                    {{ formatSigned(latestScore(a)) }}
                  </span>
                </td>
                <td>
                  <span class="bucket-tag" :class="bucketClass(latestBucket(a))">
                    {{ bucketLabel(latestBucket(a)) }}
                  </span>
                </td>
                <td class="has-text-grey is-size-7">
                  {{ a.history.length }}
                </td>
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
import { getScoreHistory } from '@/api/market'
import type { AssetScoreHistory, Bucket } from '@/types/market'

const apexchart = VueApexCharts

// ---------- State ----------

const allAssets = ref<AssetScoreHistory[]>([])
const loading = ref(false)
const error = ref('')

type ClassKey = 'all' | 'currency' | 'metal' | 'index'
const activeClass = ref<ClassKey>('all')
const classFilters: { key: ClassKey; label: string }[] = [
  { key: 'all', label: 'All' },
  { key: 'currency', label: 'Currencies' },
  { key: 'metal', label: 'Metals' },
  { key: 'index', label: 'Indices' },
]

const activeRange = ref<string>('30')

const selectedCodes = ref<Set<string>>(new Set())

// ---------- Derived ----------

const availableAssets = computed(() => {
  if (activeClass.value === 'all') return allAssets.value
  return allAssets.value.filter((a) => a.category === activeClass.value)
})

const filteredAssets = computed(() => {
  return availableAssets.value.filter((a) => selectedCodes.value.has(a.code))
})

const hasAnyHistory = computed(() =>
  allAssets.value.some((a) => a.history.length > 0),
)

// ---------- Colors (deterministic per asset code) ----------

const PALETTE = [
  '#4f8cf7', '#4ade80', '#facc15', '#f87171', '#c084fc',
  '#22d3ee', '#fb923c', '#a3e635', '#f472b6', '#fcd34d',
  '#38bdf8', '#e879f9', '#fbbf24', '#818cf8', '#34d399',
]

function colorFor(code: string): string {
  let hash = 0
  for (let i = 0; i < code.length; i++) {
    hash = code.charCodeAt(i) + ((hash << 5) - hash)
  }
  return PALETTE[Math.abs(hash) % PALETTE.length]
}

// ---------- Chart series ----------

const series = computed(() => {
  return filteredAssets.value.map((asset) => ({
    name: asset.code,
    data: asset.history.map((p, i) => ({ 
      x: p.scored_at,
      y: p.composite_score,
    })),
  }))
})

const chartOptions = computed(() => ({
  chart: {
    type: 'line' as const,
    background: 'transparent',
    toolbar: { show: true, tools: { download: false } },
    zoom: { enabled: true, type: 'x' as const },
    animations: { enabled: true, speed: 400 },
  },
  colors: filteredAssets.value.map((a) => colorFor(a.code)),
  stroke: {
    curve: 'smooth' as const,
    width: 2,
  },
  markers: {
    size: 3,
    hover: { size: 6 },
  },
  grid: {
    borderColor: '#2c3038',
    strokeDashArray: 3,
    xaxis: { lines: { show: false } },
  },
  xaxis: {
    type: 'datetime' as const,
    labels: {
      style: { colors: '#8b909a', fontSize: '11px' },
      datetimeUTC: true,
    },
    axisBorder: { color: '#2c3038' },
    axisTicks: { color: '#2c3038' },
  },
  yaxis: {
    min: -100,
    max: 100,
    tickAmount: 8,
    labels: {
      style: { colors: '#8b909a', fontSize: '11px' },
      formatter: (v: number) => (v >= 0 ? `+${v.toFixed(0)}` : v.toFixed(0)),
    },
  },
  annotations: {
    yaxis: [
      { y: 0,   borderColor: '#3f4451', strokeDashArray: 0, label: { text: '', borderWidth: 0 } },
      { y: 60,  borderColor: '#4ade80', strokeDashArray: 4, opacity: 0.4,
        label: { text: 'Very Bullish (60)', style: { background: 'transparent', color: '#4ade80', fontSize: '10px' } } },
      { y: -60, borderColor: '#f87171', strokeDashArray: 4, opacity: 0.4,
        label: { text: 'Very Bearish (-60)', style: { background: 'transparent', color: '#f87171', fontSize: '10px' } } },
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
    x: { format: 'dd MMM yyyy' },
    y: { formatter: (v: number) => (v >= 0 ? `+${v.toFixed(2)}` : v.toFixed(2)) },
  },
  noData: { text: 'No data for selected assets' },
}))

// ---------- Latest snapshot ----------

const sortedByLatest = computed(() => {
  return [...filteredAssets.value].sort(
    (a, b) => (latestScore(b) ?? -999) - (latestScore(a) ?? -999),
  )
})

function latestScore(a: AssetScoreHistory): number | null {
  if (!a.history.length) return null
  return a.history[a.history.length - 1].composite_score
}

function latestBucket(a: AssetScoreHistory): Bucket {
  if (!a.history.length) return 'BEARISH'
  return a.history[a.history.length - 1].bucket
}

// ---------- Data loading ----------

async function refresh() {
  loading.value = true
  error.value = ''
  try {
    const days = activeRange.value === '0' ? undefined : Number(activeRange.value)
    const data = await getScoreHistory(days)
    allAssets.value = data

    // Select all on first load; preserve selection on refresh
    if (selectedCodes.value.size === 0) {
      data.forEach((a) => selectedCodes.value.add(a.code))
    } else {
      const existing = new Set(data.map((a) => a.code))
      selectedCodes.value.forEach((c) => {
        if (!existing.has(c)) selectedCodes.value.delete(c)
      })
    }
  } catch (e: any) {
    error.value = e?.response?.data?.error ?? e?.message ?? 'Failed to load history'
  } finally {
    loading.value = false
  }
}

function toggleAsset(code: string) {
  if (selectedCodes.value.has(code)) {
    selectedCodes.value.delete(code)
  } else {
    selectedCodes.value.add(code)
  }
  // Vue needs a new Set reference to trigger reactivity
  selectedCodes.value = new Set(selectedCodes.value)
}

function selectAll() {
  selectedCodes.value = new Set(availableAssets.value.map((a) => a.code))
}

function clearAll() {
  selectedCodes.value = new Set()
}

onMounted(refresh)

// ---------- Formatting helpers ----------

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

function bucketClass(b: Bucket): string {
  return {
    VERY_BULLISH: 'bucket-very-bull',
    BULLISH: 'bucket-bull',
    BEARISH: 'bucket-bear',
    VERY_BEARISH: 'bucket-very-bear',
  }[b]
}

function bucketLabel(b: Bucket): string {
  return {
    VERY_BULLISH: 'Very Bullish',
    BULLISH: 'Bullish',
    BEARISH: 'Bearish',
    VERY_BEARISH: 'Very Bearish',
  }[b]
}
</script>

<style lang="scss" scoped>
/* Toolbar */
.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  flex-wrap: wrap;
}

.chips {
  display: flex;
  gap: 0.4rem;
  flex-wrap: wrap;
}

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
  &.is-active {
    color: #fff;
    background: var(--accent);
    border-color: var(--accent);
  }
}

.range-selector {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.range-label {
  font-size: 0.8125rem;
  color: var(--text-muted);
}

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

/* Asset selector */
.asset-selector {
  display: flex;
  flex-wrap: wrap;
  gap: 0.4rem;
}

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

  .dot {
    display: inline-block;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--toggle-color, #555);
    opacity: 0.3;
  }

  &:hover { border-color: var(--text-muted); }

  &.is-on {
    color: var(--text);
    border-color: var(--toggle-color);
    background: rgba(255, 255, 255, 0.03);
    .dot { opacity: 1; }
  }

  &.is-ghost {
    font-family: var(--font);
    color: var(--text-muted);
    border-style: dashed;
    &:hover { color: var(--text); }
  }
}

/* Chart card */
.chart-card {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 10px;
  padding: 1rem;
}

/* Latest table */
.scores-table {
  background: transparent;

  th {
    color: var(--text-muted);
    font-size: 0.75rem;
    font-weight: 500;
    text-transform: uppercase;
    letter-spacing: 0.05em;
    border-color: var(--border);
  }

  td { border-color: var(--border); vertical-align: middle; }
}

.asset-code {
  font-family: 'SF Mono', Menlo, Consolas, monospace;
  font-weight: 600;
}

.asset-name {
  margin-left: 0.5rem;
  color: var(--text-muted);
  font-size: 0.8125rem;
}

.class-tag {
  display: inline-block;
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 0.6875rem;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  font-weight: 500;

  &.class-currency { background: rgba(79, 140, 247, 0.15); color: #7baaf8; }
  &.class-metal    { background: rgba(234, 179, 8, 0.15);   color: #facc15; }
  &.class-index    { background: rgba(168, 85, 247, 0.15); color: #c084fc; }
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

  &.bucket-very-bull { background: rgba(34, 197, 94, 0.18);  color: #4ade80; }
  &.bucket-bull      { background: rgba(34, 197, 94, 0.10);  color: #86efac; }
  &.bucket-bear      { background: rgba(249, 115, 22, 0.12); color: #fb923c; }
  &.bucket-very-bear { background: rgba(239, 68, 68, 0.18);  color: #f87171; }
}

.col-very-bull { color: #4ade80; }
.col-bull      { color: #86efac; }
.col-bear      { color: #fb923c; }
.col-very-bear { color: #f87171; }
</style>
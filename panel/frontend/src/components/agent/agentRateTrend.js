// A card holds only its current run of measurements. List refreshes often
// replay the same timestamp, so neither renders nor poll ticks are samples.
const MAX_SAMPLES = 30
const MAX_AGE_MS = 300_000

function readRate(value) {
  if (value == null || value === '') return null
  const n = Number(value)
  return Number.isFinite(n) && n >= 0 ? n : null
}

export function nextRateSamples(previous, network) {
  const time = Date.parse(network?.rate_calculated_at)
  const rx = readRate(network?.rx_bytes_per_second)
  const tx = readRate(network?.tx_bytes_per_second)
  if (!Number.isFinite(time) || network.rate_available === false || rx == null || tx == null) return []
  const sample = { time, rx, tx }
  const last = previous.at(-1)
  if (!last) return [sample]
  if (time <= last.time) return previous
  const interval = Number(network.rate_window_seconds) || 0
  if (time - last.time > Math.max(15_000, interval * 2500)) return [sample]
  return [...previous.filter(point => time - point.time <= MAX_AGE_MS), sample].slice(-MAX_SAMPLES)
}

export function ratePaths(samples) {
  if (samples.length < 2) return null
  const start = samples[0].time
  const duration = samples.at(-1).time - start
  const peakRx = Math.max(...samples.map(point => point.rx))
  const peakTx = Math.max(...samples.map(point => point.tx))
  const scale = Math.max(peakRx, peakTx, 1)
  function points(direction) {
    return samples.map(point => {
      const x = 1 + 88 * (point.time - start) / duration
      const y = 22 - 20 * point[direction] / scale
      return x.toFixed(1) + ',' + y.toFixed(1)
    }).join(' ')
  }
  return { rx: points('rx'), tx: points('tx'), peakRx, peakTx, seconds: Math.max(1, Math.round(duration / 1000)) }
}

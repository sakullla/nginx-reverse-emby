// Only catalog and inventory reads opt into the longer deadline.
export function catalogReadOptions(signal) {
  return { timeout: 60_000, signal }
}

// The control plane allows five minutes for package resolution. Leave
// another minute for the request, the mutation and the response.
export const packageRequest = { timeout: 6 * 60_000 }

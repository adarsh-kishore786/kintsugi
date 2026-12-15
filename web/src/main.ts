type Stats = {
  total: number
  passed: number
  failed: number
  updated: string
}

const app = document.querySelector<HTMLDivElement>("#app")!

function render(s: Stats): void {
  app.innerHTML = `
    <div class="grid">
      <div class="card"><b>${s.total}</b><span>schedules</span></div>
      <div class="card ok"><b>${s.passed}</b><span>passed</span></div>
      <div class="card bad"><b>${s.failed}</b><span>failed</span></div>
    </div>
    <p class="muted" style="margin-top:1.5rem">updated ${s.updated}</p>
  `
}

async function poll(): Promise<void> {
  try {
    const res = await fetch("/api/stats")
    render((await res.json()) as Stats)
  } catch {
    app.textContent = "core is not reachable"
  }
}

poll()
setInterval(poll, 2000)

const events = new EventSource("/api/events")
events.onmessage = (event) => render(JSON.parse(event.data) as Stats)

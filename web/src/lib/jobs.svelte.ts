// The job being watched: actions start a job, the JobDialog follows it to the end.
import { api } from './api'

export type Step = { title: string; detail: string }
export type Event = { step: number; total: number; title: string; status: string; message?: string }
export type Job = { id: string; title: string; status: string; steps: Step[]; events: Event[] | null; user: string; start: string; end?: string;
  result?: { ok: boolean; error?: string; failedStep?: string; rollbackErrors?: string[]; notes?: string[] } }

export const watching = $state<{ job: Job | null; onDone: (() => void) | null }>({ job: null, onDone: null })

export async function follow(start: Promise<Job>, onDone?: () => void) {
  const job = await start
  watching.job = job
  watching.onDone = onDone || null
  while (watching.job && watching.job.id === job.id && watching.job.status === 'running') {
    await new Promise(r => setTimeout(r, 450))
    try { watching.job = await api<Job>('GET', '/jobs/' + job.id) } catch { /* keep polling */ }
  }
  if (watching.onDone) watching.onDone()
}

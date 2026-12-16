import assert from 'node:assert/strict'
import { resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { setTimeout as sleep } from 'node:timers/promises'

const [, , url, plugin] = process.argv
const load = name => import(pathToFileURL(resolve(plugin, 'src', name + '.ts')))
const { fetchQuota } = await load('client')
const { defaults, formatStatus } = await load('status')
const read = key => fetchQuota(url, key, AbortSignal.timeout(3000))
for (const mode of ['aggregate', 'anonymous', 'aliases', 'detailed']) {
  const key = process.env['DEMO_' + mode.toUpperCase()]
  let response
  for (let retry = 0; ; retry++) {
    try { response = await read(key); break }
    catch (e) {
      if (e.status !== 503 || retry >= 50) throw e
      await sleep(100)
    }
  }
  assert.equal(response.mode, mode)
  const { items } = response
  assert.deepEqual(items.map(i => i.remaining_percent), mode === 'aggregate' ? [50] : [80,20])
  assert.ok(items.every(i => i.state === 'fresh' && i.window_seconds === 604800))
  const status = formatStatus(response, defaults)
  if (mode === 'aggregate') assert.match(status.text, /50%/)
  else {
    assert.deepEqual(items.map(i => i.label), mode === 'anonymous' ? ['A','B'] : ['Blue','Red'])
    const filter = {...defaults, account: items[0].label}
    assert.match(formatStatus(response, filter).text, /80%/)
    assert.match(formatStatus(response, {...filter, used:true}).text, /20%/)
  }
  const raw = await fetch(url + '/v1/quota', {headers:{Authorization:'Bearer ' + key}})
  assert.equal(raw.headers.get('cache-control'), 'no-store')
  const payload = await raw.text()
  assert.doesNotMatch(payload, /account_key|auth_index|selector_env|hidden|alpha|beta/)
  if (mode !== 'detailed') assert.doesNotMatch(payload, /@|Alex|Robin/)
  else assert.match(payload, /alex@example\.invalid/)
  if (['aggregate','anonymous'].includes(mode)) assert.doesNotMatch(payload, /Blue|Red|"plan"/)
  console.log(mode, status.text, 'OK')
}
await assert.rejects(read('unknown-demo-key'), {status:401})
console.log('Unrecognized demo key rejected · OK')

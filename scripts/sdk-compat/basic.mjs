// Reproduce el error "text part 0 not found" contra el proxy local con los dos SDK habituales.
import { readFileSync } from 'node:fs';
import { streamText } from 'ai';
import { createAnthropic } from '@ai-sdk/anthropic';
import Anthropic from '@anthropic-ai/sdk';

const BASE = process.env.PROXY_URL || 'http://localhost:8081';
const KEY = readFileSync(process.env.TOKEN_FILE, 'utf8').trim();
const PROMPT = 'Responde solo: pong';

async function viaAiSdk() {
  const anthropic = createAnthropic({ baseURL: `${BASE}/v1`, apiKey: KEY });
  const result = streamText({
    model: anthropic('claude-sonnet-4-5'),
    prompt: PROMPT,
    maxOutputTokens: 40,
    onError: () => {},
  });
  let text = '';
  const errors = [];
  const kinds = [];
  for await (const part of result.fullStream) {
    kinds.push(part.type);
    if (part.type === 'text-delta') text += part.text ?? part.delta ?? '';
    if (part.type === 'error') { errors.push(String(part.error?.message || part.error)); console.log('  stream error ->', errors.at(-1)); }
  }
  console.log('  partes:', kinds.join(','));
  console.log('  texto :', JSON.stringify(text));
  if (errors.length) throw new Error(`${errors.length} error(es) de stream: ${errors[0]}`);
  return text;
}

async function viaAnthropicSdk() {
  const client = new Anthropic({ baseURL: BASE, apiKey: KEY });
  const stream = client.messages.stream({
    model: 'claude-sonnet-4-5', max_tokens: 40,
    messages: [{ role: 'user', content: PROMPT }],
  });
  const events = [];
  stream.on('streamEvent', (e) => events.push(e.type));
  const msg = await stream.finalMessage();
  console.log('  eventos:', events.join(','));
  console.log('  texto  :', JSON.stringify(msg.content?.[0]?.text), '| usage:', JSON.stringify(msg.usage));
}

for (const [name, fn] of [['AI SDK (@ai-sdk/anthropic)', viaAiSdk], ['SDK oficial (@anthropic-ai/sdk)', viaAnthropicSdk]]) {
  console.log(`\n== ${name}`);
  try { await fn(); console.log('  RESULTADO: OK'); }
  catch (e) { console.log('  RESULTADO: FALLO ->', String(e?.message || e)); process.exitCode = 1; }
}

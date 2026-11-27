// Prueba de tool use NATIVO (lo que envian las versiones recientes de Cline):
// el cliente manda `tools` y espera bloques tool_use en la respuesta, no XML en el texto.
import { readFileSync } from 'node:fs';
import { streamText, tool, jsonSchema } from 'ai';
import { createAnthropic } from '@ai-sdk/anthropic';
import Anthropic from '@anthropic-ai/sdk';

const BASE = process.env.PROXY_URL || 'http://localhost:8081';
const KEY = readFileSync(process.env.TOKEN_FILE, 'utf8').trim();
const TOOL = 'jira-demanda__searchJiraIssuesUsingJql';
const SCHEMA = {
  type: 'object',
  properties: { cloudId: { type: 'string' }, jql: { type: 'string' }, maxResults: { type: 'number' } },
  required: ['cloudId', 'jql'],
};
const ASK = 'Busca las incidencias asignadas a "Adrián Pérez" en https://demanda.atlassian.net. Usa la herramienta jira-demanda__searchJiraIssuesUsingJql y despues resume el resultado.';
const RESULT = '{"issues":[{"key":"DEM-1","summary":"Prueba"}],"total":1}';
let failures = 0;
const check = (ok, msg) => { console.log(`  [${ok ? 'OK' : 'FALLO'}] ${msg}`); if (!ok) failures++; };

async function nativeSdk() {
  console.log('\n== SDK oficial: tool use nativo (2 turnos)');
  const client = new Anthropic({ baseURL: BASE, apiKey: KEY });
  const tools = [{ name: TOOL, description: 'Busca incidencias en Jira con JQL', input_schema: SCHEMA }];
  const messages = [{ role: 'user', content: ASK }];

  const first = await client.messages.stream({ model: 'claude-sonnet-4-5', max_tokens: 300, tools, messages }).finalMessage();
  const use = first.content.find((b) => b.type === 'tool_use');
  check(first.stop_reason === 'tool_use', `stop_reason=${first.stop_reason}`);
  check(!!use, `bloque tool_use presente (${first.content.map((b) => b.type).join(',')})`);
  check(use?.name === TOOL, `nombre de herramienta intacto: ${use?.name}`);
  check(typeof use?.input?.jql === 'string' && typeof use?.input?.cloudId === 'string', `input JSON valido: ${JSON.stringify(use?.input)}`);
  check(!first.content.some((b) => b.type === 'text' && /<jira-demanda__|<cloudId>/.test(b.text)), 'sin XML de herramienta en el texto');
  if (!use) return;

  messages.push({ role: 'assistant', content: first.content });
  messages.push({ role: 'user', content: [{ type: 'tool_result', tool_use_id: use.id, content: RESULT }] });
  const second = await client.messages.stream({ model: 'claude-sonnet-4-5', max_tokens: 200, tools, messages }).finalMessage();
  const text = second.content.filter((b) => b.type === 'text').map((b) => b.text).join('');
  check(second.stop_reason === 'end_turn', `segundo turno stop_reason=${second.stop_reason}`);
  check(/DEM-1/.test(text), `el modelo usa el resultado de la herramienta: ${JSON.stringify(text.slice(0, 90))}`);
}

async function aiSdk() {
  console.log('\n== AI SDK: tool-call (como Cline reciente)');
  const anthropic = createAnthropic({ baseURL: `${BASE}/v1`, apiKey: KEY });
  const tools = { [TOOL]: tool({ description: 'Busca incidencias en Jira con JQL', inputSchema: jsonSchema(SCHEMA) }) };
  const errors = [];
  const run = async (messages) => {
    const r = streamText({ model: anthropic('claude-sonnet-4-5'), maxOutputTokens: 300, tools, messages, onError: () => {} });
    const calls = []; let text = '', finish;
    for await (const p of r.fullStream) {
      if (p.type === 'tool-call') calls.push(p);
      if (p.type === 'text-delta') text += p.text ?? p.delta ?? '';
      if (p.type === 'finish') finish = p.finishReason;
      if (p.type === 'error') errors.push(String(p.error?.message || p.error));
    }
    return { calls, text, finish };
  };
  const first = await run([{ role: 'user', content: ASK }]);
  check(errors.length === 0, `sin errores de stream ${errors.length ? JSON.stringify(errors) : ''}`);
  check(first.calls.length === 1 && first.calls[0].toolName === TOOL, `tool-call recibido: ${first.calls.map((c) => c.toolName).join(',') || '(ninguno)'}`);
  check(first.finish === 'tool-calls', `finishReason=${first.finish}`);
  const call = first.calls[0];
  if (!call) return;
  check(typeof call.input?.jql === 'string', `input: ${JSON.stringify(call.input)}`);

  const second = await run([
    { role: 'user', content: ASK },
    { role: 'assistant', content: [{ type: 'tool-call', toolCallId: call.toolCallId, toolName: call.toolName, input: call.input }] },
    { role: 'tool', content: [{ type: 'tool-result', toolCallId: call.toolCallId, toolName: call.toolName, output: { type: 'text', value: RESULT } }] },
  ]);
  check(errors.length === 0, 'sin errores en el segundo turno');
  check(/DEM-1/.test(second.text), `usa el resultado: ${JSON.stringify(second.text.slice(0, 90))}`);
}

for (const fn of [nativeSdk, aiSdk]) {
  try { await fn(); } catch (e) { check(false, `${fn.name}: ${String(e?.message || e).slice(0, 200)}`); }
}
console.log(`\nRESULTADO GLOBAL: ${failures === 0 ? 'OK' : failures + ' FALLO(S)'}`);
process.exit(failures === 0 ? 0 : 1);

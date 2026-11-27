// Pruebas extendidas contra el proxy: respuesta larga, tags XML (formato Cline), cache y error de modelo.
import { readFileSync } from 'node:fs';
import { streamText } from 'ai';
import { createAnthropic } from '@ai-sdk/anthropic';
import Anthropic from '@anthropic-ai/sdk';

const BASE = process.env.PROXY_URL || 'http://localhost:8081';
const KEY = readFileSync(process.env.TOKEN_FILE, 'utf8').trim();
let failures = 0;
const check = (ok, msg) => { console.log(`  [${ok ? 'OK' : 'FALLO'}] ${msg}`); if (!ok) failures++; };

const ai = createAnthropic({ baseURL: `${BASE}/v1`, apiKey: KEY });

async function aiSdk(name, opts, assert) {
  console.log(`\n== AI SDK: ${name}`);
  const errors = [];
  const kinds = [];
  let text = '';
  let usage;
  const result = streamText({ model: ai('claude-sonnet-4-5'), maxOutputTokens: 300, onError: ({ error }) => errors.push(String(error?.message || error)), ...opts });
  for await (const part of result.fullStream) {
    kinds.push(part.type);
    if (part.type === 'text-delta') text += part.text ?? part.delta ?? '';
    if (part.type === 'finish') usage = part.totalUsage ?? part.usage;
    if (part.type === 'error') errors.push(String(part.error?.message || part.error));
  }
  check(errors.length === 0, `sin errores de stream ${errors.length ? JSON.stringify(errors) : ''}`);
  check(kinds.includes('text-start') && kinds.includes('text-end'), 'text-start y text-end presentes');
  assert({ text, kinds, usage });
}

await aiSdk('respuesta larga (muchos deltas)', {
  prompt: 'Cuenta del 1 al 40 separando con comas, sin ningun otro texto.',
}, ({ text, kinds }) => {
  const deltas = kinds.filter((k) => k === 'text-delta').length;
  check(deltas > 3, `varios deltas recibidos (${deltas})`);
  check(/\b40\b/.test(text), 'texto completo recibido (llega hasta 40)');
});

await aiSdk('formato XML estilo Cline', {
  prompt: 'Responde exactamente con este XML y nada mas, sin bloques de codigo: <read_file><path>src/main.go</path></read_file>',
}, ({ text }) => {
  check(text.includes('<read_file>') && text.includes('<path>src/main.go</path>') && text.includes('</read_file>'), `tags XML integros: ${JSON.stringify(text.slice(0, 80))}`);
});

await aiSdk('system prompt + historial de varios turnos', {
  system: 'Eres un asistente conciso.',
  messages: [
    { role: 'user', content: 'Mi numero favorito es 7.' },
    { role: 'assistant', content: 'Entendido, es el 7.' },
    { role: 'user', content: 'Cual es mi numero favorito? Responde solo el numero.' },
  ],
}, ({ text }) => check(/7/.test(text), `recuerda el contexto: ${JSON.stringify(text.trim())}`));

console.log('\n== SDK oficial: stream + finalMessage con usage');
try {
  const client = new Anthropic({ baseURL: BASE, apiKey: KEY });
  const events = [];
  const stream = client.messages.stream({ model: 'claude-sonnet-4-5', max_tokens: 60, messages: [{ role: 'user', content: 'Di hola en una frase corta.' }] });
  stream.on('streamEvent', (e) => events.push(e.type));
  const msg = await stream.finalMessage();
  check(events[0] === 'message_start' && events.at(-1) === 'message_stop', `orden de eventos: ${events[0]} ... ${events.at(-1)}`);
  check(msg.usage.input_tokens > 0 && msg.usage.output_tokens > 0, `usage real: ${JSON.stringify(msg.usage)}`);
  check(msg.stop_reason === 'end_turn', `stop_reason=${msg.stop_reason}`);
  check(msg.content?.[0]?.type === 'text' && msg.content[0].text.length > 0, 'bloque de texto reconstruido');
} catch (e) { check(false, `SDK oficial: ${e.message}`); }

// Nota: el proxy da prioridad a AWS_BEDROCK_MAX_TOKENS sobre el max_tokens de la peticion, asi que no se prueba stop_reason=max_tokens.

console.log(`\nRESULTADO GLOBAL: ${failures === 0 ? 'OK' : failures + ' FALLO(S)'}`);
process.exit(failures === 0 ? 0 : 1);

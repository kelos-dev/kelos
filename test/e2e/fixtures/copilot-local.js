#!/usr/bin/env node

const http = require('node:http');
const {spawn} = require('node:child_process');

// Run the bundled CLI against a local model so CI needs no Copilot account.
const server = http.createServer(async (request, response) => {
  let body = '';
  request.setEncoding('utf8');
  for await (const chunk of request) body += chunk;
  const {messages, model} = JSON.parse(body);
  const prompt = messages.at(-1).content;
  const content = prompt.includes('hello') ? 'copilot: hello' : 'unexpected prompt';
  response.writeHead(200, {'content-type': 'text/event-stream'});
  for (const [delta, finish_reason] of [[{role: 'assistant', content}, null], [{}, 'stop']]) {
    const chunk = {
      id: 'chatcmpl-local', object: 'chat.completion.chunk', created: 1722000000, model,
      choices: [{index: 0, delta, finish_reason}],
    };
    response.write('data: ' + JSON.stringify(chunk) + '\n\n');
  }
  response.end('data: [DONE]\n\n');
});

server.listen(0, '127.0.0.1', () => {
  const cli = spawn('copilot', process.argv.slice(2), {
    stdio: 'inherit',
    env: {
      ...process.env,
      // Skip the fixture directory at the head of PATH.
      PATH: process.env.PATH.split(':').slice(1).join(':'),
      COPILOT_OFFLINE: 'true',
      COPILOT_PROVIDER_BASE_URL: 'http://127.0.0.1:' + server.address().port + '/v1',
    },
  });
  cli.on('exit', code => process.exit(code ?? 1));
});

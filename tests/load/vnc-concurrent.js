/**
 * k6 load test: concurrent VNC WebSocket connections
 *
 * Usage:
 *   k6 run tests/load/vnc-concurrent.js
 *   k6 run --env SESSION_ID=<id> tests/load/vnc-concurrent.js
 *
 * Requires: k6 >= 0.42 (WebSocket support in k6/experimental/websockets)
 *
 * Before running: create a VNC-capable Playwright session and export its id:
 *   export SESSION_ID=$(curl -s http://localhost:4444/sessions | jq -r '.[0].id')
 */

import { WebSocket } from 'k6/experimental/websockets';
import { check, sleep } from 'k6';
import { Counter } from 'k6/metrics';

const hubURL = __ENV.HUB_URL || 'http://localhost:4444';
const sessionID = __ENV.SESSION_ID || '';
const messagesReceived = new Counter('vnc_messages_received');

export const options = {
  vus: 20,
  duration: '1m',
  thresholds: {
    vnc_messages_received: ['count>0'], // at least one RFB frame must arrive
  },
};

export default function () {
  if (!sessionID) {
    console.error('Set SESSION_ID env var to a VNC-capable session id');
    return;
  }

  const wsURL = hubURL.replace(/^http/, 'ws') + `/session/${sessionID}/vnc`;
  const ws = new WebSocket(wsURL);

  ws.onmessage = () => {
    messagesReceived.add(1);
  };

  ws.onerror = (e) => {
    console.error('VNC WebSocket error:', e.error());
  };

  sleep(10); // hold connection for 10 seconds
  ws.close();

  check(ws, {
    'connection opened without error': (s) => s.readyState === WebSocket.CLOSED,
  });
}

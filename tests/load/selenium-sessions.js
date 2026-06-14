/**
 * k6 load test: Selenium session throughput
 *
 * Usage:
 *   k6 run tests/load/selenium-sessions.js
 *   k6 run --env HUB_URL=http://localhost:4444 tests/load/selenium-sessions.js
 *
 * Requires: k6 (https://k6.io/docs/get-started/installation/)
 */

import http from 'k6/http';
import { check, sleep } from 'k6';
import { Rate } from 'k6/metrics';

const hubURL = __ENV.HUB_URL || 'http://localhost:4444';
const errorRate = new Rate('errors');

export const options = {
  scenarios: {
    constant_load: {
      executor: 'constant-arrival-rate',
      rate: 2,          // 2 session requests per second
      timeUnit: '1s',
      duration: '2m',
      preAllocatedVUs: 10,
    },
  },
  thresholds: {
    http_req_duration: ['p(95)<8000'], // 95th percentile under 8s
    errors: ['rate<0.01'],             // less than 1% errors
  },
};

export default function () {
  // Create session
  const createRes = http.post(
    `${hubURL}/wd/hub/session`,
    JSON.stringify({ capabilities: { browserName: 'chrome' } }),
    {
      headers: {
        'Content-Type': 'application/json',
        'X-Session-Group': 'load-test',
      },
    }
  );

  const created = check(createRes, {
    'session created (200)': (r) => r.status === 200,
    'response has sessionId': (r) => {
      try {
        return JSON.parse(r.body).sessionId != null;
      } catch {
        return false;
      }
    },
  });

  errorRate.add(!created);

  if (!created) return;

  const sid = JSON.parse(createRes.body).sessionId;
  sleep(2); // simulate test running

  // Delete session
  const deleteRes = http.del(`${hubURL}/wd/hub/session/${sid}`);
  check(deleteRes, { 'session deleted (200)': (r) => r.status === 200 });
}

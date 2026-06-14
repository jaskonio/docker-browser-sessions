import { Injectable } from '@angular/core';
import axios from 'axios';

export interface Session {
  id: string;
  protocol: 'selenium' | 'playwright';
  containerId: string;
  vncAddr?: string;
  lastActivity: string;
  name: string;
  group: string;
}

export interface CreateSessionPayload {
  browserName: string;
  browserVersion: string;
  name?: string;
  group?: string;
}

@Injectable({ providedIn: 'root' })
export class SessionService {
  // Relative URLs — proxied to localhost:4444 by proxy.conf.json in dev.
  // In production, ensure the UI is served from the same origin as the hub
  // or set an absolute base URL here.
  private base = '';

  async getSessions(): Promise<Session[]> {
    const { data } = await axios.get<Session[]>(`${this.base}/sessions`);
    return data ?? [];
  }

  // Only Selenium sessions can be stopped via HTTP DELETE.
  // Playwright sessions are tied to the WebSocket connection lifecycle.
  async stopSession(id: string): Promise<void> {
    await axios.delete(`${this.base}/wd/hub/session/${id}`);
  }

  async createSeleniumSession(payload: CreateSessionPayload): Promise<string> {
    const headers: Record<string, string> = {};
    if (payload.name?.trim())  headers['X-Session-Name']  = payload.name.trim();
    if (payload.group?.trim()) headers['X-Session-Group'] = payload.group.trim();

    const { data } = await axios.post(
      `${this.base}/wd/hub/session`,
      {
        capabilities: {
          alwaysMatch: {
            browserName: payload.browserName,
            browserVersion: payload.browserVersion,
          },
        },
      },
      { headers },
    );
    // WebDriver response: { value: { sessionId } } or { sessionId }
    return data?.value?.sessionId ?? data?.sessionId ?? '';
  }
}

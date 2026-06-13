import { Component, OnInit, OnDestroy } from '@angular/core';
import { CommonModule, DatePipe } from '@angular/common';
import { Router, RouterLink } from '@angular/router';
import { SessionService, Session } from '../../services/session.service';

@Component({
  selector: 'app-sessions',
  standalone: true,
  imports: [CommonModule, DatePipe, RouterLink],
  templateUrl: './sessions.component.html',
  styles: [`
    .page { padding: 32px 24px; max-width: 1440px; margin: 0 auto; }

    .page-header {
      display: flex; align-items: center; justify-content: space-between;
      margin-bottom: 24px;
    }

    .page-title {
      font-size: 18px; font-weight: 600; line-height: 24px; color: var(--on-surface);
    }

    .meta {
      font-family: var(--font-code);
      font-size: 11px;
      font-weight: 700;
      letter-spacing: 0.05em;
      color: var(--outline);
      text-transform: uppercase;
    }

    .live-indicator {
      display: flex; align-items: center; gap: 6px;
      font-family: var(--font-code); font-size: 11px; font-weight: 700;
      letter-spacing: 0.05em; text-transform: uppercase;
      color: var(--tertiary);
    }

    .live-dot {
      width: 6px; height: 6px; border-radius: 50%;
      background: var(--tertiary);
      animation: pulse 2s infinite;
    }

    @keyframes pulse {
      0%, 100% { opacity: 1; }
      50% { opacity: 0.3; }
    }

    .error-banner {
      display: flex; align-items: center; gap: 8px;
      padding: 12px 16px;
      background: var(--error-container);
      border-radius: var(--radius);
      color: var(--error);
      font-size: 13px;
      margin-bottom: 16px;
    }

    .table-wrap {
      background: var(--surface);
      border: 1px solid var(--outline-variant);
      border-radius: var(--radius-lg);
      overflow: hidden;
    }

    table { width: 100%; border-collapse: collapse; }

    thead tr {
      border-bottom: 1px solid var(--outline-variant);
    }

    th {
      padding: 10px 16px;
      font-family: var(--font-code);
      font-size: 11px;
      font-weight: 700;
      letter-spacing: 0.05em;
      text-transform: uppercase;
      color: var(--outline);
      text-align: left;
    }

    td {
      padding: 14px 16px;
      border-bottom: 1px solid var(--outline-variant);
      vertical-align: middle;
    }

    tr:last-child td { border-bottom: none; }

    tr:hover td { background: var(--surface-high); }

    .session-id {
      font-family: var(--font-code); font-size: 12px;
      color: var(--on-surface); letter-spacing: 0.02em;
    }

    .container-id {
      font-family: var(--font-code); font-size: 12px;
      color: var(--on-surface-dim);
    }

    .badge {
      display: inline-flex; align-items: center;
      padding: 2px 8px;
      border-radius: var(--radius-sm);
      font-family: var(--font-code);
      font-size: 11px; font-weight: 700;
      letter-spacing: 0.05em; text-transform: uppercase;
    }

    .badge-selenium {
      background: rgba(0, 219, 233, 0.1);
      color: var(--primary);
    }

    .badge-playwright {
      background: rgba(87, 0, 201, 0.25);
      color: var(--secondary);
    }

    .vnc-indicator {
      display: flex; align-items: center; gap: 6px;
      font-family: var(--font-code); font-size: 11px;
      color: var(--outline);
    }

    .vnc-dot {
      width: 8px; height: 8px; border-radius: 50%;
      background: var(--outline);
    }

    .vnc-dot.active { background: var(--tertiary); }

    .vnc-indicator.active { color: var(--tertiary); }

    .activity {
      font-size: 13px; color: var(--on-surface-dim);
    }

    .actions { display: flex; gap: 8px; }

    .btn {
      padding: 5px 10px;
      border-radius: var(--radius);
      font-size: 12px; font-weight: 600;
      transition: background 0.15s, box-shadow 0.15s, opacity 0.15s;
    }

    .btn-vnc {
      background: rgba(0, 249, 145, 0.1);
      color: var(--tertiary);
      border: 1px solid rgba(0, 249, 145, 0.2);
    }

    .btn-vnc:hover {
      background: rgba(0, 249, 145, 0.2);
      box-shadow: 0 0 8px rgba(0,249,145,0.2);
    }

    .btn-stop {
      background: rgba(255, 180, 171, 0.08);
      color: var(--error);
      border: 1px solid rgba(255, 180, 171, 0.2);
    }

    .btn-stop:hover:not(:disabled) {
      background: rgba(255, 180, 171, 0.15);
    }

    .btn-stop:disabled {
      opacity: 0.35;
      cursor: not-allowed;
    }

    .empty {
      padding: 48px 0;
      text-align: center;
      color: var(--outline);
      font-size: 13px;
    }

    .empty-icon {
      font-size: 32px; margin-bottom: 12px; opacity: 0.4;
    }
  `],
})
export class SessionsComponent implements OnInit, OnDestroy {
  sessions: Session[] = [];
  error = '';
  stopping = new Set<string>();

  private timer: ReturnType<typeof setInterval> | null = null;

  constructor(
    private readonly svc: SessionService,
    private readonly router: Router,
  ) {}

  ngOnInit(): void {
    this.load();
    this.timer = setInterval(() => this.load(), 5000);
  }

  ngOnDestroy(): void {
    if (this.timer) clearInterval(this.timer);
  }

  async load(): Promise<void> {
    try {
      this.sessions = await this.svc.getSessions();
      this.error = '';
    } catch (e: any) {
      this.error = e?.message ?? 'Failed to fetch sessions';
    }
  }

  viewVnc(id: string): void {
    this.router.navigate(['/session', id, 'vnc']);
  }

  async stop(session: Session): Promise<void> {
    if (this.stopping.has(session.id)) return;
    this.stopping.add(session.id);
    try {
      await this.svc.stopSession(session.id);
      await this.load();
    } catch (e: any) {
      this.error = e?.message ?? 'Failed to stop session';
    } finally {
      this.stopping.delete(session.id);
    }
  }

  truncate(s: string, n = 12): string {
    return s.length > n ? s.slice(0, n) + '…' : s;
  }

  canStop(session: Session): boolean {
    return session.protocol === 'selenium' && !this.stopping.has(session.id);
  }
}

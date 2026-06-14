import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { SessionService } from '../../services/session.service';

interface BrowserOption {
  name: string;
  versions: string[];
}

const BROWSERS: BrowserOption[] = [
  { name: 'chrome',  versions: ['120.0', '120.0-vnc'] },
  { name: 'firefox', versions: ['121.0'] },
];

@Component({
  selector: 'app-create-session',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterLink],
  templateUrl: './create-session.component.html',
  styles: [`
    .page { padding: 32px 24px; max-width: 560px; margin: 0 auto; }

    .page-header { margin-bottom: 32px; }

    .breadcrumb {
      display: flex; align-items: center; gap: 6px;
      font-size: 12px; color: var(--outline);
      margin-bottom: 8px;
    }

    .breadcrumb a { color: var(--primary); }
    .breadcrumb a:hover { text-decoration: underline; }

    .meta {
      font-family: var(--font-code); font-size: 11px; font-weight: 700;
      letter-spacing: 0.05em; text-transform: uppercase;
      color: var(--outline); margin-bottom: 4px;
    }

    .page-title { font-size: 18px; font-weight: 600; color: var(--on-surface); }

    .card {
      background: var(--surface);
      border: 1px solid var(--outline-variant);
      border-radius: var(--radius-lg);
      padding: 24px;
    }

    .protocol-tabs {
      display: flex; gap: 4px;
      background: var(--surface-low);
      border-radius: var(--radius);
      padding: 3px;
      margin-bottom: 24px;
    }

    .protocol-tab {
      flex: 1; padding: 7px 0; text-align: center;
      border-radius: calc(var(--radius) - 1px);
      font-size: 13px; font-weight: 600;
      color: var(--on-surface-dim);
      transition: color 0.15s, background 0.15s;
      cursor: pointer;
      background: transparent;
    }

    .protocol-tab.active {
      background: var(--surface-high);
      color: var(--on-surface);
    }

    .field { margin-bottom: 20px; }

    .field-label {
      display: block;
      font-family: var(--font-code); font-size: 11px; font-weight: 700;
      letter-spacing: 0.05em; text-transform: uppercase;
      color: var(--outline);
      margin-bottom: 8px;
    }

    .hint {
      font-size: 12px; color: var(--outline);
      margin-top: 6px; line-height: 18px;
    }

    .info-box {
      display: flex; gap: 10px;
      padding: 12px 14px;
      background: rgba(87, 0, 201, 0.1);
      border: 1px solid rgba(87, 0, 201, 0.3);
      border-radius: var(--radius);
      font-size: 12px;
      color: var(--secondary);
      line-height: 18px;
    }

    .form-actions {
      display: flex; gap: 10px; justify-content: flex-end;
      margin-top: 24px; padding-top: 20px;
      border-top: 1px solid var(--outline-variant);
    }

    .btn-cancel {
      padding: 8px 16px;
      background: transparent;
      color: var(--on-surface-dim);
      border: 1px solid var(--outline-variant);
      border-radius: var(--radius);
      font-size: 13px; font-weight: 600;
      transition: color 0.15s, border-color 0.15s;
    }

    .btn-cancel:hover { color: var(--on-surface); border-color: var(--outline); }

    .btn-submit {
      padding: 8px 20px;
      background: var(--primary);
      color: var(--on-primary);
      border-radius: var(--radius);
      font-size: 13px; font-weight: 600;
      transition: background 0.15s, box-shadow 0.15s;
    }

    .btn-submit:hover:not(:disabled) {
      background: var(--primary-bright);
      box-shadow: 0 0 8px var(--primary-glow);
    }

    .btn-submit:disabled { opacity: 0.5; cursor: not-allowed; }

    .success-banner {
      display: flex; flex-direction: column; gap: 4px;
      padding: 12px 16px;
      background: rgba(0, 249, 145, 0.08);
      border: 1px solid rgba(0, 249, 145, 0.2);
      border-radius: var(--radius);
      margin-top: 16px;
    }

    .success-title {
      font-size: 13px; font-weight: 600; color: var(--tertiary);
    }

    .success-id {
      font-family: var(--font-code); font-size: 12px;
      color: var(--on-surface-dim);
    }

    .error-banner {
      padding: 10px 14px;
      background: var(--error-container);
      border-radius: var(--radius);
      color: var(--error);
      font-size: 13px;
      margin-top: 16px;
    }
  `],
})
export class CreateSessionComponent {
  protocol: 'selenium' | 'playwright' = 'selenium';
  browserName = 'chrome';
  browserVersion = '120.0';
  sessionName = '';
  sessionGroup = 'default';

  loading = false;
  createdSessionId = '';
  error = '';

  readonly browsers = BROWSERS;

  constructor(
    private readonly svc: SessionService,
    private readonly router: Router,
  ) {}

  get availableVersions(): string[] {
    return this.browsers.find(b => b.name === this.browserName)?.versions ?? [];
  }

  onBrowserChange(): void {
    this.browserVersion = this.availableVersions[0] ?? '';
    this.createdSessionId = '';
    this.error = '';
  }

  setProtocol(p: 'selenium' | 'playwright'): void {
    this.protocol = p;
    this.createdSessionId = '';
    this.error = '';
  }

  async submit(): Promise<void> {
    if (this.protocol !== 'selenium') return;
    this.loading = true;
    this.error = '';
    this.createdSessionId = '';
    try {
      this.createdSessionId = await this.svc.createSeleniumSession({
        browserName: this.browserName,
        browserVersion: this.browserVersion,
        name:  this.sessionName  || undefined,
        group: this.sessionGroup || undefined,
      });
    } catch (e: any) {
      this.error = e?.response?.data ?? e?.message ?? 'Failed to create session';
    } finally {
      this.loading = false;
    }
  }

  goToSessions(): void {
    this.router.navigate(['/']);
  }
}

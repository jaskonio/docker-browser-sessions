import {
  Component, OnInit, OnDestroy,
  ElementRef, ViewChild, AfterViewInit,
} from '@angular/core';
import { ActivatedRoute, Router, RouterLink } from '@angular/router';
import { CommonModule } from '@angular/common';
import RFB from '@novnc/novnc';

@Component({
  selector: 'app-vnc',
  standalone: true,
  imports: [CommonModule, RouterLink],
  templateUrl: './vnc.component.html',
  styles: [`
    .page { display: flex; flex-direction: column; height: 100%; }

    .vnc-header {
      display: flex; align-items: center; gap: 16px;
      padding: 12px 24px;
      background: var(--surface-low);
      border-bottom: 1px solid var(--outline-variant);
      flex-shrink: 0;
    }

    .btn-back {
      display: flex; align-items: center; gap: 6px;
      padding: 6px 12px;
      background: var(--surface-high);
      color: var(--on-surface-dim);
      border-radius: var(--radius);
      font-size: 13px; font-weight: 600;
      transition: color 0.15s, background 0.15s;
      cursor: pointer;
    }

    .btn-back:hover { color: var(--on-surface); background: var(--surface-highest); }

    .session-info { flex: 1; }

    .session-label {
      font-family: var(--font-code);
      font-size: 11px; font-weight: 700;
      letter-spacing: 0.05em; text-transform: uppercase;
      color: var(--outline);
    }

    .session-id-display {
      font-family: var(--font-code);
      font-size: 13px; color: var(--on-surface);
    }

    .status-badge {
      display: flex; align-items: center; gap: 6px;
      font-family: var(--font-code); font-size: 11px; font-weight: 700;
      letter-spacing: 0.05em; text-transform: uppercase;
    }

    .status-dot { width: 8px; height: 8px; border-radius: 50%; }
    .status-dot.connecting { background: var(--outline); animation: blink 1s infinite; }
    .status-dot.connected  { background: var(--tertiary); }
    .status-dot.error      { background: var(--error); }

    @keyframes blink { 0%,100% { opacity:1 } 50% { opacity:0.2 } }

    .status-connecting { color: var(--outline); }
    .status-connected  { color: var(--tertiary); }
    .status-error      { color: var(--error); }

    .vnc-canvas-wrap {
      flex: 1;
      background: #000;
      display: flex;
      align-items: center;
      justify-content: center;
      overflow: hidden;
      position: relative;
    }

    #vnc-screen { width: 100%; height: 100%; }

    .overlay {
      position: absolute; inset: 0;
      display: flex; flex-direction: column;
      align-items: center; justify-content: center;
      gap: 12px;
      color: var(--outline);
      font-size: 13px;
      background: #000;
    }

    .spinner {
      width: 28px; height: 28px;
      border: 2px solid var(--outline-variant);
      border-top-color: var(--primary);
      border-radius: 50%;
      animation: spin 0.8s linear infinite;
    }

    @keyframes spin { to { transform: rotate(360deg); } }

    .error-text { color: var(--error); font-size: 13px; text-align: center; max-width: 320px; }
  `],
})
export class VncComponent implements OnInit, AfterViewInit, OnDestroy {
  @ViewChild('screen') screenRef!: ElementRef<HTMLDivElement>;

  sessionId = '';
  status: 'connecting' | 'connected' | 'error' = 'connecting';
  errorMsg = '';

  private rfb: RFB | null = null;

  constructor(
    private readonly route: ActivatedRoute,
    private readonly router: Router,
  ) {}

  ngOnInit(): void {
    this.sessionId = this.route.snapshot.paramMap.get('id') ?? '';
    if (!this.sessionId) this.router.navigate(['/']);
  }

  ngAfterViewInit(): void {
    this.connect();
  }

  ngOnDestroy(): void {
    this.rfb?.disconnect();
  }

  private connect(): void {
    const wsProtocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    // Use window.location.host (host + port) so the URL is relative to wherever
    // the UI is served from — Angular dev proxy (port 4200) or nginx (port 4200/80).
    // Both proxy /session/** to docker-session:4444 with WebSocket support.
    const wsUrl = `${wsProtocol}//${window.location.host}/session/${this.sessionId}/vnc`;

    this.rfb = new RFB(this.screenRef.nativeElement, wsUrl);
    this.rfb.scaleViewport = true;
    this.rfb.resizeSession = false;

    this.rfb.addEventListener('connect', () => {
      this.status = 'connected';
    });

    this.rfb.addEventListener('disconnect', (e: Event) => {
      const detail = (e as CustomEvent).detail;
      if (detail?.clean === false) {
        this.status = 'error';
        this.errorMsg = 'VNC connection lost unexpectedly.';
      } else {
        this.status = 'error';
        this.errorMsg = 'VNC session closed.';
      }
    });
  }

  back(): void {
    this.router.navigate(['/']);
  }

  get statusLabel(): string {
    return { connecting: 'Connecting', connected: 'Live', error: 'Disconnected' }[this.status];
  }
}

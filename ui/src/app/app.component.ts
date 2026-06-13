import { Component } from '@angular/core';
import { RouterOutlet, RouterLink, RouterLinkActive } from '@angular/router';

@Component({
  selector: 'app-root',
  standalone: true,
  imports: [RouterOutlet, RouterLink, RouterLinkActive],
  templateUrl: './app.component.html',
  styles: [`
    .shell { display: flex; flex-direction: column; height: 100vh; }

    nav {
      display: flex;
      align-items: center;
      gap: 0;
      padding: 0 24px;
      height: 52px;
      background: var(--surface-low);
      border-bottom: 1px solid var(--outline-variant);
      flex-shrink: 0;
    }

    .brand {
      display: flex;
      align-items: center;
      gap: 8px;
      font-family: var(--font-code);
      font-size: 13px;
      font-weight: 700;
      letter-spacing: 0.05em;
      color: var(--primary);
      margin-right: 32px;
    }

    .brand-icon {
      width: 20px; height: 20px;
      background: var(--primary);
      border-radius: var(--radius-sm);
      display: flex; align-items: center; justify-content: center;
    }

    .brand-icon svg { width: 12px; height: 12px; fill: var(--on-primary); }

    .nav-links { display: flex; gap: 4px; flex: 1; }

    .nav-link {
      padding: 6px 12px;
      border-radius: var(--radius);
      font-size: 13px;
      font-weight: 600;
      color: var(--on-surface-dim);
      transition: color 0.15s, background 0.15s;
      cursor: pointer;
    }

    .nav-link:hover { color: var(--on-surface); background: var(--surface-high); }
    .nav-link.active { color: var(--primary); background: rgba(0,219,233,0.08); }

    .nav-actions { margin-left: auto; }

    .btn-primary {
      display: flex; align-items: center; gap: 6px;
      padding: 7px 14px;
      background: var(--primary);
      color: var(--on-primary);
      border-radius: var(--radius);
      font-size: 13px;
      font-weight: 600;
      transition: background 0.15s, box-shadow 0.15s;
    }

    .btn-primary:hover {
      background: var(--primary-bright);
      box-shadow: 0 0 8px var(--primary-glow);
    }

    .content { flex: 1; overflow: auto; }
  `],
})
export class AppComponent {}

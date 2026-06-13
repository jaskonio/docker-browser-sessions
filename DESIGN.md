---
name: DevOps Terminal Hub
colors:
  surface: '#131315'
  surface-dim: '#131315'
  surface-bright: '#39393b'
  surface-container-lowest: '#0e0e10'
  surface-container-low: '#1c1b1d'
  surface-container: '#201f21'
  surface-container-high: '#2a2a2c'
  surface-container-highest: '#353437'
  on-surface: '#e5e1e4'
  on-surface-variant: '#b9cacb'
  inverse-surface: '#e5e1e4'
  inverse-on-surface: '#313032'
  outline: '#849495'
  outline-variant: '#3b494b'
  surface-tint: '#00dbe9'
  primary: '#dbfcff'
  on-primary: '#00363a'
  primary-container: '#00f0ff'
  on-primary-container: '#006970'
  inverse-primary: '#006970'
  secondary: '#d1bcff'
  on-secondary: '#3c0090'
  secondary-container: '#7000ff'
  on-secondary-container: '#ddcdff'
  tertiary: '#dcffe2'
  on-tertiary: '#00391d'
  tertiary-container: '#00f991'
  on-tertiary-container: '#006d3d'
  error: '#ffb4ab'
  on-error: '#690005'
  error-container: '#93000a'
  on-error-container: '#ffdad6'
  primary-fixed: '#7df4ff'
  primary-fixed-dim: '#00dbe9'
  on-primary-fixed: '#002022'
  on-primary-fixed-variant: '#004f54'
  secondary-fixed: '#e9ddff'
  secondary-fixed-dim: '#d1bcff'
  on-secondary-fixed: '#23005b'
  on-secondary-fixed-variant: '#5700c9'
  tertiary-fixed: '#5affa2'
  tertiary-fixed-dim: '#00e384'
  on-tertiary-fixed: '#00210e'
  on-tertiary-fixed-variant: '#00522c'
  background: '#131315'
  on-background: '#e5e1e4'
  surface-variant: '#353437'
typography:
  display-lg:
    fontFamily: Inter
    fontSize: 48px
    fontWeight: '700'
    lineHeight: 56px
    letterSpacing: -0.02em
  headline-md:
    fontFamily: Inter
    fontSize: 24px
    fontWeight: '600'
    lineHeight: 32px
    letterSpacing: -0.01em
  headline-sm:
    fontFamily: Inter
    fontSize: 18px
    fontWeight: '600'
    lineHeight: 24px
  body-md:
    fontFamily: Inter
    fontSize: 16px
    fontWeight: '400'
    lineHeight: 24px
  body-sm:
    fontFamily: Inter
    fontSize: 14px
    fontWeight: '400'
    lineHeight: 20px
  code-md:
    fontFamily: JetBrains Mono
    fontSize: 14px
    fontWeight: '450'
    lineHeight: 20px
  code-sm:
    fontFamily: JetBrains Mono
    fontSize: 12px
    fontWeight: '450'
    lineHeight: 16px
  label-caps:
    fontFamily: JetBrains Mono
    fontSize: 11px
    fontWeight: '700'
    lineHeight: 16px
    letterSpacing: 0.05em
rounded:
  sm: 0.125rem
  DEFAULT: 0.25rem
  md: 0.375rem
  lg: 0.5rem
  xl: 0.75rem
  full: 9999px
spacing:
  base: 4px
  xs: 8px
  sm: 12px
  md: 16px
  lg: 24px
  xl: 32px
  container-max: 1440px
  gutter: 16px
---

## Brand & Style
The design system is engineered for high-performance browser automation environments. It targets developers and DevOps engineers who require immediate clarity, technical precision, and a low-latency visual experience.

The style is **Modern DevOps**, merging the utility of a terminal with the sophistication of modern SaaS. It utilizes a deep dark-mode foundation to reduce eye strain during long sessions, accented by high-energy neon highlights that signify active processes and successful automation states. The aesthetic is clean, geometric, and uncompromisingly technical, evoking a sense of reliability and "under-the-hood" control.

## Colors
The palette is built on a "Deep Space" foundation to maximize the contrast of technical data.

- **Primary (Cyan):** Used exclusively for primary actions, active session indicators, and successful execution states.
- **Secondary (Purple):** Used for logic flow, secondary interactive elements, and API-related tags.
- **Tertiary (Green):** Reserved for "Running" status indicators and healthy system heartbeats.
- **Background (#0a0a0c):** The base canvas for the entire application.
- **Surface (#1f1f23):** Used for cards, sidebars, and elevated containers to create depth without relying on shadows.
- **Border (#313139):** A subtle, cool-toned gray for structural definition.

## Typography
Typography is split into two functional roles:
1. **Interface (Inter):** High-readability sans-serif used for navigation, headings, and standard UI text. It provides a professional, modern feel.
2. **Data (JetBrains Mono):** A technical monospace used for Session IDs, logs, API endpoints, and code snippets. 

**Label Caps** should be used for section headers and status labels to provide a "terminal-header" aesthetic. All monospace text should have a slightly increased line-height to ensure complex characters are easily distinguishable.

## Layout & Spacing
The layout follows a **Fixed-Fluid Hybrid** model. Navigation and sidebars are fixed-width to ensure tool consistency, while the main dashboard area is a fluid grid that expands to fit ultra-wide monitors used by developers.

- **Grid:** A 12-column system with 16px gutters.
- **Density:** High density is preferred. Use `12px` (sm) for internal component padding and `16px` (md) for layout spacing.
- **Breakpoints:** 
  - Mobile: < 768px (single column, hidden sidebar).
  - Tablet: 768px - 1024px (compact sidebar).
  - Desktop: > 1024px (full layout).

## Elevation & Depth
In this design system, depth is communicated through **Tonal Layering** rather than traditional shadows. This maintains the "flat terminal" aesthetic while providing necessary hierarchy.

- **Level 0 (Base):** `#0a0a0c` — Main background.
- **Level 1 (Surface):** `#1f1f23` — Cards, sidebar, and main navigation.
- **Level 2 (Active/Floating):** `#2a2a30` — Modals, popovers, and hovered states.
- **Accents:** Use `0px 0px 8px rgba(0, 240, 255, 0.3)` for primary buttons and active indicators to create a "glow" effect, simulating a high-performance LED interface.

## Shapes
Shapes are intentionally sharp and geometric. The system uses a **Soft (0.25rem)** base radius to prevent the UI from feeling dated or overly aggressive while maintaining a rigid, engineered structure. 

Status indicators and badges should use the base `rounded` (4px) setting. Avoid pill-shaped elements as they conflict with the industrial, technical nature of the brand.

## Components
- **Buttons:** Primary buttons use a solid Cyan background with black text. Secondary buttons use an outline style with a 1px border. 
- **Input Fields:** Inputs feature a dark `#1f1f23` background with a subtle `#313139` border that turns Cyan on focus. Use JetBrains Mono for the input text.
- **Session Cards:** These are the core units. They should display the Session ID in `code-md`, a status light (Cyan for active, Green for running, Gray for idle), and a sparkline for resource usage.
- **Chips/Badges:** Small, rectangular badges with `label-caps` typography. Use low-opacity background tints of the primary/tertiary colors (e.g., Cyan text on a 10% opacity Cyan background).
- **Code Blocks:** Syntax highlighting should be customized to match the DevOps palette, using Cyan for functions and Purple for variables.
- **Data Tables:** Border-only design. Remove all vertical dividers; use horizontal lines only to create a clean, scanable "log" look.
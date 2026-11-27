# Agentfold Design System (MASTER)

> Color and type source. Where the running app and this file disagree, the app is what users see. Do not use the Cursor name as the product name.

**Product:** Agentfold — mobile Cursor CLI / ACP agent client  
**Direction:** Hybrid — Claude-like soft chat thread + OLED dark chrome  
**Stack:** Jetpack Compose Material 3  
**Source:** ui-ux-pro-max design-system searches (2026-11-19) + Fold 7 constraints

## 1. Principles

1. Conversation calm, controls precise — chat never looks like a terminal; chrome and tools do the technical work.
2. Stream, don’t spin — token streaming over long indeterminate spinners.
3. Fold-first — cover and inner displays are first-class, not afterthoughts.
4. Touch honesty — 48×48 dp minimum targets, ≥8 dp gaps, labeled icon buttons.
5. No AI slop — no purple glow, no emoji-as-icons, no Inter-only stack.

## 2. Color tokens

### OLED chrome (Inbox list chrome, rail, Hosts, Settings, tool cards, sheets)

| Token | Hex | Role |
|-------|-----|------|
| `--chrome-bg` | `#020617` | App chrome background |
| `--chrome-panel` | `#0A0A0A` | Secondary panels |
| `--chrome-surface` | `#111827` | Elevated surfaces |
| `--chrome-surface-hi` | `#1E293B` | Hover / selected |
| `--chrome-border` | `#334155` | Hairlines |
| `--chrome-text` | `#F8FAFC` | Primary text |
| `--chrome-muted` | `#94A3B8` | Secondary text |
| `--chrome-faint` | `#64748B` | Tertiary |
| `--status-ok` | `#22C55E` | Running / success |
| `--status-warn` | `#F2B54A` | Needs you |
| `--status-bad` | `#EF4444` | Error / reject |
| `--accent` | `#E8D5C4` | Soft warm accent for primary actions (not purple) |

### Chat thread (Claude-like soft surface)

| Token | Hex | Role |
|-------|-----|------|
| `--chat-bg` | `#14120F` | Thread background (warm near-black, not pure OLED) |
| `--chat-user` | `#1C1917` | User bubble |
| `--chat-assistant` | `#1A1814` | Assistant bubble |
| `--chat-text` | `#F5F0E8` | Bubble text |
| `--chat-muted` | `#A8A29E` | Meta / timestamps |
| `--chat-border` | `#292524` | Subtle bubble edge |

Light companion theme (optional Settings toggle): chat uses `#F8F5F0` / `#FFFFFF` bubbles with `#0F172A` text; chrome stays dark on Fold OLED by default.

## 3. Typography

**Do not use Inter as the sole stack.**

| Role | Family | Weight | Notes |
|------|--------|--------|-------|
| Display / brand | Space Grotesk | 500–600 | Inbox headers, empty states |
| Body / UI | DM Sans | 400–500 | Lists, settings, buttons |
| Chat body | DM Sans | 400 | 16 sp, line-height 1.5 |
| Code / diffs | JetBrains Mono or recursive mono | 400 | 13–14 sp |

Compose: bundle font files under `res/font/` or downloadable fonts; fall back to `sans-serif` only if load fails.

## 4. Spacing & shape

- Base grid: 4 dp  
- Screen padding: 16 dp (cover), 24 dp (inner)  
- List row min height: 56 dp  
- Corner radius: 12 dp bubbles, 16 dp sheets, 8 dp tool cards  
- Bottom nav / composer safe area: respect system insets

## 5. Navigation

| Width | Pattern |
|-------|---------|
| `< 600 dp` | Bottom navigation ≤4: Inbox, Hosts, Review, Settings |
| `≥ 600 dp` | Left rail (OLED) + main; optional Chat \| Review split |

Predictable back: Chat → Inbox; Review detail → Review list; sheets dismiss first.

## 6. Motion

- Standard: 180–250 ms ease-out  
- Exit faster than enter  
- Streaming: append text; no full-list recomposition thrash (`LazyColumn` + stable keys)  
- `AnimatedVisibility` for sheets/tool expand  
- Honor `prefers-reduced-motion` / Compose reduced-motion: cut decorative motion, keep streaming

## 7. Components

| Component | Rules |
|-----------|-------|
| Inbox row | Host badge, status chip (color + text), title, preview line; 48 dp hit |
| Tool card | OLED surface; title + status; expand for detail |
| Permission sheet | Clear Allow once / Always / Reject; haptic on confirm |
| Composer | Multiline; attach; mode chip; Send 48 dp; Stop when running |
| Diff hunk | Mono font; add/remove colors meeting 4.5:1 on chrome bg |
| Icon buttons | Vector only (Material Icons / custom SVG); `contentDescription` required |

## 8. Accessibility release gate

- Contrast ≥ 4.5:1 for body text on both chat and chrome  
- Focus / TalkBack labels on all icon actions  
- No placeholder-only form labels  
- Safe area insets on all roots  
- Do not place tappable controls under gesture bars  

## 9. Pre-delivery checklist (ui-ux-pro-max)

- [ ] No emojis as icons  
- [ ] 48 dp touch targets; ≥8 dp gaps  
- [ ] Streaming, not long spinners  
- [ ] Reduced-motion respected  
- [ ] Cover + unfolded verified  
- [ ] Permission and error copy near the action  
- [ ] Brand/name readable in first viewport of empty Inbox  

## 10. Anti-patterns

- Purple-on-white or purple glow “AI” look  
- Flat single `#000` with gray-on-gray body  
- Dense dashboard cards in the chat thread  
- Hover-only affordances  
- Full-screen custom swipes that break system back  

# Accessibility

Haznedar's web interface should be usable by everyone who looks after a NAS, including people
who use a screen reader, only a keyboard, a magnifier or high zoom. This page says what has
been done, what has not been checked, and how to tell us what is in the way.

## What is in place

- **Contrast**: the colours of both themes were chosen for WCAG 2.1 AA contrast (the green
  accent is 5.3:1 on white, 4.9:1 on the page background; see [docs/brand](docs/brand/README.md)).
- **Light, dark or the system's choice**, and the interface follows the system's
  "reduce motion" setting (`prefers-reduced-motion`): no animations then.
- **Keyboard**: everything is made of real buttons, links and form fields, so it can be reached
  with Tab and used with Enter and Space. Buttons and links show a visible focus ring.
- **Dialogs** use the browser's own modal `<dialog>`: focus moves into it, Escape closes it, and
  the page behind cannot be reached while it is open.
- **Language**: the page's `lang` follows the chosen language (English or Turkish), so screen
  readers use the right voice.
- **Text, not only colour**: states such as "Online", "Healthy" or "Last run worked" are
  written out next to their colour.
- **Zoom and small screens**: the layout reflows down to phone width (checked at 390 px);
  wide tables scroll sideways inside their panel and the menu scrolls sideways.

## Not checked yet

- Nobody has used Haznedar with a screen reader (NVDA, JAWS, VoiceOver, Orca) from start to end.
- No automated audit (axe, Lighthouse) runs in CI yet.
- Charts and progress bars may not say their values to assistive technology everywhere.

## Tell us

If something is hard or impossible to use, please say so in
[#33](https://github.com/onurbaydas/haznedar/issues/33) or open an issue with the
`accessibility` label: which page, which assistive technology and browser, and what happened.
Accessibility problems are treated as bugs.

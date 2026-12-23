# Logos

Languages, editors, systems and AI agents. `src/lib/logos.ts` says which name
gets which file.

- `color/` is shown as it is. Only logos that read on both white and black.
- `mono/` is a shape, filled with the colour of the text beside it.

They come from [Devicon](https://devicon.dev) 2.18.0 (MIT) and
[Simple Icons](https://simpleicons.org) 16.41.0 (CC0), made smaller with SVGO.
`file`, `window`, `laptop` and `database` are our own, for names without a
logo. The logos are trademarks of their owners and are used only to name them.

To add one: put the SVG here under 20 KB, name it in `src/lib/logos.ts`, and
look at it in light and dark.

/** Only same-site paths, so a crafted link cannot bounce people elsewhere. Browsers read \ as / and skip tabs and line breaks. */
export const safeNext = (v: unknown) =>
  // biome-ignore lint/suspicious/noControlCharactersInRegex: refusing control characters is the point
  typeof v === 'string' && /^\/(?![/\\])[^\\\x00-\x1f]*$/.test(v) ? v : undefined

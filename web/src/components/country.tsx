import { polyfillCountryFlagEmojis } from 'country-flag-emoji-polyfill'
import flagFont from 'country-flag-emoji-polyfill/dist/TwemojiCountryFlags.woff2?url'
import { countryName, flag } from '../lib/countries'
import { WithIcon } from './with-icon'

// Windows has no flags in its emoji, so there they come from a small font of
// their own. Other systems never fetch it.
polyfillCountryFlagEmojis('Flags', flagFont)

/** A flag beside a name that already says which country it is. */
export const Flag = ({ code }: { code: string }) => (
  <span className="flag" aria-hidden>
    {flag(code)}
  </span>
)

/** A country as it is shown everywhere: its flag, then its name. */
export const Country = ({ code }: { code: string }) => (
  <span className="country">
    <WithIcon icon={<Flag code={code} />} name={countryName(code)} />
  </span>
)
